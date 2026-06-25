package handlers

import (
	"context"
	"strconv"
	"strings"

	"blogapi/internal/models"
	"blogapi/internal/observability"

	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/attribute"
)

func writeError(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"error": message})
}

func parsePagination(c *fiber.Ctx) (int, int) {
	page := parseIntWithDefault(c.Query("page"), 1)
	limit := parseIntWithDefault(c.Query("limit"), 20)

	if page < 1 {
		page = 1
	}

	if limit < 1 {
		limit = 20
	}

	if limit > 100 {
		limit = 100
	}

	return page, limit
}

func parseIntWithDefault(raw string, fallback int) int {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func getAuthUser(c *fiber.Ctx) *models.User {
	user, _ := c.Locals("authUser").(*models.User)
	return user
}

func normalizeOptionalText(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func calcPageCount(total, limit int) int {
	if total == 0 {
		return 0
	}
	if total%limit == 0 {
		return total / limit
	}
	return (total / limit) + 1
}

func slogAttrs(ctx context.Context, attrs ...attribute.KeyValue) []any {
	items := make([]any, 0, len(attrs)+4)
	for _, attr := range observability.TraceAttrs(ctx) {
		items = append(items, attr)
	}
	for _, attr := range attrs {
		items = append(items, attr.Key, attr.Value.AsInterface())
	}
	return items
}
