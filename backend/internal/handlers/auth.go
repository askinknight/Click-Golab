package handlers

import (
	"strings"

	"blogapi/internal/config"
	"blogapi/internal/models"
	"blogapi/internal/observability"
	"blogapi/internal/store"
	"blogapi/internal/utils"

	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	store *store.Store
	cfg   config.Config
}

var (
	handlerTracer = otel.Tracer("blogapi/internal/handlers")
	authLogger    = observability.Logger("auth-service")
)

func NewAuthHandler(store *store.Store, cfg config.Config) *AuthHandler {
	return &AuthHandler{store: store, cfg: cfg}
}

func (h *AuthHandler) Login(c *fiber.Ctx) error {
	ctx, span := observability.StartLogicalServiceSpan(
		c.UserContext(),
		handlerTracer,
		"auth-service",
		"login",
		attribute.String("http.route", "/api/v1/auth/login"),
	)
	defer span.End()
	c.SetUserContext(ctx)

	var req models.LoginRequest
	if err := c.BodyParser(&req); err != nil {
		observability.RecordSpanError(span, err)
		authLogger.WarnContext(ctx, "login payload could not be parsed", slogAttrs(ctx, attribute.String("auth.stage", "parse-body"))...)
		return writeError(c, fiber.StatusBadRequest, "invalid json body")
	}

	req.Identity = strings.TrimSpace(req.Identity)
	req.Password = strings.TrimSpace(req.Password)
	if req.Identity == "" || req.Password == "" {
		authLogger.WarnContext(ctx, "login rejected because credentials are incomplete", slogAttrs(ctx, attribute.String("auth.identity", req.Identity))...)
		return writeError(c, fiber.StatusBadRequest, "identity and password are required")
	}

	authLogger.InfoContext(ctx, "login attempt received", slogAttrs(ctx, attribute.String("auth.identity", req.Identity))...)

	user, err := h.store.GetUserByIdentity(ctx, req.Identity)
	if err != nil {
		observability.RecordSpanError(span, err)
		authLogger.ErrorContext(ctx, "login failed while loading account", slogAttrs(ctx, attribute.String("auth.identity", req.Identity))...)
		return writeError(c, fiber.StatusInternalServerError, "failed to query user")
	}
	if user == nil {
		authLogger.WarnContext(ctx, "login denied because account was not found", slogAttrs(ctx, attribute.String("auth.identity", req.Identity))...)
		return writeError(c, fiber.StatusUnauthorized, "invalid login credentials")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		authLogger.WarnContext(ctx, "login denied because password validation failed", slogAttrs(ctx, attribute.String("auth.identity", req.Identity), attribute.Int64("user.id", user.ID))...)
		return writeError(c, fiber.StatusUnauthorized, "invalid login credentials")
	}

	token, err := utils.GenerateToken(*user, h.cfg.JWTSecret)
	if err != nil {
		observability.RecordSpanError(span, err)
		authLogger.ErrorContext(ctx, "login succeeded but token generation failed", slogAttrs(ctx, attribute.Int64("user.id", user.ID))...)
		return writeError(c, fiber.StatusInternalServerError, "failed to create token")
	}

	authLogger.InfoContext(ctx, "login completed and token issued", slogAttrs(ctx,
		attribute.Int64("user.id", user.ID),
		attribute.String("auth.role", user.Role),
		attribute.String("auth.identity", user.Email),
	)...)

	return c.JSON(fiber.Map{
		"message": "login successful",
		"token":   token,
		"user": fiber.Map{
			"id":         user.ID,
			"full_name":  user.FullName,
			"username":   user.Username,
			"email":      user.Email,
			"role":       user.Role,
			"created_at": user.CreatedAt,
		},
	})
}

func (h *AuthHandler) Me(c *fiber.Ctx) error {
	ctx, span := observability.StartLogicalServiceSpan(
		c.UserContext(),
		handlerTracer,
		"auth-service",
		"me",
		attribute.String("http.route", "/api/v1/auth/me"),
	)
	defer span.End()
	c.SetUserContext(ctx)

	user := getAuthUser(c)
	if user == nil {
		authLogger.WarnContext(ctx, "profile lookup denied because no authenticated user was attached", slogAttrs(ctx)...)
		return writeError(c, fiber.StatusUnauthorized, "unauthorized")
	}

	authLogger.InfoContext(ctx, "profile lookup returned authenticated user", slogAttrs(ctx,
		attribute.Int64("user.id", user.ID),
		attribute.String("auth.role", user.Role),
	)...)

	return c.JSON(fiber.Map{"user": user})
}
