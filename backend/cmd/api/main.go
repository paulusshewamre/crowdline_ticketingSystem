// @title Crowdline Event Ticketing Management System API
// @version 1.0
// @description REST API for the Crowdline Event Ticketing Management System.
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

	"crowdline/backend/internal/config"
	"crowdline/backend/internal/database"
	"crowdline/backend/internal/handlers"
	"crowdline/backend/internal/integrations/skypay"
	"crowdline/backend/internal/integrations/storage"
	"crowdline/backend/internal/jobs"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/services"
	"crowdline/backend/internal/utils"

	_ "crowdline/backend/docs"

	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

const (
	defaultAuthRateLimitPerMinute     = 20
	defaultReservationTTLMinutes      = 10
	defaultReservationRateLimitPerMin = 30
	defaultPaymentRateLimitPerMin     = 20
	defaultWebhookRateLimitPerMin     = 120
)

var (
	_ handlers.OrderService           = (*services.OrderService)(nil)
	_ handlers.PaymentService         = (*services.PaymentService)(nil)
	_ handlers.TicketService          = (*services.TicketService)(nil)
	_ handlers.CommissionAdminService = (*services.CommissionAdminService)(nil)
	_ handlers.DashboardService       = (*services.DashboardService)(nil)
	_ handlers.ReportService          = (*services.ReportService)(nil)
	_ handlers.AuditLogService        = (*services.AuditLogService)(nil)
)

