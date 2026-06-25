package middleware

import (
	"fmt"
	"log/slog"
	"time"

	"blogapi/internal/observability"

	"github.com/gofiber/fiber/v2"
)

func RequestLogging(logger *slog.Logger) fiber.Handler {
	gatewayLogger := logger.With(slog.String("service.role", "api-gateway"))

	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		duration := time.Since(start)

		statusCode := c.Response().StatusCode()
		message, level := classifyRequestLog(c.Method(), c.Path(), statusCode)
		attrs := []any{
			slog.String("http.method", c.Method()),
			slog.String("url.path", c.Path()),
			slog.Int("http.status_code", statusCode),
			slog.Int64("http.response.body.size", int64(len(c.Response().Body()))),
			slog.String("client.address", c.IP()),
			slog.String("user_agent.original", c.Get("User-Agent")),
			slog.Duration("http.server.duration", duration),
			slog.String("route.path", c.Route().Path),
		}

		for _, attr := range observability.TraceAttrs(c.UserContext()) {
			attrs = append(attrs, attr)
		}

		switch level {
		case slog.LevelError:
			gatewayLogger.ErrorContext(c.UserContext(), message, attrs...)
		case slog.LevelWarn:
			gatewayLogger.WarnContext(c.UserContext(), message, attrs...)
		default:
			gatewayLogger.InfoContext(c.UserContext(), message, attrs...)
		}

		return err
	}
}

func classifyRequestLog(method, path string, statusCode int) (string, slog.Level) {
	switch {
	case statusCode >= 500:
		return fmt.Sprintf("request crashed through %s %s", method, path), slog.LevelError
	case statusCode >= 400:
		return fmt.Sprintf("request returned client error on %s %s", method, path), slog.LevelWarn
	case method == fiber.MethodPost:
		return fmt.Sprintf("write request completed for %s", path), slog.LevelInfo
	case method == fiber.MethodDelete:
		return fmt.Sprintf("delete request completed for %s", path), slog.LevelInfo
	case path == "/api/v1/health":
		return "health probe answered successfully", slog.LevelInfo
	default:
		return fmt.Sprintf("request served successfully for %s %s", method, path), slog.LevelInfo
	}
}
