// @title DAFTECH Event Ticketing Management System API
// @version 1.0
// @description REST API for the DAFTECH Event Ticketing Management System.
// @description Provides endpoints for event ticketing, reservations, payments, and administration.
// @BasePath /
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/gorm"

	"daftech/backend/internal/config"
	"daftech/backend/internal/database"
	"daftech/backend/internal/handlers"
	"daftech/backend/internal/middleware"
	"daftech/backend/internal/utils"

	_ "daftech/backend/docs"

	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	logger := utils.NewLogger()

	if err := godotenv.Load(); err != nil {
		logger.Warn("No .env file found; using system environment variables")
	}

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

	router, err := newRouter(db, logger, cfg.EnableSwagger)
	if err != nil {
		logger.Error("router initialization failed", "error", err)
		return err
	}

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

func newRouter(
	db *gorm.DB,
	logger *slog.Logger,
	enableSwagger bool,
) (*gin.Engine, error) {
	router := gin.New()

	if err := router.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}

	router.Use(
		requestIDMiddleware(),
		middleware.RequestLogger(logger),
		recoveryMiddleware(logger),
		middleware.MaxBodySize(middleware.DefaultMaxRequestBodyBytes),
	)

	router.GET("/health", handlers.HealthCheck(db))

	if enableSwagger {
		router.GET(
			"/swagger/*any",
			ginSwagger.WrapHandler(swaggerFiles.Handler),
		)
	}

	return router, nil
}

func requestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := newRequestID()
		c.Set("request_id", requestID)
		c.Header("X-Request-ID", requestID)
		c.Next()
	}
}

func recoveryMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, recovered any) {
		if logger != nil {
			logger.Error(
				"HTTP request panic recovered",
				"request_id", c.GetString("request_id"),
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"panic", fmt.Sprint(recovered),
			)
		}

		handlers.RespondInternalError(c)
		c.Abort()
	})
}

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}

	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	return fmt.Sprintf(
		"%08x-%04x-%04x-%04x-%012x",
		b[0:4],
		b[4:6],
		b[6:8],
		b[8:10],
		b[10:16],
	)
}
