package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"crowdline/backend/internal/dto"
	"github.com/caarlos0/env/v11"
)

type Config struct {
	AppEnv  string `env:"APP_ENV" envDefault:"development"`
	AppPort string `env:"APP_PORT" envDefault:"8080"`

	DatabaseURL string `env:"DATABASE_URL,required"`

	JWTSecret     string `env:"JWT_SECRET,required"`
	QRHMACSecrets string `env:"QR_HMAC_SECRETS,required"`

	AccessTokenTTLMinutes int      `env:"ACCESS_TOKEN_TTL_MINUTES" envDefault:"15"`
	RefreshTokenTTLDays   int      `env:"REFRESH_TOKEN_TTL_DAYS" envDefault:"7"`
	CORSAllowedOrigins    []string `env:"CORS_ALLOWED_ORIGINS" envDefault:"http://localhost:4200"`

	ReservationTTLMinutes             int    `env:"RESERVATION_TTL_MINUTES" envDefault:"10"`
	ReservationSweeperIntervalSeconds int    `env:"RESERVATION_SWEEPER_INTERVAL_SECONDS" envDefault:"30"`
	ReservationRateLimitPerMin        int    `env:"RESERVATION_RATE_LIMIT_PER_MIN" envDefault:"30"`
	PaymentRateLimitPerMin            int    `env:"PAYMENT_RATE_LIMIT_PER_MIN" envDefault:"20"`
	WebhookRateLimitPerMin            int    `env:"WEBHOOK_RATE_LIMIT_PER_MIN" envDefault:"120"`
	DefaultGlobalCommissionRate       string `env:"DEFAULT_GLOBAL_COMMISSION_RATE" envDefault:"0.00"`
	DefaultCurrency                   string `env:"DEFAULT_CURRENCY" envDefault:"ETB"`

	CookieSecure  bool `env:"COOKIE_SECURE" envDefault:"false"`
	EnableSwagger bool `env:"ENABLE_SWAGGER" envDefault:"true"`

	StorageProvider string `env:"STORAGE_PROVIDER" envDefault:"local"`
	UploadDir       string `env:"UPLOAD_DIR" envDefault:"./uploads"`

	R2AccountID       string `env:"R2_ACCOUNT_ID"`
	R2AccessKeyID     string `env:"R2_ACCESS_KEY_ID"`
	R2SecretAccessKey string `env:"R2_SECRET_ACCESS_KEY"`
	R2BucketName      string `env:"R2_BUCKET_NAME"`
	R2Endpoint        string `env:"R2_ENDPOINT"`
	R2PublicBaseURL   string `env:"R2_PUBLIC_BASE_URL"`

	StorageOrphanSweeperIntervalMinutes int `env:"STORAGE_ORPHAN_SWEEPER_INTERVAL_MINUTES" envDefault:"60"`
	StorageOrphanMinAgeHours            int `env:"STORAGE_ORPHAN_MIN_AGE_HOURS" envDefault:"24"`

	SkyPayMode           string `env:"SKYPAY_MODE" envDefault:"mock"`
	SkyPayTimeoutSeconds int    `env:"SKYPAY_TIMEOUT_SECONDS" envDefault:"10"`
	SkyPayBaseURL        string `env:"SKYPAY_BASE_URL"`
	SkyPayMerchantID     string `env:"SKYPAY_MERCHANT_ID"`
	SkyPayAPIKey         string `env:"SKYPAY_API_KEY"`
	SkyPayCallbackSecret string `env:"SKYPAY_CALLBACK_SECRET"`

	DBMaxOpenConns           int `env:"DB_MAX_OPEN_CONNS" envDefault:"20"`
	DBMaxIdleConns           int `env:"DB_MAX_IDLE_CONNS" envDefault:"10"`
	DBConnMaxLifetimeMinutes int `env:"DB_CONN_MAX_LIFETIME_MINUTES" envDefault:"30"`
	DBConnMaxIdleTimeMinutes int `env:"DB_CONN_MAX_IDLE_TIME_MINUTES" envDefault:"5"`
}

