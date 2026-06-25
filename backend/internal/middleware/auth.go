package middleware

import (
	"strings"

	"blogapi/internal/config"
	"blogapi/internal/store"
	"blogapi/internal/utils"

	"github.com/gofiber/fiber/v2"
)

func Protected(cfg config.Config, store *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := strings.TrimSpace(c.Get("Authorization"))
		if header == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "missing authorization header"})
		}

		const prefix = "Bearer "
		if !strings.HasPrefix(header, prefix) {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid authorization format"})
		}

		token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
		claims, err := utils.ParseToken(token, cfg.JWTSecret)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid or expired token"})
		}

		user, err := store.GetUserByID(c.UserContext(), claims.UserID)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load user"})
		}
		if user == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "user no longer exists"})
		}

		c.Locals("authUser", user)
		return c.Next()
	}
}
