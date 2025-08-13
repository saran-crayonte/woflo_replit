package main

import (
	"embed"
	"github.com/gofiber/fiber/v2/middleware/filesystem"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"woflo/config"
	"woflo/database"
	"woflo/handlers"
	"woflo/middleware"
	"woflo/routes"
)

//go:embed all:build
var embedDirStatic embed.FS

func main() {
	// Load configuration
	cfg := config.LoadConfig()

	// Connect to database
	database.ConnectDatabase()

	// Create Fiber app
	app := fiber.New(fiber.Config{
		ErrorHandler: middleware.ErrorHandler,
		BodyLimit:    int(cfg.MaxFileSize),
	})
	app.Static("/uploads", "./uploads")
	// Add middleware
	app.Use(recover.New())
	app.Use(logger.New())

	// CORS configuration
	//app.Use(cors.New(cors.Config{
	//	AllowOrigins:     cfg.CORSOrigins,
	//	AllowMethods:     cfg.CORSMethods,
	//	AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
	//	AllowCredentials: true,
	//}))
	app.Use(cors.New(cors.Config{AllowOrigins: "*", AllowHeaders: "*", AllowMethods: "OPTIONS,GET,POST,HEAD,PUT,PATCH,DELETE"}))

	// Health check endpoint
	app.Get("/health", func(c *fiber.Ctx) error {
		if err := database.HealthCheck(); err != nil {
			return c.Status(503).JSON(fiber.Map{
				"status":  "error",
				"message": "Database connection failed",
				"error":   err.Error(),
			})
		}

		return c.JSON(fiber.Map{
			"status":  "ok",
			"message": "Server is running",
			"version": cfg.AppVersion,
		})
	})

	// Initialize logger
	appLogger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	// Initialize handlers
	executionHandler := handlers.NewExecutionHandler(appLogger)

	// Initialize webhook handler with execution handler
	webhookHandler := handlers.NewWebhookHandler(database.DB, executionHandler)
	webhookHandler.RegisterRoutes(app)

	// Initialize scheduler
	err := handlers.InitializeScheduler()
	if err != nil {
		log.Println("Failed to initialize scheduler:", err)
	}

	// API routes
	api := app.Group("/api")
	routes.SetupRoutes(api, appLogger)

	//app.Static("/", "./build")
	//app.Get("/*", func(ctx *fiber.Ctx) error {
	//	return ctx.SendFile("build/index.html")
	//})

	// Start server
	log.Printf("🚀 Server starting on %s", cfg.GetServerAddress())
	log.Printf("📊 Environment: %s", cfg.AppEnv)
	log.Printf("💾 Database: %s:%s/%s", cfg.DBHost, cfg.DBPort, cfg.DBName)

	// Create a subfilesystem pointing to the "build" directory
	staticFiles, err := fs.Sub(embedDirStatic, "build")
	if err != nil {
		log.Printf("Failed to create subfilesystem: %v", err)
		return
	}
	app.Use("/", filesystem.New(filesystem.Config{
		Root:         http.FS(staticFiles),
		Browse:       false,
		MaxAge:       3600,
		NotFoundFile: "index.html", // Serve index.html for not found paths
	}))

	if err := app.Listen(":" + cfg.Port); err != nil {
		log.Fatal("Failed to start server:", err)
	}
}
