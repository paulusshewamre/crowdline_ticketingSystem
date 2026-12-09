// @title DAFTECH Event Ticketing Management System API
// @version 1.0
// @description REST API for the DAFTECH Event Ticketing Management System.
// @description Provides endpoints for event ticketing, reservations, payments, and administration.
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter your JWT access token in the format: Bearer <token>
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
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/gorm"

	"daftech/backend/internal/config"
	"daftech/backend/internal/database"
	"daftech/backend/internal/handlers"
	"daftech/backend/internal/integrations/storage"
	"daftech/backend/internal/middleware"
	"daftech/backend/internal/models"
	"daftech/backend/internal/repositories"
	"daftech/backend/internal/services"
	"daftech/backend/internal/utils"

	_ "daftech/backend/docs"

	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

const defaultAuthRateLimitPerMinute = 20

// RouterOptions configures HTTP middleware, security policies, and route dependencies.
type RouterOptions struct {
	DB                    *gorm.DB
	Logger                *slog.Logger
	EnableSwagger         bool
	CookieSecure          bool
	JWTSecret             string
	AccessTokenTTLMinutes int
	RefreshTokenTTLDays   int
	CORSAllowedOrigins    []string
	UploadDir             string
	AuthRateLimitPerMin   int
}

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

	router, err := newRouterWithOptions(RouterOptions{
		DB:                    db,
		Logger:                logger,
		EnableSwagger:         cfg.EnableSwagger,
		CookieSecure:          cfg.CookieSecure,
		JWTSecret:             cfg.JWTSecret,
		AccessTokenTTLMinutes: cfg.AccessTokenTTLMinutes,
		RefreshTokenTTLDays:   cfg.RefreshTokenTTLDays,
		CORSAllowedOrigins:    cfg.CORSAllowedOrigins,
		UploadDir:             cfg.UploadDir,
		AuthRateLimitPerMin:   defaultAuthRateLimitPerMinute,
	})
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
	return newRouterWithOptions(RouterOptions{
		DB:                    db,
		Logger:                logger,
		EnableSwagger:         enableSwagger,
		CookieSecure:          false,
		JWTSecret:             "test-only-fallback-secret-0123456789abcdef",
		AccessTokenTTLMinutes: 15,
		RefreshTokenTTLDays:   7,
		CORSAllowedOrigins:    []string{"http://localhost:4200"},
		AuthRateLimitPerMin:   defaultAuthRateLimitPerMinute,
		UploadDir:             filepath.Join(os.TempDir(), "daftech-test-uploads-"+newRequestID()),
	})
}

