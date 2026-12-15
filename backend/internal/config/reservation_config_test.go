package config

import "testing"

func validBaseConfig() Config {
	return Config{
		AppEnv:                            "test",
		AppPort:                           "8080",
		DatabaseURL:                       "postgres://crowdline_app:secret@localhost:5432/crowdline_test?sslmode=disable",
		JWTSecret:                         "0123456789abcdef0123456789abcdef",
		QRHMACSecrets:                     "v1:0123456789abcdef0123456789abcdef",
		AccessTokenTTLMinutes:             15,
		RefreshTokenTTLDays:               7,
		CORSAllowedOrigins:                []string{"http://localhost:4200"},
		ReservationTTLMinutes:             10,
		ReservationSweeperIntervalSeconds: 30,
		ReservationRateLimitPerMin:        30,
		DefaultCurrency:                   "ETB",
		UploadDir:                         "./uploads",
		DBMaxOpenConns:                    10,
		DBMaxIdleConns:                    5,
		DBConnMaxLifetimeMinutes:          30,
		DBConnMaxIdleTimeMinutes:          5,
	}
}

func TestConfigValidateReservationSettings(t *testing.T) {
	t.Parallel()

	cfg := validBaseConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}

	badSweeper := validBaseConfig()
	badSweeper.ReservationSweeperIntervalSeconds = 0
	if err := badSweeper.Validate(); err == nil {
		t.Fatalf("expected error for zero ReservationSweeperIntervalSeconds")
	}

	badRateLimit := validBaseConfig()
	badRateLimit.ReservationRateLimitPerMin = -5
	if err := badRateLimit.Validate(); err == nil {
		t.Fatalf("expected error for negative ReservationRateLimitPerMin")
	}
}
