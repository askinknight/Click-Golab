package handlers

import (
	"strings"

	"blogapi/internal/config"
	"blogapi/internal/models"
	"blogapi/internal/observability"
	"blogapi/internal/store"

	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/attribute"
)

type UserHandler struct {
	store *store.Store
	cfg   config.Config
}

var userLogger = observability.Logger("user-directory-service")

func NewUserHandler(store *store.Store, cfg config.Config) *UserHandler {
	return &UserHandler{store: store, cfg: cfg}
}

func (h *UserHandler) List(c *fiber.Ctx) error {
	page, limit := parsePagination(c)
	ctx, span := observability.StartLogicalServiceSpan(
		c.UserContext(),
		handlerTracer,
		"user-directory-service",
		"list-users",
		attribute.Int("pagination.page", page),
		attribute.Int("pagination.limit", limit),
	)
	defer span.End()
	c.SetUserContext(ctx)

	filters := models.UserFilters{
		Page:   page,
		Limit:  limit,
		Search: strings.TrimSpace(c.Query("search")),
	}

	userLogger.InfoContext(ctx, "user directory query started", slogAttrs(ctx,
		attribute.Int("pagination.page", page),
		attribute.Int("pagination.limit", limit),
		attribute.String("search.query", filters.Search),
	)...)

	users, total, err := h.store.ListUsers(ctx, filters)
	if err != nil {
		observability.RecordSpanError(span, err)
		userLogger.ErrorContext(ctx, "user directory query failed", slogAttrs(ctx)...)
		return writeError(c, fiber.StatusInternalServerError, "failed to list users")
	}

	items := make([]fiber.Map, 0, len(users))
	for _, user := range users {
		items = append(items, fiber.Map{
			"id":         user.ID,
			"full_name":  user.FullName,
			"username":   user.Username,
			"email":      user.Email,
			"role":       user.Role,
			"bio":        user.Bio,
			"created_at": user.CreatedAt,
		})
	}

	userLogger.InfoContext(ctx, "user directory page assembled", slogAttrs(ctx,
		attribute.Int("users.returned", len(items)),
		attribute.Int("users.total", total),
	)...)

	return c.JSON(fiber.Map{
		"data": items,
		"meta": fiber.Map{
			"page":       page,
			"limit":      limit,
			"total":      total,
			"page_count": calcPageCount(total, limit),
		},
		"mock_login_password": h.cfg.SeedPassword,
	})
}