func Load() (*Config, error) {
	cfg := &Config{}

	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("parse environment configuration: %w", err)
	}

	if _, hasAppPort := os.LookupEnv("APP_PORT"); !hasAppPort {
		if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
			cfg.AppPort = port
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate environment configuration: %w", err)
	}

	return cfg, nil
}

func (c *Config) Validate() error {
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}

	dbURL, err := url.Parse(c.DatabaseURL)
	if err != nil {
		return fmt.Errorf("DATABASE_URL is invalid: %w", err)
	}

	if dbURL.Scheme != "postgres" && dbURL.Scheme != "postgresql" {
		return fmt.Errorf("DATABASE_URL must use postgres or postgresql")
	}

	if dbURL.Host == "" {
		return fmt.Errorf("DATABASE_URL must include a database host")
	}

	if strings.TrimSpace(c.JWTSecret) == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}

	if c.JWTSecret != strings.TrimSpace(c.JWTSecret) {
		return fmt.Errorf("JWT_SECRET must not have leading or trailing whitespace")
	}

	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must contain at least 32 characters")
	}

	if strings.TrimSpace(c.QRHMACSecrets) == "" {
		return fmt.Errorf("QR_HMAC_SECRETS is required")
	}

	if c.AccessTokenTTLMinutes <= 0 {
		return fmt.Errorf("ACCESS_TOKEN_TTL_MINUTES must be greater than zero")
	}

	if c.RefreshTokenTTLDays <= 0 {
		return fmt.Errorf("REFRESH_TOKEN_TTL_DAYS must be greater than zero")
	}

	if len(c.CORSAllowedOrigins) == 0 {
		return fmt.Errorf("CORS_ALLOWED_ORIGINS must contain at least one origin")
	}

	for i, rawOrigin := range c.CORSAllowedOrigins {
		origin := strings.TrimSpace(rawOrigin)
		if origin == "" {
			return fmt.Errorf("CORS_ALLOWED_ORIGINS cannot contain empty values")
		}
		if origin == "*" {
			return fmt.Errorf("CORS_ALLOWED_ORIGINS cannot contain wildcard '*'")
		}
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("CORS_ALLOWED_ORIGINS contains invalid origin %q", origin)
		}
		if (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("CORS_ALLOWED_ORIGINS origin %q must not include path, query, or fragment", origin)
		}
		c.CORSAllowedOrigins[i] = strings.TrimRight(origin, "/")
	}

	if c.ReservationTTLMinutes <= 0 {
		return fmt.Errorf("RESERVATION_TTL_MINUTES must be greater than zero")
	}

	if c.ReservationSweeperIntervalSeconds <= 0 {
		return fmt.Errorf("RESERVATION_SWEEPER_INTERVAL_SECONDS must be greater than zero")
	}

	if c.ReservationRateLimitPerMin <= 0 {
		return fmt.Errorf("RESERVATION_RATE_LIMIT_PER_MIN must be greater than zero")
	}

	if c.PaymentRateLimitPerMin == 0 {
		c.PaymentRateLimitPerMin = 20
	}
	if c.PaymentRateLimitPerMin < 0 {
		return fmt.Errorf("PAYMENT_RATE_LIMIT_PER_MIN must be greater than zero")
	}

	if c.WebhookRateLimitPerMin == 0 {
		c.WebhookRateLimitPerMin = 120
	}
	if c.WebhookRateLimitPerMin < 0 {
		return fmt.Errorf("WEBHOOK_RATE_LIMIT_PER_MIN must be greater than zero")
	}

	if strings.TrimSpace(c.DefaultGlobalCommissionRate) == "" {
		c.DefaultGlobalCommissionRate = "0.00"
	}
	if _, err := dto.ParseRateBasisPoints(c.DefaultGlobalCommissionRate); err != nil {
		return fmt.Errorf("DEFAULT_GLOBAL_COMMISSION_RATE is invalid: %w", err)
	}

	if strings.TrimSpace(c.SkyPayMode) == "" {
		c.SkyPayMode = "mock"
	}
	mode := strings.ToLower(strings.TrimSpace(c.SkyPayMode))
	if mode != "mock" && mode != "live" {
		return fmt.Errorf("SKYPAY_MODE must be 'mock' or 'live'")
	}
	c.SkyPayMode = mode

	if c.SkyPayTimeoutSeconds == 0 {
		c.SkyPayTimeoutSeconds = 10
	}
	if c.SkyPayTimeoutSeconds < 0 {
		return fmt.Errorf("SKYPAY_TIMEOUT_SECONDS must be greater than zero")
	}

	if strings.EqualFold(strings.TrimSpace(c.AppEnv), "production") {
		if !c.CookieSecure {
			return fmt.Errorf("COOKIE_SECURE must be true when APP_ENV=production")
		}
		if c.EnableSwagger {
			return fmt.Errorf("ENABLE_SWAGGER must be false when APP_ENV=production")
		}
	}

	if strings.EqualFold(strings.TrimSpace(c.AppEnv), "production") || c.SkyPayMode == "live" {
		if strings.TrimSpace(c.SkyPayBaseURL) == "" {
			return fmt.Errorf("SKYPAY_BASE_URL is required when APP_ENV=production or SKYPAY_MODE=live")
		}
		parsedSkyPayURL, err := url.Parse(strings.TrimSpace(c.SkyPayBaseURL))
		if err != nil || parsedSkyPayURL.Scheme != "https" || parsedSkyPayURL.Host == "" ||
			parsedSkyPayURL.RawQuery != "" || parsedSkyPayURL.Fragment != "" {
			return fmt.Errorf("SKYPAY_BASE_URL must be a valid https URL without query or fragment")
		}
		c.SkyPayBaseURL = strings.TrimRight(strings.TrimSpace(c.SkyPayBaseURL), "/")
		if strings.TrimSpace(c.SkyPayMerchantID) == "" {
			return fmt.Errorf("SKYPAY_MERCHANT_ID is required when APP_ENV=production or SKYPAY_MODE=live")
		}
		if strings.TrimSpace(c.SkyPayAPIKey) == "" {
			return fmt.Errorf("SKYPAY_API_KEY is required when APP_ENV=production or SKYPAY_MODE=live")
		}
		if strings.TrimSpace(c.SkyPayCallbackSecret) == "" {
			return fmt.Errorf("SKYPAY_CALLBACK_SECRET is required when APP_ENV=production or SKYPAY_MODE=live")
		}
	}

	if len(c.DefaultCurrency) != 3 ||
		c.DefaultCurrency != strings.ToUpper(c.DefaultCurrency) {
		return fmt.Errorf("DEFAULT_CURRENCY must be a three-letter uppercase currency code")
	}

	port, err := strconv.Atoi(c.AppPort)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("APP_PORT must be between 1 and 65535")
	}

	if err := c.validateStorageConfig(); err != nil {
		return err
	}

	if c.StorageOrphanSweeperIntervalMinutes == 0 {
		c.StorageOrphanSweeperIntervalMinutes = 60
	}
	if c.StorageOrphanSweeperIntervalMinutes < 0 {
		return fmt.Errorf("STORAGE_ORPHAN_SWEEPER_INTERVAL_MINUTES must be greater than zero")
	}
	if c.StorageOrphanMinAgeHours == 0 {
		c.StorageOrphanMinAgeHours = 24
	}
	if c.StorageOrphanMinAgeHours < 0 {
		return fmt.Errorf("STORAGE_ORPHAN_MIN_AGE_HOURS must be greater than zero")
	}

	if c.DBMaxOpenConns <= 0 {
		return fmt.Errorf("DB_MAX_OPEN_CONNS must be greater than zero")
	}

	if c.DBMaxIdleConns < 0 || c.DBMaxIdleConns > c.DBMaxOpenConns {
		return fmt.Errorf("DB_MAX_IDLE_CONNS must be between zero and DB_MAX_OPEN_CONNS")
	}

	if c.DBConnMaxLifetimeMinutes <= 0 {
		return fmt.Errorf("DB_CONN_MAX_LIFETIME_MINUTES must be greater than zero")
	}

	if c.DBConnMaxIdleTimeMinutes <= 0 {
		return fmt.Errorf("DB_CONN_MAX_IDLE_TIME_MINUTES must be greater than zero")
	}

	return nil
}

