package config

import (
	"os"
	"strings"
	"testing"
)

var managedEnvKeys = []string{
	"APP_ENV",
	"APP_PORT",
	"PORT",
	"DATABASE_URL",
	"JWT_SECRET",
	"QR_HMAC_SECRETS",
	"ACCESS_TOKEN_TTL_MINUTES",
	"REFRESH_TOKEN_TTL_DAYS",
	"CORS_ALLOWED_ORIGINS",
	"RESERVATION_TTL_MINUTES",
	"DEFAULT_CURRENCY",
	"COOKIE_SECURE",
	"ENABLE_SWAGGER",
	"STORAGE_PROVIDER",
	"UPLOAD_DIR",
	"R2_ACCOUNT_ID",
	"R2_ACCESS_KEY_ID",
	"R2_SECRET_ACCESS_KEY",
	"R2_BUCKET_NAME",
	"R2_ENDPOINT",
	"R2_PUBLIC_BASE_URL",
	"STORAGE_ORPHAN_SWEEPER_INTERVAL_MINUTES",
	"STORAGE_ORPHAN_MIN_AGE_HOURS",
	"SKYPAY_MODE",
	"SKYPAY_TIMEOUT_SECONDS",
	"SKYPAY_BASE_URL",
	"SKYPAY_MERCHANT_ID",
	"SKYPAY_API_KEY",
	"SKYPAY_CALLBACK_SECRET",
	"DB_MAX_OPEN_CONNS",
	"DB_MAX_IDLE_CONNS",
	"DB_CONN_MAX_LIFETIME_MINUTES",
	"DB_CONN_MAX_IDLE_TIME_MINUTES",
}

