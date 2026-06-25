package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"blogapi/internal/config"
	"blogapi/internal/models"
	"blogapi/internal/observability"
	"blogapi/internal/utils"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	oteltrace "go.opentelemetry.io/otel/trace"
)

type Store struct {
	db     *pgxpool.Pool
	cfg    config.Config
	logger anyLogger
}

type anyLogger interface {
	InfoContext(context.Context, string, ...any)
	WarnContext(context.Context, string, ...any)
	ErrorContext(context.Context, string, ...any)
}

var tracer = otel.Tracer("blogapi/internal/store")

func New(db *pgxpool.Pool, cfg config.Config) *Store {
	return &Store{
		db:     db,
		cfg:    cfg,
		logger: observability.Logger("postgres-db"),
	}
}

func (s *Store) GetUserByID(ctx context.Context, id int64) (*models.User, error) {
	ctx, span := s.startDBSpan(ctx, "select-user-by-id", "users.select", attribute.Int64("user.id", id))
	defer span.End()

	query := `
	SELECT id, full_name, username, email, password_hash, role, bio, created_at, updated_at
	FROM users
	WHERE id = $1
	`

	var user models.User
	err := s.db.QueryRow(ctx, query, id).Scan(
		&user.ID,
		&user.FullName,
		&user.Username,
		&user.Email,
		&user.PasswordHash,
		&user.Role,
		&user.Bio,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.logger.WarnContext(ctx, "database lookup returned no user by id", s.logAttrs(ctx, attribute.Int64("user.id", id))...)
			return nil, nil
		}
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database lookup failed for user by id", s.logAttrs(ctx, attribute.Int64("user.id", id))...)
		return nil, fmt.Errorf("get user by id: %w", err)
	}

	s.logger.InfoContext(ctx, "database lookup returned user by id", s.logAttrs(ctx, attribute.Int64("user.id", id))...)
	return &user, nil
}

func (s *Store) GetUserByIdentity(ctx context.Context, identity string) (*models.User, error) {
	identity = strings.TrimSpace(identity)
	ctx, span := s.startDBSpan(ctx, "select-user-by-identity", "users.select_by_identity", attribute.String("user.identity", identity))
	defer span.End()

	query := `
	SELECT id, full_name, username, email, password_hash, role, bio, created_at, updated_at
	FROM users
	WHERE email = $1 OR username = $1
	`

	var user models.User
	err := s.db.QueryRow(ctx, query, identity).Scan(
		&user.ID,
		&user.FullName,
		&user.Username,
		&user.Email,
		&user.PasswordHash,
		&user.Role,
		&user.Bio,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.logger.WarnContext(ctx, "database lookup returned no user by identity", s.logAttrs(ctx, attribute.String("user.identity", identity))...)
			return nil, nil
		}
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database lookup failed for user by identity", s.logAttrs(ctx, attribute.String("user.identity", identity))...)
		return nil, fmt.Errorf("get user by identity: %w", err)
	}

	s.logger.InfoContext(ctx, "database lookup returned user by identity", s.logAttrs(ctx,
		attribute.String("user.identity", identity),
		attribute.Int64("user.id", user.ID),
	)...)
	return &user, nil
}