func (c *Config) validateStorageConfig() error {
	provider := strings.ToLower(strings.TrimSpace(c.StorageProvider))
	if provider == "" {
		provider = "local"
	}
	c.StorageProvider = provider

	switch provider {
	case "local":
		if strings.TrimSpace(c.UploadDir) == "" {
			return fmt.Errorf("UPLOAD_DIR cannot be empty when STORAGE_PROVIDER=local")
		}
		return nil

	case "r2":
		isProd := strings.EqualFold(strings.TrimSpace(c.AppEnv), "production")

		c.R2AccountID = strings.TrimSpace(c.R2AccountID)
		c.R2AccessKeyID = strings.TrimSpace(c.R2AccessKeyID)
		c.R2SecretAccessKey = strings.TrimSpace(c.R2SecretAccessKey)
		c.R2BucketName = strings.TrimSpace(c.R2BucketName)
		c.R2Endpoint = strings.TrimSpace(c.R2Endpoint)
		c.R2PublicBaseURL = strings.TrimSpace(c.R2PublicBaseURL)

		if c.R2AccessKeyID == "" {
			return fmt.Errorf("R2_ACCESS_KEY_ID is required when STORAGE_PROVIDER=r2")
		}
		if c.R2SecretAccessKey == "" {
			return fmt.Errorf("R2_SECRET_ACCESS_KEY is required when STORAGE_PROVIDER=r2")
		}
		if c.R2BucketName == "" {
			return fmt.Errorf("R2_BUCKET_NAME is required when STORAGE_PROVIDER=r2")
		}
		if strings.ContainsAny(c.R2BucketName, "/\\ \t\r\n") {
			return fmt.Errorf("R2_BUCKET_NAME must be a valid bucket name without slashes or whitespace")
		}

		if c.R2Endpoint != "" {
			normalized, err := validateBaseURL("R2_ENDPOINT", c.R2Endpoint, isProd)
			if err != nil {
				return err
			}
			c.R2Endpoint = normalized
		} else {
			if c.R2AccountID == "" {
				return fmt.Errorf("R2_ACCOUNT_ID or R2_ENDPOINT is required when STORAGE_PROVIDER=r2")
			}
			if strings.ContainsAny(c.R2AccountID, "/\\ \t\r\n") {
				return fmt.Errorf("R2_ACCOUNT_ID must not contain slashes or whitespace")
			}
			c.R2Endpoint = "https://" + c.R2AccountID + ".r2.cloudflarestorage.com"
		}

		if c.R2PublicBaseURL != "" {
			normalized, err := validateBaseURL("R2_PUBLIC_BASE_URL", c.R2PublicBaseURL, isProd)
			if err != nil {
				return err
			}
			c.R2PublicBaseURL = normalized
		}

		return nil

	default:
		return fmt.Errorf("STORAGE_PROVIDER must be 'local' or 'r2'")
	}
}

func validateBaseURL(envName, raw string, requireHTTPS bool) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("%s must be a valid URL without query or fragment", envName)
	}
	if requireHTTPS {
		if parsed.Scheme != "https" {
			return "", fmt.Errorf("%s must use https when APP_ENV=production", envName)
		}
	} else if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("%s must use http or https", envName)
	}
	return strings.TrimRight(strings.TrimSpace(raw), "/"), nil
}