func isolateConfigEnv(t *testing.T, overrides map[string]string) {
	t.Helper()

	for _, key := range managedEnvKeys {
		prev, existed := os.LookupEnv(key)
		_ = os.Unsetenv(key)
		t.Cleanup(func() {
			if existed {
				_ = os.Setenv(key, prev)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}

	for key, val := range overrides {
		if err := os.Setenv(key, val); err != nil {
			t.Fatalf("set env %s: %v", key, err)
		}
	}
}

func validEnvBase() map[string]string {
	return map[string]string{
		"DATABASE_URL":    "postgres://crowdline_app:secret@localhost:5432/crowdline_dev?sslmode=disable",
		"JWT_SECRET":      "0123456789abcdef0123456789abcdef",
		"QR_HMAC_SECRETS": "v1:0123456789abcdef0123456789abcdef",
	}
}

func TestLoadValidConfigWithDefaults(t *testing.T) {
	isolateConfigEnv(t, validEnvBase())

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected valid config with defaults, got error: %v", err)
	}

	if cfg.AppEnv != "development" {
		t.Fatalf("expected default APP_ENV=development, got %q", cfg.AppEnv)
	}
	if cfg.AppPort != "8080" {
		t.Fatalf("expected default APP_PORT=8080, got %q", cfg.AppPort)
	}
	if cfg.AccessTokenTTLMinutes != 15 {
		t.Fatalf("expected default ACCESS_TOKEN_TTL_MINUTES=15, got %d", cfg.AccessTokenTTLMinutes)
	}
	if cfg.RefreshTokenTTLDays != 7 {
		t.Fatalf("expected default REFRESH_TOKEN_TTL_DAYS=7, got %d", cfg.RefreshTokenTTLDays)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:4200" {
		t.Fatalf("expected default CORS_ALLOWED_ORIGINS=[http://localhost:4200], got %v", cfg.CORSAllowedOrigins)
	}
	if cfg.ReservationTTLMinutes != 10 {
		t.Fatalf("expected default RESERVATION_TTL_MINUTES=10, got %d", cfg.ReservationTTLMinutes)
	}
	if cfg.DefaultCurrency != "ETB" {
		t.Fatalf("expected default DEFAULT_CURRENCY=ETB, got %q", cfg.DefaultCurrency)
	}
	if cfg.CookieSecure {
		t.Fatal("expected default COOKIE_SECURE=false")
	}
	if !cfg.EnableSwagger {
		t.Fatal("expected default ENABLE_SWAGGER=true")
	}
	if cfg.StorageProvider != "local" {
		t.Fatalf("expected default STORAGE_PROVIDER=local, got %q", cfg.StorageProvider)
	}
	if cfg.UploadDir != "./uploads" {
		t.Fatalf("expected default UPLOAD_DIR=./uploads, got %q", cfg.UploadDir)
	}
	if cfg.DBMaxOpenConns != 20 || cfg.DBMaxIdleConns != 10 ||
		cfg.DBConnMaxLifetimeMinutes != 30 || cfg.DBConnMaxIdleTimeMinutes != 5 {
		t.Fatalf("unexpected default pool settings: %+v", cfg)
	}
}

func TestLoadMultipleCORSOrigins(t *testing.T) {
	envMap := validEnvBase()
	envMap["CORS_ALLOWED_ORIGINS"] = "http://localhost:4200, https://app.crowdline.et"
	isolateConfigEnv(t, envMap)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected valid config, got error: %v", err)
	}
	if len(cfg.CORSAllowedOrigins) != 2 ||
		cfg.CORSAllowedOrigins[0] != "http://localhost:4200" ||
		cfg.CORSAllowedOrigins[1] != "https://app.crowdline.et" {
		t.Fatalf("unexpected parsed CORS origins: %v", cfg.CORSAllowedOrigins)
	}
}

func TestLoadMissingRequiredVars(t *testing.T) {
	requiredKeys := []string{"DATABASE_URL", "JWT_SECRET", "QR_HMAC_SECRETS"}

	for _, missingKey := range requiredKeys {
		t.Run("missing_"+missingKey, func(t *testing.T) {
			envMap := validEnvBase()
			delete(envMap, missingKey)
			isolateConfigEnv(t, envMap)

			if _, err := Load(); err == nil {
				t.Fatalf("expected error when %s is missing", missingKey)
			}
		})
	}
}

func TestLoadValidationErrors(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]string
		wantSub   string
	}{
		{
			name:      "empty DATABASE_URL",
			overrides: map[string]string{"DATABASE_URL": "   "},
			wantSub:   "DATABASE_URL",
		},
		{
			name:      "invalid DATABASE_URL scheme",
			overrides: map[string]string{"DATABASE_URL": "mysql://user:pass@localhost:3306/db"},
			wantSub:   "DATABASE_URL must use postgres or postgresql",
		},
		{
			name:      "missing DATABASE_URL host",
			overrides: map[string]string{"DATABASE_URL": "postgres:///crowdline_dev"},
			wantSub:   "DATABASE_URL must include a database host",
		},
		{
			name:      "short JWT_SECRET",
			overrides: map[string]string{"JWT_SECRET": "too-short-secret"},
			wantSub:   "at least 32 characters",
		},
		{
			name:      "whitespace JWT_SECRET",
			overrides: map[string]string{"JWT_SECRET": strings.Repeat(" ", 40)},
			wantSub:   "JWT_SECRET is required",
		},
		{
			name:      "leading whitespace JWT_SECRET",
			overrides: map[string]string{"JWT_SECRET": " 0123456789abcdef0123456789abcdef"},
			wantSub:   "leading or trailing whitespace",
		},
		{
			name:      "whitespace QR_HMAC_SECRETS",
			overrides: map[string]string{"QR_HMAC_SECRETS": "   "},
			wantSub:   "QR_HMAC_SECRETS is required",
		},
		{
			name:      "zero access token TTL",
			overrides: map[string]string{"ACCESS_TOKEN_TTL_MINUTES": "0"},
			wantSub:   "ACCESS_TOKEN_TTL_MINUTES",
		},
		{
			name:      "zero refresh token TTL",
			overrides: map[string]string{"REFRESH_TOKEN_TTL_DAYS": "0"},
			wantSub:   "REFRESH_TOKEN_TTL_DAYS",
		},
		{
			name:      "wildcard CORS origin",
			overrides: map[string]string{"CORS_ALLOWED_ORIGINS": "*"},
			wantSub:   "wildcard",
		},
		{
			name:      "CORS origin with path",
			overrides: map[string]string{"CORS_ALLOWED_ORIGINS": "http://localhost:4200/app"},
			wantSub:   "must not include path",
		},
		{
			name:      "invalid CORS origin scheme",
			overrides: map[string]string{"CORS_ALLOWED_ORIGINS": "ftp://localhost:4200"},
			wantSub:   "invalid origin",
		},
		{
			name:      "zero reservation TTL",
			overrides: map[string]string{"RESERVATION_TTL_MINUTES": "0"},
			wantSub:   "RESERVATION_TTL_MINUTES",
		},
		{
			name:      "negative reservation TTL",
			overrides: map[string]string{"RESERVATION_TTL_MINUTES": "-5"},
			wantSub:   "RESERVATION_TTL_MINUTES",
		},
		{
			name:      "lowercase currency",
			overrides: map[string]string{"DEFAULT_CURRENCY": "etb"},
			wantSub:   "DEFAULT_CURRENCY",
		},
		{
			name:      "non-numeric port",
			overrides: map[string]string{"APP_PORT": "http"},
			wantSub:   "APP_PORT",
		},
		{
			name:      "port out of range zero",
			overrides: map[string]string{"APP_PORT": "0"},
			wantSub:   "APP_PORT",
		},
		{
			name:      "port out of range high",
			overrides: map[string]string{"APP_PORT": "65536"},
			wantSub:   "APP_PORT",
		},
		{
			name:      "invalid STORAGE_PROVIDER",
			overrides: map[string]string{"STORAGE_PROVIDER": "s3"},
			wantSub:   "STORAGE_PROVIDER must be 'local' or 'r2'",
		},
		{
			name:      "r2 missing R2_ACCESS_KEY_ID",
			overrides: map[string]string{"STORAGE_PROVIDER": "r2", "R2_SECRET_ACCESS_KEY": "sec", "R2_BUCKET_NAME": "bkt", "R2_ACCOUNT_ID": "acc"},
			wantSub:   "R2_ACCESS_KEY_ID is required",
		},
		{
			name:      "r2 missing R2_SECRET_ACCESS_KEY",
			overrides: map[string]string{"STORAGE_PROVIDER": "r2", "R2_ACCESS_KEY_ID": "ak", "R2_BUCKET_NAME": "bkt", "R2_ACCOUNT_ID": "acc"},
			wantSub:   "R2_SECRET_ACCESS_KEY is required",
		},
		{
			name:      "r2 missing R2_BUCKET_NAME",
			overrides: map[string]string{"STORAGE_PROVIDER": "r2", "R2_ACCESS_KEY_ID": "ak", "R2_SECRET_ACCESS_KEY": "sec", "R2_ACCOUNT_ID": "acc"},
			wantSub:   "R2_BUCKET_NAME is required",
		},
		{
			name:      "r2 missing R2_ACCOUNT_ID and R2_ENDPOINT",
			overrides: map[string]string{"STORAGE_PROVIDER": "r2", "R2_ACCESS_KEY_ID": "ak", "R2_SECRET_ACCESS_KEY": "sec", "R2_BUCKET_NAME": "bkt"},
			wantSub:   "R2_ACCOUNT_ID or R2_ENDPOINT is required",
		},
		{
			name: "r2 production requires https endpoint",
			overrides: map[string]string{
				"APP_ENV":                "production",
				"COOKIE_SECURE":          "true",
				"ENABLE_SWAGGER":         "false",
				"SKYPAY_BASE_URL":        "https://sandbox.skypay.et",
				"SKYPAY_MERCHANT_ID":     "merch-1",
				"SKYPAY_API_KEY":         "key-1",
				"SKYPAY_CALLBACK_SECRET": "cb-secret-1",
				"STORAGE_PROVIDER":       "r2",
				"R2_ACCESS_KEY_ID":       "ak",
				"R2_SECRET_ACCESS_KEY":   "sec",
				"R2_BUCKET_NAME":         "bkt",
				"R2_ENDPOINT":            "http://insecure.r2.local",
			},
			wantSub: "R2_ENDPOINT must use https",
		},
		{
			name: "r2 production requires https public base URL",
			overrides: map[string]string{
				"APP_ENV":                "production",
				"COOKIE_SECURE":          "true",
				"ENABLE_SWAGGER":         "false",
				"SKYPAY_BASE_URL":        "https://sandbox.skypay.et",
				"SKYPAY_MERCHANT_ID":     "merch-1",
				"SKYPAY_API_KEY":         "key-1",
				"SKYPAY_CALLBACK_SECRET": "cb-secret-1",
				"STORAGE_PROVIDER":       "r2",
				"R2_ACCESS_KEY_ID":       "ak",
				"R2_SECRET_ACCESS_KEY":   "sec",
				"R2_BUCKET_NAME":         "bkt",
				"R2_ACCOUNT_ID":          "acc-123",
				"R2_PUBLIC_BASE_URL":     "http://cdn.example.com",
			},
			wantSub: "R2_PUBLIC_BASE_URL must use https",
		},
		{
			name:      "empty upload dir",
			overrides: map[string]string{"UPLOAD_DIR": "   "},
			wantSub:   "UPLOAD_DIR",
		},
		{
			name:      "DB_MAX_OPEN_CONNS zero",
			overrides: map[string]string{"DB_MAX_OPEN_CONNS": "0"},
			wantSub:   "DB_MAX_OPEN_CONNS",
		},
		{
			name:      "DB_MAX_IDLE_CONNS negative",
			overrides: map[string]string{"DB_MAX_IDLE_CONNS": "-1"},
			wantSub:   "DB_MAX_IDLE_CONNS",
		},
		{
			name:      "DB_MAX_IDLE_CONNS exceeds max open",
			overrides: map[string]string{"DB_MAX_OPEN_CONNS": "5", "DB_MAX_IDLE_CONNS": "6"},
			wantSub:   "DB_MAX_IDLE_CONNS",
		},
		{
			name:      "DB_CONN_MAX_LIFETIME_MINUTES zero",
			overrides: map[string]string{"DB_CONN_MAX_LIFETIME_MINUTES": "0"},
			wantSub:   "DB_CONN_MAX_LIFETIME_MINUTES",
		},
		{
			name:      "DB_CONN_MAX_IDLE_TIME_MINUTES zero",
			overrides: map[string]string{"DB_CONN_MAX_IDLE_TIME_MINUTES": "0"},
			wantSub:   "DB_CONN_MAX_IDLE_TIME_MINUTES",
		},
		{
			name:      "negative STORAGE_ORPHAN_SWEEPER_INTERVAL_MINUTES",
			overrides: map[string]string{"STORAGE_ORPHAN_SWEEPER_INTERVAL_MINUTES": "-1"},
			wantSub:   "STORAGE_ORPHAN_SWEEPER_INTERVAL_MINUTES",
		},
		{
			name:      "negative STORAGE_ORPHAN_MIN_AGE_HOURS",
			overrides: map[string]string{"STORAGE_ORPHAN_MIN_AGE_HOURS": "-1"},
			wantSub:   "STORAGE_ORPHAN_MIN_AGE_HOURS",
		},
		{
			name: "production requires COOKIE_SECURE=true",
			overrides: map[string]string{
				"APP_ENV":                "production",
				"COOKIE_SECURE":          "false",
				"ENABLE_SWAGGER":         "false",
				"SKYPAY_BASE_URL":        "https://sandbox.skypay.et",
				"SKYPAY_MERCHANT_ID":     "merch-1",
				"SKYPAY_API_KEY":         "key-1",
				"SKYPAY_CALLBACK_SECRET": "cb-secret-1",
			},
			wantSub: "COOKIE_SECURE must be true",
		},
		{
			name: "production requires ENABLE_SWAGGER=false",
			overrides: map[string]string{
				"APP_ENV":                "production",
				"COOKIE_SECURE":          "true",
				"ENABLE_SWAGGER":         "true",
				"SKYPAY_BASE_URL":        "https://sandbox.skypay.et",
				"SKYPAY_MERCHANT_ID":     "merch-1",
				"SKYPAY_API_KEY":         "key-1",
				"SKYPAY_CALLBACK_SECRET": "cb-secret-1",
			},
			wantSub: "ENABLE_SWAGGER must be false",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			envMap := validEnvBase()
			for k, v := range tc.overrides {
				envMap[k] = v
			}
			isolateConfigEnv(t, envMap)

			_, err := Load()
			if err == nil {
				t.Fatalf("expected validation error containing %q, got nil", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("expected error containing %q, got %v", tc.wantSub, err)
			}
		})
	}
}