func (s *Store) ListUsers(ctx context.Context, filters models.UserFilters) ([]models.User, int, error) {
	ctx, span := s.startDBSpan(ctx, "list-users", "users.search",
		attribute.Int("pagination.page", filters.Page),
		attribute.Int("pagination.limit", filters.Limit),
		attribute.String("search.query", filters.Search),
	)
	defer span.End()

	countQuery := `
	SELECT COUNT(*)
	FROM users
	WHERE ($1 = '' OR full_name ILIKE '%' || $1 || '%' OR username ILIKE '%' || $1 || '%' OR email ILIKE '%' || $1 || '%')
	`

	var total int
	if err := s.db.QueryRow(ctx, countQuery, filters.Search).Scan(&total); err != nil {
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database count query failed for users listing", s.logAttrs(ctx)...)
		return nil, 0, fmt.Errorf("count users: %w", err)
	}

	query := `
	SELECT id, full_name, username, email, password_hash, role, bio, created_at, updated_at
	FROM users
	WHERE ($1 = '' OR full_name ILIKE '%' || $1 || '%' OR username ILIKE '%' || $1 || '%' OR email ILIKE '%' || $1 || '%')
	ORDER BY id
	LIMIT $2 OFFSET $3
	`

	rows, err := s.db.Query(ctx, query, filters.Search, filters.Limit, (filters.Page-1)*filters.Limit)
	if err != nil {
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database users listing query failed", s.logAttrs(ctx)...)
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]models.User, 0, filters.Limit)
	for rows.Next() {
		var user models.User
		if err := rows.Scan(
			&user.ID,
			&user.FullName,
			&user.Username,
			&user.Email,
			&user.PasswordHash,
			&user.Role,
			&user.Bio,
			&user.CreatedAt,
			&user.UpdatedAt,
		); err != nil {
			observability.RecordSpanError(span, err)
			return nil, 0, fmt.Errorf("scan user row: %w", err)
		}

		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		observability.RecordSpanError(span, err)
		return nil, 0, fmt.Errorf("iterate users: %w", err)
	}

	s.logger.InfoContext(ctx, "database users listing completed", s.logAttrs(ctx,
		attribute.Int("users.returned", len(users)),
		attribute.Int("users.total", total),
	)...)

	return users, total, nil
}

func (s *Store) ListPosts(ctx context.Context, filters models.PostFilters) ([]models.Post, int, error) {
	ctx, span := s.startDBSpan(ctx, "list-posts", "posts.search",
		attribute.Int("pagination.page", filters.Page),
		attribute.Int("pagination.limit", filters.Limit),
		attribute.String("search.query", filters.Search),
		attribute.String("post.status", filters.Status),
		attribute.Int64("author.id", filters.AuthorID),
	)
	defer span.End()

	countQuery := `
	SELECT COUNT(*)
	FROM posts
	WHERE ($1 = '' OR status = $1)
	  AND ($2 = '' OR title ILIKE '%' || $2 || '%' OR content ILIKE '%' || $2 || '%')
	  AND ($3 = 0 OR author_id = $3)
	`

	var total int
	if err := s.db.QueryRow(ctx, countQuery, filters.Status, filters.Search, filters.AuthorID).Scan(&total); err != nil {
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database count query failed for post feed", s.logAttrs(ctx)...)
		return nil, 0, fmt.Errorf("count posts: %w", err)
	}

	query := `
	SELECT
		p.id,
		p.title,
		p.slug,
		p.excerpt,
		p.content,
		p.status,
		p.published_at,
		p.created_at,
		p.updated_at,
		u.id,
		u.full_name,
		u.username,
		u.email,
		u.role
	FROM posts p
	INNER JOIN users u ON u.id = p.author_id
	WHERE ($1 = '' OR p.status = $1)
	  AND ($2 = '' OR p.title ILIKE '%' || $2 || '%' OR p.content ILIKE '%' || $2 || '%')
	  AND ($3 = 0 OR p.author_id = $3)
	ORDER BY COALESCE(p.published_at, p.created_at) DESC, p.id DESC
	LIMIT $4 OFFSET $5
	`

	rows, err := s.db.Query(ctx, query, filters.Status, filters.Search, filters.AuthorID, filters.Limit, (filters.Page-1)*filters.Limit)
	if err != nil {
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database post feed query failed", s.logAttrs(ctx)...)
		return nil, 0, fmt.Errorf("list posts: %w", err)
	}
	defer rows.Close()

	posts := make([]models.Post, 0, filters.Limit)
	for rows.Next() {
		post, err := scanPost(rows)
		if err != nil {
			observability.RecordSpanError(span, err)
			return nil, 0, err
		}

		posts = append(posts, post)
	}

	if err := rows.Err(); err != nil {
		observability.RecordSpanError(span, err)
		return nil, 0, fmt.Errorf("iterate posts: %w", err)
	}

	s.logger.InfoContext(ctx, "database post feed query completed", s.logAttrs(ctx,
		attribute.Int("posts.returned", len(posts)),
		attribute.Int("posts.total", total),
	)...)

	return posts, total, nil
}

