package utils

import (
	"log/slog"
	"os"
	"strings"
)

func NewLogger() *slog.Logger {
	handler := slog.NewJSONHandler(
		os.Stdout,
		&slog.HandlerOptions{
			Level:       slog.LevelInfo,
			ReplaceAttr: redactSensitiveAttributes,
		},
	)

	return slog.New(handler)
}

func redactSensitiveAttributes(
	groups []string,
	attr slog.Attr,
) slog.Attr {
	key := strings.ToLower(attr.Key)

	sensitiveKeys := []string{
		"password",
		"secret",
		"token",
		"authorization",
		"cookie",
		"api_key",
		"apikey",
		"credential",
		"qr_payload",
		"qrpayload",
	}

	for _, sensitiveKey := range sensitiveKeys {
		if strings.Contains(key, sensitiveKey) {
			return slog.String(attr.Key, "[REDACTED]")
		}
	}

	return attr
}