func TestLoadValidProductionConfig(t *testing.T) {
	envMap := validEnvBase()
	envMap["APP_ENV"] = "production"
	envMap["COOKIE_SECURE"] = "true"
	envMap["ENABLE_SWAGGER"] = "false"
	envMap["SKYPAY_MODE"] = "live"
	envMap["SKYPAY_BASE_URL"] = "https://api.skypay.et"
	envMap["SKYPAY_MERCHANT_ID"] = "merch-live"
	envMap["SKYPAY_API_KEY"] = "key-live"
	envMap["SKYPAY_CALLBACK_SECRET"] = "cb-secret-live"
	isolateConfigEnv(t, envMap)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected valid production config, got %v", err)
	}
	if cfg.StorageOrphanSweeperIntervalMinutes != 60 || cfg.StorageOrphanMinAgeHours != 24 {
		t.Fatalf("unexpected storage sweeper defaults: interval=%d age=%d", cfg.StorageOrphanSweeperIntervalMinutes, cfg.StorageOrphanMinAgeHours)
	}
}

func TestLoadValidR2ProductionConfig(t *testing.T) {
	t.Run("derives R2 endpoint from account ID and allows empty UPLOAD_DIR", func(t *testing.T) {
		envMap := validEnvBase()
		envMap["APP_ENV"] = "production"
		envMap["COOKIE_SECURE"] = "true"
		envMap["ENABLE_SWAGGER"] = "false"
		envMap["SKYPAY_MODE"] = "live"
		envMap["SKYPAY_BASE_URL"] = "https://api.skypay.et"
		envMap["SKYPAY_MERCHANT_ID"] = "merch-live"
		envMap["SKYPAY_API_KEY"] = "key-live"
		envMap["SKYPAY_CALLBACK_SECRET"] = "cb-secret-live"
		envMap["STORAGE_PROVIDER"] = "R2"
		envMap["UPLOAD_DIR"] = ""
		envMap["R2_ACCOUNT_ID"] = "acct123"
		envMap["R2_ACCESS_KEY_ID"] = "r2-access-key"
		envMap["R2_SECRET_ACCESS_KEY"] = "r2-secret-key"
		envMap["R2_BUCKET_NAME"] = "daftech-prod"
		envMap["R2_PUBLIC_BASE_URL"] = "https://media.daftech.et/"
		isolateConfigEnv(t, envMap)

		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected valid R2 production config, got %v", err)
		}
		if cfg.StorageProvider != "r2" {
			t.Fatalf("expected normalized StorageProvider=r2, got %q", cfg.StorageProvider)
		}
		if cfg.R2Endpoint != "https://acct123.r2.cloudflarestorage.com" {
			t.Fatalf("expected derived R2 endpoint, got %q", cfg.R2Endpoint)
		}
		if cfg.R2PublicBaseURL != "https://media.daftech.et" {
			t.Fatalf("expected trimmed R2_PUBLIC_BASE_URL, got %q", cfg.R2PublicBaseURL)
		}
	})

	t.Run("accepts explicit R2_ENDPOINT without R2_ACCOUNT_ID", func(t *testing.T) {
		envMap := validEnvBase()
		envMap["APP_ENV"] = "production"
		envMap["COOKIE_SECURE"] = "true"
		envMap["ENABLE_SWAGGER"] = "false"
		envMap["SKYPAY_MODE"] = "live"
		envMap["SKYPAY_BASE_URL"] = "https://api.skypay.et"
		envMap["SKYPAY_MERCHANT_ID"] = "merch-live"
		envMap["SKYPAY_API_KEY"] = "key-live"
		envMap["SKYPAY_CALLBACK_SECRET"] = "cb-secret-live"
		envMap["STORAGE_PROVIDER"] = "r2"
		envMap["R2_ACCESS_KEY_ID"] = "r2-access-key"
		envMap["R2_SECRET_ACCESS_KEY"] = "r2-secret-key"
		envMap["R2_BUCKET_NAME"] = "daftech-prod"
		envMap["R2_ENDPOINT"] = "https://custom.r2.cloudflarestorage.com/"
		isolateConfigEnv(t, envMap)

		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected valid R2 config with explicit endpoint, got %v", err)
		}
		if cfg.R2Endpoint != "https://custom.r2.cloudflarestorage.com" {
			t.Fatalf("expected normalized endpoint, got %q", cfg.R2Endpoint)
		}
	})
}

func TestLoadPortFallbackAndPrecedence(t *testing.T) {
	t.Run("uses PORT when APP_PORT is unset", func(t *testing.T) {
		envMap := validEnvBase()
		envMap["PORT"] = "3000"
		isolateConfigEnv(t, envMap)

		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected valid config with PORT fallback, got %v", err)
		}
		if cfg.AppPort != "3000" {
			t.Fatalf("expected AppPort=3000 from PORT, got %q", cfg.AppPort)
		}
	})

	t.Run("prefers APP_PORT over PORT when both are set", func(t *testing.T) {
		envMap := validEnvBase()
		envMap["APP_PORT"] = "8081"
		envMap["PORT"] = "3000"
		isolateConfigEnv(t, envMap)

		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected valid config with APP_PORT and PORT, got %v", err)
		}
		if cfg.AppPort != "8081" {
			t.Fatalf("expected AppPort=8081 from APP_PORT, got %q", cfg.AppPort)
		}
	})
}
