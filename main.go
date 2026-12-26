package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gaurav2025-gv/mv/db"
	"github.com/gaurav2025-gv/mv/handlers"
	"github.com/gaurav2025-gv/mv/repository"
	"github.com/gaurav2025-gv/mv/service"
	"github.com/gaurav2025-gv/mv/middleware"
	"github.com/gaurav2025-gv/mv/storage"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	_ = godotenv.Load()
	port := os.Getenv("PORT")
	if port == "" {
		port = "8090"
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	database, err := db.Connect(dbURL)
	if err != nil {
		slog.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer database.Close()

	slog.Info("database connected")

	if err := db.Migrate(database, "migrations"); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		slog.Error("JWT_SECRET is required")
		os.Exit(1)
	}

	var store storage.Store
	if bucket := os.Getenv("S3_BUCKET"); bucket != "" {
		region := os.Getenv("S3_REGION")
		if region == "" {
			region = "us-east-1"
		}
		store, err = storage.NewS3Store(context.Background(), storage.S3Config{
			Endpoint:  os.Getenv("S3_ENDPOINT"),
			Region:    region,
			Bucket:    bucket,
			AccessKey: os.Getenv("S3_ACCESS_KEY"),
			SecretKey: os.Getenv("S3_SECRET_KEY"),
		})
		if err != nil {
			slog.Error("s3 storage init failed", "error", err)
			os.Exit(1)
		}
		slog.Info("using s3 storage", "bucket", bucket)
	} else {
		store, err = storage.NewLocalStore("uploads")
		if err != nil {
			slog.Error("local storage init failed", "error", err)
			os.Exit(1)
		}
		slog.Info("using local storage")
	}

	router := gin.New()
	authLimiter := middleware.NewRateLimiter(0.2, 10) // 1 req / 5s steady, burst 10
    apiLimiter := middleware.NewRateLimiter(5, 30)    // 5 req / s steady, burst 30
	router.Use(gin.Recovery())
	router.Use(middleware.RequestLogger())
	protected := router.Group("/")
    protected.Use(middleware.RequireAuth([]byte(jwtSecret)))
	protected.Use(middleware.RateLimit(apiLimiter))

	router.GET("/health/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "alive"})
	})
	router.GET("/health/ready", func(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	if err := database.PingContext(ctx); err != nil {
		slog.Error("readiness check failed", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ready"})
})

	userRepo := &repository.UserRepository{DB: database}
	userService := &service.UserService{Repo: userRepo}
	authHandler := &handlers.AuthHandler{Users: userService, JWTSecret: []byte(jwtSecret)}
	fileRepo := &repository.FileRepository{DB: database}
	fileService := &service.FileService{Repo: fileRepo, Store: store}
    fileHandler := &handlers.FileHandler{Files: fileService}
     
    authGroup := router.Group("/auth")
    authGroup.Use(middleware.RateLimit(authLimiter))
    authGroup.POST("/signup", authHandler.Signup)
    authGroup.POST("/login", authHandler.Login)
    authGroup.POST("/refresh", authHandler.Refresh)
    authGroup.POST("/logout", authHandler.Logout)
	protected.GET("/me", authHandler.Me)
	protected.POST("/files", fileHandler.Upload)
	protected.POST("/files/presign", fileHandler.PresignUpload)
	protected.POST("/files/:id/confirm", fileHandler.ConfirmUpload)
	protected.GET("/files", fileHandler.List)
	protected.GET("/files/:id", fileHandler.Download)
	protected.GET("/files/:id/url", fileHandler.DownloadURL)
	protected.DELETE("/files/:id", fileHandler.Delete)

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		slog.Info("server started", "port", port)
		err := srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()
	<-ctx.Done()
	slog.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown failed", "error", err)
	}
}
