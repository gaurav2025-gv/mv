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
		slog.Error("jwt is missing")
	}

	store, err := storage.NewLocalStore("uploads")
	if err != nil {
		slog.Error("storage init failed", "error", err)
		os.Exit(1)
	}

	router := gin.New()
	router.Use(gin.Recovery())
	protected := router.Group("/")
    protected.Use(middleware.RequireAuth([]byte(jwtSecret)))

	router.GET("/health/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "alive"})
	})
	userRepo := &repository.UserRepository{DB: database}
	userService := &service.UserService{Repo: userRepo}
	authHandler := &handlers.AuthHandler{Users: userService, JWTSecret: []byte(jwtSecret)}
	fileRepo := &repository.FileRepository{DB: database}
	 
	if err := os.MkdirAll("uploads", 0o755); err != nil {
	slog.Error("failed to create upload dir", "error", err)
	os.Exit(1)
}

    fileService := &service.FileService{Repo: fileRepo,Store: store}
    fileHandler := &handlers.FileHandler{Files: fileService}

	router.POST("/auth/signup", authHandler.Signup)
	router.POST("/auth/login", authHandler.Login)
	protected.POST("/files", fileHandler.Upload)
	protected.GET("/files", fileHandler.List)
	protected.GET("/files/:id", fileHandler.Download)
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