func (s *Store) GetPostByID(ctx context.Context, id int64) (*models.Post, error) {
	ctx, span := s.startDBSpan(ctx, "select-post-by-id", "posts.select", attribute.Int64("post.id", id))
	defer span.End()

	query := `
	SELECT
		p.id,
		p.title,
		p.slug,
		p.excerpt,
		p.content,
		p.status,
		p.published_at,
		p.created_at,
		p.updated_at,
		u.id,
		u.full_name,
		u.username,
		u.email,
		u.role
	FROM posts p
	INNER JOIN users u ON u.id = p.author_id
	WHERE p.id = $1
	`

	row := s.db.QueryRow(ctx, query, id)
	post, err := scanPost(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.logger.WarnContext(ctx, "database lookup returned no post by id", s.logAttrs(ctx, attribute.Int64("post.id", id))...)
			return nil, nil
		}
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database lookup failed for post by id", s.logAttrs(ctx, attribute.Int64("post.id", id))...)
		return nil, err
	}

	s.logger.InfoContext(ctx, "database lookup returned post by id", s.logAttrs(ctx,
		attribute.Int64("post.id", id),
		attribute.Int64("author.id", post.Author.ID),
	)...)
	return &post, nil
}

func (s *Store) CreatePost(ctx context.Context, authorID int64, input models.CreatePostRequest) (*models.Post, error) {
	ctx, span := s.startDBSpan(ctx, "insert-post", "posts.insert",
		attribute.Int64("author.id", authorID),
		attribute.String("post.title", strings.TrimSpace(input.Title)),
		attribute.String("post.status", input.Status),
	)
	defer span.End()

	status := normalizeStatus(input.Status)
	slug, err := s.uniqueSlug(ctx, utils.Slugify(input.Title), 0)
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}

	var publishedAt *time.Time
	if status == "published" {
		now := time.Now().UTC()
		publishedAt = &now
	}

	query := `
	INSERT INTO posts (author_id, title, slug, excerpt, content, status, published_at, created_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, NOW(), NOW())
	RETURNING id
	`

	var postID int64
	if err := s.db.QueryRow(ctx, query, authorID, strings.TrimSpace(input.Title), strings.TrimSpace(slug), strings.TrimSpace(input.Excerpt), strings.TrimSpace(input.Content), status, publishedAt).Scan(&postID); err != nil {
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database insert failed for post creation", s.logAttrs(ctx, attribute.Int64("author.id", authorID))...)
		return nil, fmt.Errorf("create post: %w", err)
	}

	s.logger.InfoContext(ctx, "database insert completed for post creation", s.logAttrs(ctx,
		attribute.Int64("post.id", postID),
		attribute.Int64("author.id", authorID),
	)...)

	return s.GetPostByID(ctx, postID)
}

func (s *Store) UpdatePost(ctx context.Context, postID int64, input models.CreatePostRequest) (*models.Post, error) {
	ctx, span := s.startDBSpan(ctx, "update-post", "posts.update",
		attribute.Int64("post.id", postID),
		attribute.String("post.title", strings.TrimSpace(input.Title)),
		attribute.String("post.status", input.Status),
	)
	defer span.End()

	status := normalizeStatus(input.Status)
	slug, err := s.uniqueSlug(ctx, utils.Slugify(input.Title), postID)
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}

	query := `
	UPDATE posts
	SET
		title = $2,
		slug = $3,
		excerpt = $4,
		content = $5,
		status = $6,
		published_at = CASE
			WHEN $6 = 'published' AND published_at IS NULL THEN NOW()
			WHEN $6 = 'draft' THEN NULL
			ELSE published_at
		END,
		updated_at = NOW()
	WHERE id = $1
	`

	if _, err := s.db.Exec(ctx, query, postID, strings.TrimSpace(input.Title), strings.TrimSpace(slug), strings.TrimSpace(input.Excerpt), strings.TrimSpace(input.Content), status); err != nil {
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database update failed for post", s.logAttrs(ctx, attribute.Int64("post.id", postID))...)
		return nil, fmt.Errorf("update post: %w", err)
	}

	s.logger.InfoContext(ctx, "database update completed for post", s.logAttrs(ctx, attribute.Int64("post.id", postID))...)
	return s.GetPostByID(ctx, postID)
}