// RouterOptions configures HTTP middleware, security policies, and route dependencies.
type RouterOptions struct {
	DB                          *gorm.DB
	Logger                      *slog.Logger
	AppEnv                      string
	EnableSwagger               bool
	CookieSecure                bool
	JWTSecret                   string
	QRHMACSecrets               string
	AccessTokenTTLMinutes       int
	RefreshTokenTTLDays         int
	CORSAllowedOrigins          []string
	StorageProvider             string
	UploadDir                   string
	R2AccountID                 string
	R2AccessKeyID               string
	R2SecretAccessKey           string
	R2BucketName                string
	R2Endpoint                  string
	R2PublicBaseURL             string
	Storage                     storage.StorageService
	DefaultCurrency             string
	DefaultGlobalCommissionRate string
	AuthRateLimitPerMin         int
	ReservationTTLMinutes       int
	ReservationRateLimitPerMin  int
	PaymentRateLimitPerMin      int
	WebhookRateLimitPerMin      int
	SkyPayMode                  string
	SkyPayTimeoutSeconds        int
	SkyPayBaseURL               string
	SkyPayMerchantID            string
	SkyPayAPIKey                string
	SkyPayCallbackSecret        string
	SkyPayGateway               skypay.PaymentGateway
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

	storageSvc, err := storage.NewManagedStorage(context.Background(), storage.ProviderConfig{
		Provider: cfg.StorageProvider,
		LocalDir: cfg.UploadDir,
		R2: storage.R2Config{
			AccountID:         cfg.R2AccountID,
			AccessKeyID:       cfg.R2AccessKeyID,
			SecretAccessKey:   cfg.R2SecretAccessKey,
			BucketName:        cfg.R2BucketName,
			Endpoint:          cfg.R2Endpoint,
			PublicBaseURL:     cfg.R2PublicBaseURL,
			AllowInsecureHTTP: !strings.EqualFold(strings.TrimSpace(cfg.AppEnv), "production"),
		},
	})
	if err != nil {
		logger.Error("storage initialization failed", "provider", cfg.StorageProvider, "error", err)
		return err
	}
	logger.Info("storage service initialized", "provider", cfg.StorageProvider)

	router, err := newRouterWithOptions(RouterOptions{
		DB:                          db,
		Logger:                      logger,
		AppEnv:                      cfg.AppEnv,
		EnableSwagger:               cfg.EnableSwagger,
		CookieSecure:                cfg.CookieSecure,
		JWTSecret:                   cfg.JWTSecret,
		QRHMACSecrets:               cfg.QRHMACSecrets,
		AccessTokenTTLMinutes:       cfg.AccessTokenTTLMinutes,
		RefreshTokenTTLDays:         cfg.RefreshTokenTTLDays,
		CORSAllowedOrigins:          cfg.CORSAllowedOrigins,
		StorageProvider:             cfg.StorageProvider,
		UploadDir:                   cfg.UploadDir,
		R2AccountID:                 cfg.R2AccountID,
		R2AccessKeyID:               cfg.R2AccessKeyID,
		R2SecretAccessKey:           cfg.R2SecretAccessKey,
		R2BucketName:                cfg.R2BucketName,
		R2Endpoint:                  cfg.R2Endpoint,
		R2PublicBaseURL:             cfg.R2PublicBaseURL,
		Storage:                     storageSvc,
		DefaultCurrency:             cfg.DefaultCurrency,
		DefaultGlobalCommissionRate: cfg.DefaultGlobalCommissionRate,
		AuthRateLimitPerMin:         defaultAuthRateLimitPerMinute,
		ReservationTTLMinutes:       cfg.ReservationTTLMinutes,
		ReservationRateLimitPerMin:  cfg.ReservationRateLimitPerMin,
		PaymentRateLimitPerMin:      cfg.PaymentRateLimitPerMin,
		WebhookRateLimitPerMin:      cfg.WebhookRateLimitPerMin,
		SkyPayMode:                  cfg.SkyPayMode,
		SkyPayTimeoutSeconds:        cfg.SkyPayTimeoutSeconds,
		SkyPayBaseURL:               cfg.SkyPayBaseURL,
		SkyPayMerchantID:            cfg.SkyPayMerchantID,
		SkyPayAPIKey:                cfg.SkyPayAPIKey,
		SkyPayCallbackSecret:        cfg.SkyPayCallbackSecret,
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

	sweeperTxManager := database.NewTransactionManager(db)
	sweeperResRepo := repositories.NewReservationRepository(db)
	sweeper, err := jobs.NewReservationExpirySweeper(
		sweeperTxManager,
		sweeperResRepo,
		time.Duration(cfg.ReservationSweeperIntervalSeconds)*time.Second,
		100,
	)
	if err != nil {
		logger.Error("reservation expiry sweeper initialization failed", "error", err)
		return err
	}
	sweeper.SetLogger(logger)

	orphanSweeper, err := jobs.NewStorageOrphanSweeper(
		storageSvc,
		repositories.NewStorageKeyLookupRepository(db),
		time.Duration(cfg.StorageOrphanSweeperIntervalMinutes)*time.Minute,
		time.Duration(cfg.StorageOrphanMinAgeHours)*time.Hour,
		500,
	)
	if err != nil {
		logger.Error("storage orphan sweeper initialization failed", "error", err)
		return err
	}
	orphanSweeper.SetLogger(logger)

	// Listen for operating system shutdown signals.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	sweeperCtx, cancelSweeper := context.WithCancel(context.Background())
	defer func() {
		cancelSweeper()
		sweeper.Wait()
		orphanSweeper.Wait()
	}()
	sweeper.Start(sweeperCtx)
	orphanSweeper.Start(sweeperCtx)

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

	cancelSweeper()
	sweeper.Wait()
	orphanSweeper.Wait()
	logger.Info("background sweepers stopped gracefully")

	logger.Info("HTTP server stopped gracefully")

	return nil
}

func newRouter(
	db *gorm.DB,
	logger *slog.Logger,
	enableSwagger bool,
) (*gin.Engine, error) {
	return newRouterWithOptions(RouterOptions{
		DB:                          db,
		Logger:                      logger,
		AppEnv:                      "test",
		EnableSwagger:               enableSwagger,
		CookieSecure:                false,
		JWTSecret:                   "test-only-fallback-secret-0123456789abcdef",
		QRHMACSecrets:               "v1:test-only-qr-hmac-secret-0123456789abcdef",
		AccessTokenTTLMinutes:       15,
		RefreshTokenTTLDays:         7,
		CORSAllowedOrigins:          []string{"http://localhost:4200"},
		AuthRateLimitPerMin:         defaultAuthRateLimitPerMinute,
		UploadDir:                   filepath.Join(os.TempDir(), "crowdline-test-uploads-"+newRequestID()),
		DefaultCurrency:             "ETB",
		DefaultGlobalCommissionRate: "0.00",
		ReservationTTLMinutes:       defaultReservationTTLMinutes,
		ReservationRateLimitPerMin:  defaultReservationRateLimitPerMin,
		PaymentRateLimitPerMin:      defaultPaymentRateLimitPerMin,
		WebhookRateLimitPerMin:      defaultWebhookRateLimitPerMin,
		SkyPayMode:                  "mock",
		SkyPayTimeoutSeconds:        10,
		SkyPayCallbackSecret:        "test-only-skypay-callback-secret",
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
	if opts.ReservationTTLMinutes <= 0 {
		opts.ReservationTTLMinutes = defaultReservationTTLMinutes
	}
	if opts.ReservationRateLimitPerMin <= 0 {
		opts.ReservationRateLimitPerMin = defaultReservationRateLimitPerMin
	}
	if opts.PaymentRateLimitPerMin <= 0 {
		opts.PaymentRateLimitPerMin = defaultPaymentRateLimitPerMin
	}
	if opts.WebhookRateLimitPerMin <= 0 {
		opts.WebhookRateLimitPerMin = defaultWebhookRateLimitPerMin
	}
	if strings.TrimSpace(opts.DefaultCurrency) == "" {
		opts.DefaultCurrency = "ETB"
	}
	if strings.TrimSpace(opts.DefaultGlobalCommissionRate) == "" {
		opts.DefaultGlobalCommissionRate = "0.00"
	}
	if strings.TrimSpace(opts.QRHMACSecrets) == "" {
		opts.QRHMACSecrets = "v1:test-only-qr-hmac-secret-0123456789abcdef"
	}
	if strings.TrimSpace(opts.SkyPayMode) == "" {
		opts.SkyPayMode = "mock"
	}
	if opts.SkyPayTimeoutSeconds <= 0 {
		opts.SkyPayTimeoutSeconds = 10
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
	storageSvc := opts.Storage
	if storageSvc == nil {
		var storageErr error
		storageSvc, storageErr = storage.NewManagedStorage(context.Background(), storage.ProviderConfig{
			Provider: opts.StorageProvider,
			LocalDir: opts.UploadDir,
			R2: storage.R2Config{
				AccountID:         opts.R2AccountID,
				AccessKeyID:       opts.R2AccessKeyID,
				SecretAccessKey:   opts.R2SecretAccessKey,
				BucketName:        opts.R2BucketName,
				Endpoint:          opts.R2Endpoint,
				PublicBaseURL:     opts.R2PublicBaseURL,
				AllowInsecureHTTP: !strings.EqualFold(strings.TrimSpace(opts.AppEnv), "production"),
			},
		})
		if storageErr != nil {
			return nil, fmt.Errorf("initialize storage service: %w", storageErr)
		}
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

	eventRepo := repositories.NewEventRepository(opts.DB)
	eventDocRepo := repositories.NewEventDocumentRepository(opts.DB)
	eventImgRepo := repositories.NewEventImageRepository(opts.DB)
	ticketCatRepo := repositories.NewTicketCategoryRepository(opts.DB)

	eventService, err := services.NewEventService(
		txManager,
		userRepo,
		organizerRepo,
		eventRepo,
		eventDocRepo,
		eventImgRepo,
		ticketCatRepo,
		notificationRepo,
		auditRepo,
		storageSvc,
		opts.DefaultCurrency,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize event service: %w", err)
	}
	eventService.SetLogger(opts.Logger)

	userHandler := handlers.NewUserHandler(userService)
	organizerHandler := handlers.NewOrganizerHandler(organizerService, storageSvc)
	notificationHandler := handlers.NewNotificationHandler(notificationService)
	reservationRepo := repositories.NewReservationRepository(opts.DB)
	reservationService, err := services.NewReservationService(
		txManager,
		userRepo,
		eventRepo,
		reservationRepo,
		auditRepo,
		time.Duration(opts.ReservationTTLMinutes)*time.Minute,
		opts.DefaultCurrency,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize reservation service: %w", err)
	}
	reservationService.SetLogger(opts.Logger)

	eventHandler := handlers.NewEventHandler(eventService, storageSvc)
	reservationHandler := handlers.NewReservationHandler(reservationService)

	qrSigner, err := utils.NewQRSigner(opts.QRHMACSecrets)
	if err != nil {
		return nil, fmt.Errorf("initialize QR signer: %w", err)
	}

	orderRepo := repositories.NewOrderRepository(opts.DB)
	paymentRepo := repositories.NewPaymentRepository(opts.DB)
	ticketRepo := repositories.NewTicketRepository(opts.DB)
	commissionRepo := repositories.NewCommissionRepository(opts.DB)
	analyticsRepo := repositories.NewAnalyticsRepository(opts.DB)

	dashboardService, err := services.NewDashboardService(organizerRepo, analyticsRepo, paymentRepo, opts.DefaultCurrency)
	if err != nil {
		return nil, fmt.Errorf("initialize dashboard service: %w", err)
	}
	dashboardHandler := handlers.NewDashboardHandler(dashboardService)

	reportRepo := repositories.NewReportRepository(opts.DB)
	reportService, err := services.NewReportService(reportRepo, organizerRepo, eventRepo, opts.DefaultCurrency)
	if err != nil {
		return nil, fmt.Errorf("initialize report service: %w", err)
	}
	reportHandler := handlers.NewReportHandler(reportService)

	auditQueryRepo := repositories.NewAuditLogQueryRepository(opts.DB)
	auditLogService, err := services.NewAuditLogService(auditQueryRepo)
	if err != nil {
		return nil, fmt.Errorf("initialize audit log service: %w", err)
	}
	auditLogHandler := handlers.NewAuditLogHandler(auditLogService)

	commissionAdminService, err := services.NewCommissionAdminService(txManager, commissionRepo, organizerRepo, eventRepo, auditRepo)
	if err != nil {
		return nil, fmt.Errorf("initialize commission admin service: %w", err)
	}
	commissionHandler := handlers.NewCommissionHandler(commissionAdminService)

	if opts.DB != nil {
		seedCtx, cancelSeed := context.WithTimeout(context.Background(), 5*time.Second)
		_, seedErr := commissionRepo.EnsureDefaultGlobalRule(seedCtx, opts.DefaultGlobalCommissionRate)
		cancelSeed()
		if seedErr != nil {
			return nil, fmt.Errorf("seed default global commission rule: %w", seedErr)
		}
	}

	var gateway skypay.PaymentGateway
	var mockGateway *skypay.MockSkyPayGateway
	if opts.SkyPayGateway != nil {
		gateway = opts.SkyPayGateway
		if mg, ok := opts.SkyPayGateway.(*skypay.MockSkyPayGateway); ok {
			mockGateway = mg
		}
	} else if strings.EqualFold(opts.SkyPayMode, "live") {
		httpGW, gwErr := skypay.NewHTTPSkyPayGateway(skypay.HTTPConfig{
			BaseURL:        opts.SkyPayBaseURL,
			MerchantID:     opts.SkyPayMerchantID,
			APIKey:         opts.SkyPayAPIKey,
			CallbackSecret: opts.SkyPayCallbackSecret,
			Timeout:        time.Duration(opts.SkyPayTimeoutSeconds) * time.Second,
		})
		if gwErr != nil {
			return nil, fmt.Errorf("initialize live SkyPay gateway: %w", gwErr)
		}
		gateway = httpGW
	} else {
		cbSecret := strings.TrimSpace(opts.SkyPayCallbackSecret)
		if cbSecret == "" {
			cbSecret = "dev-skypay-callback-secret"
		}
		checkoutBase := "http://localhost:4200/customer/checkout"
		if len(opts.CORSAllowedOrigins) > 0 {
			checkoutBase = strings.TrimRight(opts.CORSAllowedOrigins[0], "/") + "/customer/checkout"
		}
		mg, gwErr := skypay.NewMockSkyPayGateway(cbSecret, checkoutBase)
		if gwErr != nil {
			return nil, fmt.Errorf("initialize mock SkyPay gateway: %w", gwErr)
		}
		mockGateway = mg
		gateway = mg
	}

	orderService, err := services.NewOrderService(
		txManager,
		userRepo,
		eventRepo,
		reservationRepo,
		orderRepo,
		ticketRepo,
		notificationRepo,
		auditRepo,
		opts.DefaultCurrency,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize order service: %w", err)
	}
	orderService.SetLogger(opts.Logger)

	returnBase := "http://localhost:4200/customer/checkout"
	if len(opts.CORSAllowedOrigins) > 0 {
		returnBase = strings.TrimRight(opts.CORSAllowedOrigins[0], "/") + "/customer/checkout"
	}
	paymentService, err := services.NewPaymentService(
		txManager,
		userRepo,
		organizerRepo,
		eventRepo,
		reservationRepo,
		orderRepo,
		paymentRepo,
		ticketRepo,
		commissionRepo,
		notificationRepo,
		auditRepo,
		gateway,
		qrSigner,
		services.PaymentServiceConfig{
			DefaultCommissionRate: opts.DefaultGlobalCommissionRate,
			DefaultCurrency:       opts.DefaultCurrency,
			ReturnBaseURL:         returnBase,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("initialize payment service: %w", err)
	}
	paymentService.SetLogger(opts.Logger)

	ticketService, err := services.NewTicketService(
		txManager,
		userRepo,
		eventRepo,
		organizerRepo,
		ticketRepo,
		auditRepo,
		qrSigner,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize ticket service: %w", err)
	}
	ticketService.SetLogger(opts.Logger)

	orderHandler := handlers.NewOrderHandler(orderService)
	paymentHandler := handlers.NewPaymentHandler(paymentService, mockGateway).WithAdminPaymentService(dashboardService)
	ticketHandler := handlers.NewTicketHandler(ticketService)

	authRateLimiter := middleware.NewRateLimiter(opts.AuthRateLimitPerMin, time.Minute)
	reservationRateLimiter := middleware.NewRateLimiter(opts.ReservationRateLimitPerMin, time.Minute)
	paymentRateLimiter := middleware.NewRateLimiter(opts.PaymentRateLimitPerMin, time.Minute)
	webhookRateLimiter := middleware.NewRateLimiter(opts.WebhookRateLimitPerMin, time.Minute)
	jwtAuth := middleware.JWTAuth(jwtManager, userRepo)
	optionalJWTAuth := middleware.OptionalJWTAuth(jwtManager, userRepo)
	requireApprovedOrg := middleware.RequireApprovedOrganizer(organizerRepo)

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
		routeAwareMaxBodySizeMiddleware(
			middleware.DefaultMaxRequestBodyBytes,
			storage.MaxMultipartRequestBytes,
			storage.MaxImageMultipartRequestBytes,
		),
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

		// Public event discovery & image streaming (FR-07, BR-02)
		publicEventsGroup := v1.Group("/events")
		{
			publicEventsGroup.GET("", eventHandler.ListPublicEvents)
			publicEventsGroup.GET("/:id", eventHandler.GetPublicEvent)
			publicEventsGroup.GET("/:id/images/:imgId", optionalJWTAuth, eventHandler.GetEventImage)
			publicEventsGroup.GET("/:id/ticket-categories", eventHandler.ListPublicEventTicketCategories)
		}

		// Authenticated owning-organizer or admin binary download of private event legal permits
		v1.GET(
			"/events/:id/documents/:docId",
			jwtAuth,
			middleware.RequireRole(models.RoleOrganizer, models.RoleAdmin),
			eventHandler.DownloadEventDocument,
		)

		// Organizer dashboard (FR-14, BR-10; unapproved gate context exposed cleanly via response approval_status)
		v1.GET(
			"/organizer/dashboard",
			jwtAuth,
			middleware.RequireRole(models.RoleOrganizer),
			dashboardHandler.GetOrganizerDashboard,
		)

		// Approved organizer reports (FR-17, BR-01)
		v1.GET(
			"/organizer/reports/:reportType",
			jwtAuth,
			middleware.RequireRole(models.RoleOrganizer),
			requireApprovedOrg,
			reportHandler.GetOrganizerReport,
		)

		// Approved organizer event management (FR-05, FR-08, BR-01)
		organizerEventsReadGroup := v1.Group("/organizer/events")
		organizerEventsReadGroup.Use(jwtAuth, middleware.RequireRole(models.RoleOrganizer), requireApprovedOrg)
		{
			organizerEventsReadGroup.GET("", eventHandler.ListOrganizerEvents)
			organizerEventsReadGroup.GET("/:id", eventHandler.GetOrganizerEvent)
		}

		organizerEventsWriteGroup := v1.Group("/events")
		organizerEventsWriteGroup.Use(jwtAuth, middleware.RequireRole(models.RoleOrganizer), requireApprovedOrg)
		{
			organizerEventsWriteGroup.POST("", eventHandler.CreateEvent)
			organizerEventsWriteGroup.PATCH("/:id", eventHandler.UpdateEvent)
			organizerEventsWriteGroup.POST("/:id/submit", eventHandler.SubmitEvent)
			organizerEventsWriteGroup.POST("/:id/documents", eventHandler.UploadEventDocument)
			organizerEventsWriteGroup.DELETE("/:id/documents/:docId", eventHandler.DeleteEventDocument)
			organizerEventsWriteGroup.POST("/:id/images", eventHandler.UploadEventImage)
			organizerEventsWriteGroup.PATCH("/:id/images/:imgId/primary", eventHandler.SetPrimaryEventImage)
			organizerEventsWriteGroup.DELETE("/:id/images/:imgId", eventHandler.DeleteEventImage)
			organizerEventsWriteGroup.POST("/:id/ticket-categories", eventHandler.CreateTicketCategory)
			organizerEventsWriteGroup.PATCH("/:id/ticket-categories/:catId", eventHandler.UpdateTicketCategory)
			organizerEventsWriteGroup.DELETE("/:id/ticket-categories/:catId", eventHandler.DeleteTicketCategory)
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

			adminGroup.GET("/events", eventHandler.AdminListEvents)
			adminGroup.GET("/events/:id", eventHandler.AdminGetEvent)
			adminGroup.PATCH("/events/:id/approve", eventHandler.AdminApproveEvent)
			adminGroup.PATCH("/events/:id/request-changes", eventHandler.AdminRequestEventChanges)
			adminGroup.PATCH("/events/:id/reject", eventHandler.AdminRejectEvent)
			adminGroup.PATCH("/events/:id/suspend", eventHandler.AdminSuspendEvent)
			adminGroup.PATCH("/events/:id/unsuspend", eventHandler.AdminUnsuspendEvent)

			adminGroup.GET("/orders", orderHandler.AdminListOrders)
			adminGroup.GET("/orders/:id", orderHandler.GetOrder)
			adminGroup.POST("/orders/:id/resolve-refund", orderHandler.AdminResolveRefund)
			adminGroup.GET("/payments", paymentHandler.AdminListPayments)
			adminGroup.GET("/dashboard", dashboardHandler.GetAdminDashboard)

			adminGroup.GET("/commission-rules", commissionHandler.ListRules)
			adminGroup.POST("/commission-rules", commissionHandler.CreateRule)
			adminGroup.PATCH("/commission-rules/:id", commissionHandler.UpdateRule)

			adminGroup.GET("/reports/:reportType", reportHandler.GetAdminReport)
			adminGroup.GET("/audit-logs", auditLogHandler.ListAuditLogs)
		}

		// Customer ticket reservations & checkout (FR-08, FR-09, FR-10, BR-02, BR-08)
		reservationsGroup := v1.Group("/reservations")
		reservationsGroup.Use(jwtAuth, middleware.RequireRole(models.RoleCustomer))
		{
			reservationsGroup.POST("", reservationRateLimiter.Middleware(), reservationHandler.CreateReservation)
			reservationsGroup.GET("/:id", reservationHandler.GetReservation)
			reservationsGroup.DELETE("/:id", reservationHandler.CancelReservation)
			reservationsGroup.POST("/:id/checkout", orderHandler.CheckoutReservation)
		}

		// Customer orders (FR-10)
		ordersGroup := v1.Group("/orders")
		ordersGroup.Use(jwtAuth, middleware.RequireRole(models.RoleCustomer))
		{
			ordersGroup.GET("", orderHandler.ListMyOrders)
			ordersGroup.GET("/:id", orderHandler.GetOrder)
		}

		// SkyPay payments & webhook callback (FR-11, DEC-12, DEC-30)
		paymentsGroup := v1.Group("/payments")
		{
			paymentsGroup.POST("/skypay/callback", webhookRateLimiter.Middleware(), paymentHandler.SkyPayCallback)
			paymentsGroup.POST("", jwtAuth, middleware.RequireRole(models.RoleCustomer), paymentRateLimiter.Middleware(), paymentHandler.InitiatePayment)
			paymentsGroup.GET("/:id", jwtAuth, middleware.RequireRole(models.RoleCustomer, models.RoleAdmin), paymentHandler.GetPayment)
			paymentsGroup.POST("/:id/verify", jwtAuth, middleware.RequireRole(models.RoleCustomer, models.RoleAdmin), paymentRateLimiter.Middleware(), paymentHandler.VerifyPayment)
			if !strings.EqualFold(opts.AppEnv, "production") && mockGateway != nil {
				paymentsGroup.POST("/:id/mock-complete", jwtAuth, middleware.RequireRole(models.RoleCustomer), paymentRateLimiter.Middleware(), paymentHandler.MockCompletePayment)
			}
		}

		// Customer electronic tickets & PDF download (FR-12, DEC-07)
		myTicketsGroup := v1.Group("/my-tickets")
		myTicketsGroup.Use(jwtAuth, middleware.RequireRole(models.RoleCustomer))
		{
			myTicketsGroup.GET("", ticketHandler.ListMyTickets)
			myTicketsGroup.GET("/:id", ticketHandler.GetMyTicket)
			myTicketsGroup.GET("/:id/download", ticketHandler.DownloadTicketPDF)
		}

		// Organizer / Admin entrance QR verification (FR-12, DEC-15)
		v1.POST(
			"/organizer/events/:id/tickets/verify",
			jwtAuth,
			middleware.RequireRole(models.RoleOrganizer, models.RoleAdmin),
			ticketHandler.VerifyAndCheckInTicket,
		)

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

func routeAwareMaxBodySizeMiddleware(defaultLimit, documentUploadLimit, imageUploadLimit int64) gin.HandlerFunc {
	defaultLimiter := middleware.MaxBodySize(defaultLimit)
	docUploadLimiter := middleware.MaxBodySize(documentUploadLimit)
	imgUploadLimiter := middleware.MaxBodySize(imageUploadLimit)

	return func(c *gin.Context) {
		if c.Request.Method == http.MethodPost {
			path := c.Request.URL.Path
			if path == "/api/v1/organizers/me/documents" {
				docUploadLimiter(c)
				return
			}
			if strings.HasPrefix(path, "/api/v1/events/") {
				rest := strings.TrimPrefix(path, "/api/v1/events/")
				parts := strings.Split(rest, "/")
				if len(parts) == 2 && parts[0] != "" {
					if parts[1] == "documents" {
						docUploadLimiter(c)
						return
					}
					if parts[1] == "images" {
						imgUploadLimiter(c)
						return
					}
				}
			}
		}
		defaultLimiter(c)
	}
}
