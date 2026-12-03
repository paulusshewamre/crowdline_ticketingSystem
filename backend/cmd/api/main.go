package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"daftech/backend/internal/config"
	"daftech/backend/internal/utils"

	"daftech/backend/internal/database"
	"daftech/backend/internal/handlers"
)

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	logger := utils.NewLogger()

	// Load application configuration.
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration failed", "error", err)
		return err
	}

	// Configure Gin.
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	// Connect to PostgreSQL.
	dbCtx, dbCancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer dbCancel()

	db, err := database.Connect(
		dbCtx,
		cfg.DatabaseURL,
		database.PoolConfig{
			MaxOpenConns:           cfg.DBMaxOpenConns,
			MaxIdleConns:           cfg.DBMaxIdleConns,
			ConnMaxLifetimeMinutes: cfg.DBConnMaxLifetimeMinutes,
			ConnMaxIdleTimeMinutes: cfg.DBConnMaxIdleTimeMinutes,
		},
	)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		return err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	logger.Info("database connected successfully")

	router := gin.New()
	router.GET("/health", handlers.HealthCheck(db))

	// HTTP server configuration.
	server := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Listen for operating system shutdown signals.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	serverErrors := make(chan error, 1)

	// Start the HTTP server.
	go func() {
		logger.Info(
			"HTTP server starting",
			"address", server.Addr,
			"environment", cfg.AppEnv,
		)

		err := server.ListenAndServe()

		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
			return
		}

		serverErrors <- nil
	}()

	// Wait for either a server error or a shutdown signal.
	select {
	case err := <-serverErrors:
		if err != nil {
			logger.Error("HTTP server failed", "error", err)
			return err
		}

		return nil

	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	// Give active requests time to finish.
	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)

		if closeErr := server.Close(); closeErr != nil {
			return errors.Join(err, closeErr)
		}

		return err
	}

	logger.Info("HTTP server stopped gracefully")

	return nil
}
