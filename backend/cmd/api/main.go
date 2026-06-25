package main

import (
	"context"
	"log"
	"log/slog"
	"strconv"
	"time"

	"blogapi/internal/config"
	"blogapi/internal/database"
	"blogapi/internal/handlers"
	"blogapi/internal/middleware"
	"blogapi/internal/observability"
	"blogapi/internal/store"

	"github.com/gofiber/contrib/otelfiber/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	otelProviders, err := observability.Setup(ctx, cfg)
	if err != nil {
		log.Fatalf("observability setup failed: %v", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := otelProviders.Shutdown(shutdownCtx); err != nil {
			slog.Error("observability shutdown failed", slog.Any("error", err))
		}
	}()

	db, err := database.Open(ctx, cfg)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer db.Close()

	if err := database.RunMigrations(ctx, db); err != nil {
		log.Fatalf("migration failed: %v", err)
	}

	if err := database.SeedMockData(ctx, db, cfg); err != nil {
		log.Fatalf("seed failed: %v", err)
	}

	appStore := store.New(db, cfg)

	app := fiber.New(fiber.Config{
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		BodyLimit:    10 * 1024 * 1024,
	})

	port, _ := strconv.Atoi(cfg.AppPort)

	app.Use(recover.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization, traceparent, tracestate",
		AllowMethods: "GET, POST, PUT, DELETE, OPTIONS",
	}))
	app.Use(middleware.TimingAllowOrigin())
	app.Use(otelfiber.Middleware(
		otelfiber.WithTracerProvider(otelProviders.TracerProvider),
		otelfiber.WithMeterProvider(otelProviders.MeterProvider),
		otelfiber.WithPort(port),
	))
	app.Use(middleware.RequestLogging(otelProviders.Logger))

	authHandler := handlers.NewAuthHandler(appStore, cfg)
	userHandler := handlers.NewUserHandler(appStore, cfg)
	postHandler := handlers.NewPostHandler(appStore)
	authMiddleware := middleware.Protected(cfg, appStore)

	api := app.Group("/api/v1")
	api.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status":    "ok",
			"service":   "blog-api",
			"timestamp": time.Now().UTC(),
		})
	})

	api.Post("/auth/login", authHandler.Login)
	api.Get("/auth/me", authMiddleware, authHandler.Me)

	api.Get("/users", userHandler.List)

	api.Get("/posts", postHandler.List)
	api.Get("/posts/:id", postHandler.GetByID)
	api.Post("/posts", authMiddleware, postHandler.Create)
	api.Put("/posts/:id", authMiddleware, postHandler.Update)
	api.Delete("/posts/:id", authMiddleware, postHandler.Delete)

	slog.Info("blog API listening",
		slog.String("url", "http://localhost:"+cfg.AppPort),
		slog.String("otlp_endpoint", cfg.OTLPEndpoint),
	)
	if err := app.Listen(":" + cfg.AppPort); err != nil {
		log.Fatalf("fiber failed: %v", err)
	}
}
