package database

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"blogapi/internal/config"
	"blogapi/internal/utils"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func SeedMockData(ctx context.Context, db *pgxpool.Pool, cfg config.Config) error {
	userCount, err := countRows(ctx, db, "users")
	if err != nil {
		return err
	}

	if userCount == 0 {
		if err := seedUsers(ctx, db, cfg); err != nil {
			return err
		}
		log.Printf("seeded %d mock users", cfg.SeedUserCount)
	}

	postCount, err := countRows(ctx, db, "posts")
	if err != nil {
		return err
	}

	if postCount == 0 {
		if err := seedPosts(ctx, db, cfg); err != nil {
			return err
		}
		log.Printf("seeded %d mock posts", cfg.SeedPostCount)
	}

	return nil
}

func countRows(ctx context.Context, db *pgxpool.Pool, table string) (int, error) {
	var count int
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s", table)
	if err := db.QueryRow(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("count %s: %w", table, err)
	}

	return count, nil
}

func seedUsers(ctx context.Context, db *pgxpool.Pool, cfg config.Config) error {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(cfg.SeedPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin user seed tx: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
	INSERT INTO users (full_name, username, email, password_hash, role, bio)
	VALUES ($1, $2, $3, $4, $5, $6)
	`

	for i := 1; i <= cfg.SeedUserCount; i++ {
		role := "user"
		switch {
		case i%100 == 0:
			role = "admin"
		case i%10 == 0:
			role = "editor"
		}

		fullName := fmt.Sprintf("Mock User %04d", i)
		username := fmt.Sprintf("user%04d", i)
		email := fmt.Sprintf("%s@example.com", username)
		bio := fmt.Sprintf("This is seeded mock account number %04d for testing blog login flows.", i)

		if _, err := tx.Exec(ctx, query, fullName, username, email, string(passwordHash), role, bio); err != nil {
			return fmt.Errorf("insert mock user %d: %w", i, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit user seed tx: %w", err)
	}

	return nil
}

func seedPosts(ctx context.Context, db *pgxpool.Pool, cfg config.Config) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin post seed tx: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
	INSERT INTO posts (author_id, title, slug, excerpt, content, status, published_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	for i := 1; i <= cfg.SeedPostCount; i++ {
		title := fmt.Sprintf("Mock Blog Post %03d", i)
		slug := utils.Slugify(title)
		excerpt := fmt.Sprintf("Short summary for seeded post %03d. This article exists to make the blog API usable right away.", i)
		content := strings.Join([]string{
			fmt.Sprintf("## Mock Blog Post %03d", i),
			"",
			"This post was generated automatically during startup.",
			"",
			"Use it to test listing, detail pages, search, and authenticated CRUD flows.",
			"",
			fmt.Sprintf("Author account: user%04d@example.com", ((i-1)%cfg.SeedUserCount)+1),
		}, "\n")

		status := "published"
		var publishedAt *time.Time
		if i%7 == 0 {
			status = "draft"
		} else {
			t := time.Now().UTC().Add(-time.Duration(i) * 6 * time.Hour)
			publishedAt = &t
		}

		authorID := ((i - 1) % cfg.SeedUserCount) + 1
		if _, err := tx.Exec(ctx, query, authorID, title, slug, excerpt, content, status, publishedAt); err != nil {
			return fmt.Errorf("insert mock post %d: %w", i, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit post seed tx: %w", err)
	}

	return nil
}
