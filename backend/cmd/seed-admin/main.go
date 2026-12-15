package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

type seedConfig struct {
	DatabaseURL string
	FullName    string
	Email       string
	Password    string
}

func main() {
	logger := utils.NewLogger()
	_ = godotenv.Load()

	cfg, err := loadSeedConfig()
	if err != nil {
		logger.Error("seed-admin configuration error", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := database.Connect(ctx, cfg.DatabaseURL, database.PoolConfig{
		MaxOpenConns:           5,
		MaxIdleConns:           2,
		ConnMaxLifetimeMinutes: 5,
		ConnMaxIdleTimeMinutes: 2,
	})
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	sqlDB, err := db.DB()
	if err != nil {
		logger.Error("failed to acquire SQL handle", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	txManager := database.NewTransactionManager(db)
	userRepo := repositories.NewUserRepository(db)
	auditRepo := repositories.NewAuditLogRepository(db)

	admin, created, err := seedAdmin(ctx, txManager, userRepo, auditRepo, cfg)
	if err != nil {
		logger.Error("admin seed failed", "error", err)
		os.Exit(1)
	}

	if created {
		logger.Info("seeded initial admin account", "user_id", admin.ID.String(), "email", admin.Email)
	} else {
		logger.Info("admin account already exists; skipping", "user_id", admin.ID.String(), "email", admin.Email)
	}
}

func loadSeedConfig() (seedConfig, error) {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return seedConfig{}, fmt.Errorf("DATABASE_URL is required")
	}

	fullName := strings.TrimSpace(os.Getenv("SEED_ADMIN_FULL_NAME"))
	if fullName == "" {
		fullName = "Crowdline System Admin"
	}
	if len(fullName) < 2 || len(fullName) > 150 {
		return seedConfig{}, fmt.Errorf("SEED_ADMIN_FULL_NAME must be between 2 and 150 characters")
	}

	email := strings.ToLower(strings.TrimSpace(os.Getenv("SEED_ADMIN_EMAIL")))
	if !isValidSeedEmail(email) {
		return seedConfig{}, fmt.Errorf("SEED_ADMIN_EMAIL is required and must be a valid email address")
	}

	password := os.Getenv("SEED_ADMIN_PASSWORD")
	if err := utils.ValidatePasswordLength(password); err != nil {
		return seedConfig{}, fmt.Errorf("SEED_ADMIN_PASSWORD invalid: %w", err)
	}

	return seedConfig{
		DatabaseURL: dbURL,
		FullName:    fullName,
		Email:       email,
		Password:    password,
	}, nil
}

func isValidSeedEmail(email string) bool {
	if email == "" || len(email) > 255 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return false
	}
	at := strings.LastIndex(email, "@")
	if at <= 0 || at >= len(email)-1 {
		return false
	}
	domainPart := email[at+1:]
	return strings.Contains(domainPart, ".") &&
		!strings.HasPrefix(domainPart, ".") &&
		!strings.HasSuffix(domainPart, ".") &&
		!strings.Contains(domainPart, "..")
}

func validateExistingAdmin(existing *models.User) (*models.User, error) {
	if existing == nil {
		return nil, fmt.Errorf("existing user record is nil")
	}
	if existing.Role != models.RoleAdmin {
		return nil, fmt.Errorf("user %s already exists with role %s; refusing to escalate role", existing.Email, existing.Role)
	}
	if !existing.IsActive {
		return nil, fmt.Errorf("admin user %s exists but is deactivated", existing.Email)
	}
	return existing, nil
}

func seedAdmin(
	ctx context.Context,
	txManager repositories.TransactionManager,
	userRepo repositories.UserRepository,
	auditRepo repositories.AuditLogRepository,
	cfg seedConfig,
) (*models.User, bool, error) {
	if txManager == nil {
		return nil, false, fmt.Errorf("txManager cannot be nil")
	}
	if userRepo == nil {
		return nil, false, fmt.Errorf("userRepo cannot be nil")
	}
	if auditRepo == nil {
		return nil, false, fmt.Errorf("auditRepo cannot be nil")
	}

	existing, err := userRepo.GetByEmail(ctx, cfg.Email)
	if err == nil {
		validated, valErr := validateExistingAdmin(existing)
		return validated, false, valErr
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return nil, false, err
	}

	passwordHash, err := utils.HashPassword(cfg.Password)
	if err != nil {
		return nil, false, err
	}

	admin := &models.User{
		FullName:     cfg.FullName,
		Email:        cfg.Email,
		PasswordHash: passwordHash,
		Role:         models.RoleAdmin,
		IsActive:     true,
		TokenVersion: 1,
	}

	err = txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		if err := userRepo.Create(txCtx, admin); err != nil {
			return err
		}

		details, err := json.Marshal(map[string]string{
			"email": admin.Email,
			"role":  string(admin.Role),
		})
		if err != nil {
			return err
		}

		return auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &admin.ID,
			Action:     "ADMIN_SEEDED",
			EntityType: "user",
			EntityID:   &admin.ID,
			Details:    details,
		})
	})
	if err != nil {
		// Database unique constraint (uq_users_email_lower) is the final authority on
		// concurrent seed-admin invocations: once the conflicting transaction rolls back,
		// re-read the committed row and accept it only if it is an active ADMIN.
		if errors.Is(err, domain.ErrConflict) {
			concurrentExisting, lookupErr := userRepo.GetByEmail(ctx, cfg.Email)
			if lookupErr != nil {
				return nil, false, lookupErr
			}
			validated, valErr := validateExistingAdmin(concurrentExisting)
			return validated, false, valErr
		}
		return nil, false, err
	}

	return admin, true, nil
}