func newRouterWithOptions(opts RouterOptions) (*gin.Engine, error) {
	if opts.AccessTokenTTLMinutes <= 0 {
		opts.AccessTokenTTLMinutes = 15
	}
	if opts.RefreshTokenTTLDays <= 0 {
		opts.RefreshTokenTTLDays = 7
	}
	if len(opts.CORSAllowedOrigins) == 0 {
		opts.CORSAllowedOrigins = []string{"http://localhost:4200"}
	}
	if opts.AuthRateLimitPerMin <= 0 {
		opts.AuthRateLimitPerMin = defaultAuthRateLimitPerMinute
	}

	jwtManager, err := utils.NewJWTManager(
		opts.JWTSecret,
		time.Duration(opts.AccessTokenTTLMinutes)*time.Minute,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize JWT manager: %w", err)
	}

	txManager := database.NewTransactionManager(opts.DB)
	userRepo := repositories.NewUserRepository(opts.DB)
	tokenRepo := repositories.NewRefreshTokenRepository(opts.DB)
	auditRepo := repositories.NewAuditLogRepository(opts.DB)

	refreshTTL := time.Duration(opts.RefreshTokenTTLDays) * 24 * time.Hour

	authService, err := services.NewAuthService(
		txManager,
		userRepo,
		tokenRepo,
		auditRepo,
		jwtManager,
		refreshTTL,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize auth service: %w", err)
	}

	userService, err := services.NewUserService(
		txManager,
		userRepo,
		tokenRepo,
		auditRepo,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize user service: %w", err)
	}

	authHandler := handlers.NewAuthHandler(
		authService,
		opts.CookieSecure,
		refreshTTL,
		opts.CORSAllowedOrigins,
	)
	uploadDir := strings.TrimSpace(opts.UploadDir)
	if uploadDir == "" {
		return nil, fmt.Errorf("upload directory cannot be empty")
	}
	storageSvc, err := storage.NewLocalStorageService(uploadDir)
	if err != nil {
		return nil, fmt.Errorf("initialize storage service: %w", err)
	}

	organizerRepo := repositories.NewOrganizerRepository(opts.DB)
	organizerDocRepo := repositories.NewOrganizerDocumentRepository(opts.DB)
	notificationRepo := repositories.NewNotificationRepository(opts.DB)

	organizerService, err := services.NewOrganizerService(
		txManager,
		userRepo,
		organizerRepo,
		organizerDocRepo,
		notificationRepo,
		auditRepo,
		storageSvc,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize organizer service: %w", err)
	}
	organizerService.SetLogger(opts.Logger)

	notificationService, err := services.NewNotificationService(notificationRepo)
	if err != nil {
		return nil, fmt.Errorf("initialize notification service: %w", err)
	}

	userHandler := handlers.NewUserHandler(userService)
	organizerHandler := handlers.NewOrganizerHandler(organizerService, storageSvc)
	notificationHandler := handlers.NewNotificationHandler(notificationService)

	authRateLimiter := middleware.NewRateLimiter(opts.AuthRateLimitPerMin, time.Minute)
	jwtAuth := middleware.JWTAuth(jwtManager, userRepo)
	optionalJWTAuth := middleware.OptionalJWTAuth(jwtManager, userRepo)

	router := gin.New()

	if err := router.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}

	router.Use(
		requestIDMiddleware(),
		middleware.RequestLogger(opts.Logger),
		recoveryMiddleware(opts.Logger),
		middleware.SecurityHeaders(opts.CookieSecure),
		middleware.CORS(opts.CORSAllowedOrigins),
		routeAwareMaxBodySizeMiddleware(middleware.DefaultMaxRequestBodyBytes, storage.MaxMultipartRequestBytes),
	)

	router.GET("/health", handlers.HealthCheck(opts.DB))

	if opts.EnableSwagger {
		router.GET(
			"/swagger/*any",
			ginSwagger.WrapHandler(swaggerFiles.Handler),
		)
	}

	v1 := router.Group("/api/v1")
	{
		authGroup := v1.Group("/auth")
		{
			authGroup.POST("/register", authRateLimiter.Middleware(), authHandler.Register)
			authGroup.POST("/login", authRateLimiter.Middleware(), authHandler.Login)
			authGroup.POST("/refresh", authRateLimiter.Middleware(), authHandler.Refresh)
			authGroup.POST("/logout", authRateLimiter.Middleware(), optionalJWTAuth, authHandler.Logout)

			authProtected := authGroup.Group("")
			authProtected.Use(jwtAuth)
			{
				authProtected.GET("/me", authHandler.GetMe)
				authProtected.PATCH("/me", authHandler.UpdateMe)
			}
		}

		organizersGroup := v1.Group("/organizers")
		organizersGroup.Use(jwtAuth, middleware.RequireRole(models.RoleOrganizer))
		{
			organizersGroup.POST("", organizerHandler.CreateProfile)
			organizersGroup.GET("/me", organizerHandler.GetMyProfile)
			organizersGroup.PUT("/me", organizerHandler.UpdateMyProfile)
			organizersGroup.POST("/me/documents", organizerHandler.UploadDocument)
			organizersGroup.GET("/me/documents/:docId", organizerHandler.DownloadMyDocument)
			organizersGroup.DELETE("/me/documents/:docId", organizerHandler.DeleteMyDocument)
		}

		adminGroup := v1.Group("/admin")
		adminGroup.Use(jwtAuth, middleware.RequireRole(models.RoleAdmin))
		{
			adminGroup.GET("/users", userHandler.ListUsers)
			adminGroup.PATCH("/users/:id/status", userHandler.UpdateUserStatus)
			adminGroup.GET("/organizers", organizerHandler.AdminListOrganizers)
			adminGroup.GET("/organizers/:id", organizerHandler.AdminGetOrganizer)
			adminGroup.GET("/organizers/:id/documents/:docId", organizerHandler.AdminDownloadDocument)
			adminGroup.PATCH("/organizers/:id/approve", organizerHandler.AdminApproveOrganizer)
			adminGroup.PATCH("/organizers/:id/reject", organizerHandler.AdminRejectOrganizer)
		}

		notificationsGroup := v1.Group("/notifications")
		notificationsGroup.Use(jwtAuth)
		{
			notificationsGroup.GET("", notificationHandler.ListMyNotifications)
			notificationsGroup.PATCH("/:id/read", notificationHandler.MarkNotificationRead)
		}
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

func routeAwareMaxBodySizeMiddleware(defaultLimit, multipartUploadLimit int64) gin.HandlerFunc {
	defaultLimiter := middleware.MaxBodySize(defaultLimit)
	uploadLimiter := middleware.MaxBodySize(multipartUploadLimit)

	return func(c *gin.Context) {
		if c.Request.Method == http.MethodPost && c.Request.URL.Path == "/api/v1/organizers/me/documents" {
			uploadLimiter(c)
			return
		}
		defaultLimiter(c)
	}
}