func (s *Store) DeletePost(ctx context.Context, postID int64) error {
	ctx, span := s.startDBSpan(ctx, "delete-post", "posts.delete", attribute.Int64("post.id", postID))
	defer span.End()

	if _, err := s.db.Exec(ctx, "DELETE FROM posts WHERE id = $1", postID); err != nil {
		observability.RecordSpanError(span, err)
		s.logger.ErrorContext(ctx, "database delete failed for post", s.logAttrs(ctx, attribute.Int64("post.id", postID))...)
		return fmt.Errorf("delete post: %w", err)
	}

	s.logger.InfoContext(ctx, "database delete completed for post", s.logAttrs(ctx, attribute.Int64("post.id", postID))...)
	return nil
}

func (s *Store) uniqueSlug(ctx context.Context, base string, excludePostID int64) (string, error) {
	ctx, span := s.startDBSpan(ctx, "check-unique-slug", "posts.slug.lookup",
		attribute.String("post.slug.base", base),
		attribute.Int64("post.id.exclude", excludePostID),
	)
	defer span.End()

	slug := strings.TrimSpace(base)
	if slug == "" {
		slug = "post"
	}

	for attempt := 0; attempt < 5000; attempt++ {
		candidate := slug
		if attempt > 0 {
			candidate = fmt.Sprintf("%s-%d", slug, attempt+1)
		}

		var exists bool
		query := "SELECT EXISTS (SELECT 1 FROM posts WHERE slug = $1 AND id <> $2)"
		if err := s.db.QueryRow(ctx, query, candidate, excludePostID).Scan(&exists); err != nil {
			observability.RecordSpanError(span, err)
			s.logger.ErrorContext(ctx, "database slug uniqueness check failed", s.logAttrs(ctx, attribute.String("post.slug", candidate))...)
			return "", fmt.Errorf("check slug: %w", err)
		}

		if !exists {
			s.logger.InfoContext(ctx, "database slug uniqueness check found available slug", s.logAttrs(ctx, attribute.String("post.slug", candidate))...)
			return candidate, nil
		}
	}

	err := fmt.Errorf("could not generate unique slug")
	observability.RecordSpanError(span, err)
	return "", err
}

func (s *Store) startDBSpan(ctx context.Context, operation string, querySummary string, attrs ...attribute.KeyValue) (context.Context, oteltrace.Span) {
	baseAttrs := []attribute.KeyValue{
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation.name", operation),
		attribute.String("db.collection.name", s.cfg.DBName),
		attribute.String("db.query.summary", querySummary),
		attribute.String("network.peer.address", s.cfg.DBHost),
		attribute.String("server.address", s.cfg.DBHost),
		attribute.String("server.port", s.cfg.DBPort),
	}
	baseAttrs = append(baseAttrs, attrs...)

	return observability.StartLogicalServiceSpan(ctx, tracer, "postgres-primary", operation, baseAttrs...)
}

func (s *Store) logAttrs(ctx context.Context, attrs ...attribute.KeyValue) []any {
	items := make([]any, 0, len(attrs)+4)
	for _, attr := range observability.TraceAttrs(ctx) {
		items = append(items, attr)
	}
	for _, attr := range attrs {
		items = append(items, attr.Key, attr.Value.AsInterface())
	}
	items = append(items,
		"db.system", "postgresql",
		"db.name", s.cfg.DBName,
		"db.host", s.cfg.DBHost,
		"db.port", s.cfg.DBPort,
	)
	return items
}

func normalizeStatus(status string) string {
	if strings.EqualFold(strings.TrimSpace(status), "draft") {
		return "draft"
	}
	return "published"
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPost(scanner rowScanner) (models.Post, error) {
	var post models.Post
	var publishedAt *time.Time

	err := scanner.Scan(
		&post.ID,
		&post.Title,
		&post.Slug,
		&post.Excerpt,
		&post.Content,
		&post.Status,
		&publishedAt,
		&post.CreatedAt,
		&post.UpdatedAt,
		&post.Author.ID,
		&post.Author.FullName,
		&post.Author.Username,
		&post.Author.Email,
		&post.Author.Role,
	)
	if err != nil {
		return models.Post{}, fmt.Errorf("scan post row: %w", err)
	}

	post.PublishedAt = publishedAt
	return post, nil
}
