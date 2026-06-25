package middleware

import "github.com/gofiber/fiber/v2"

func TimingAllowOrigin() fiber.Handler {
	return func(c *fiber.Ctx) error {
		origin := c.Get("Origin")
		if origin != "" {
			c.Set("Timing-Allow-Origin", origin)
		}

		return c.Next()
	}
}
