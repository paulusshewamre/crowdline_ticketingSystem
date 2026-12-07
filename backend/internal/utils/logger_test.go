package utils

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(
		slog.NewJSONHandler(
			buf,
			&slog.HandlerOptions{
				Level:       slog.LevelInfo,
				ReplaceAttr: redactSensitiveAttributes,
			},
		),
	)
}

func TestLoggerRedactsSensitiveAttributes(t *testing.T) {
	sensitiveCases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "lowercase password", key: "password", value: "p@ssw0rd!"},
		{name: "mixed case PasswordHash", key: "PasswordHash", value: "$2a$12$hash"},
		{name: "uppercase JWT_SECRET", key: "JWT_SECRET", value: "very-long-jwt-secret"},
		{name: "access_token", key: "access_token", value: "eyJhbGciOiJIUzI1NiJ9"},
		{name: "Authorization header", key: "Authorization", value: "Bearer secret.jwt.token"},
		{name: "Cookie header", key: "Cookie", value: "refresh_token=abc123"},
		{name: "api_key", key: "api_key", value: "sky_live_12345"},
		{name: "ApiKey camelCase", key: "ApiKey", value: "sky_live_67890"},
		{name: "db_credential", key: "db_credential", value: "user:pass"},
		{name: "qr_payload", key: "qr_payload", value: "v1.TICKET123.hmacsig"},
		{name: "uppercase QR_PAYLOAD", key: "QR_PAYLOAD", value: "v1.TICKET456.hmacsig"},
		{name: "camelCase qrPayload", key: "qrPayload", value: "v1.TICKET789.hmacsig"},
	}

	for _, tc := range sensitiveCases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := newTestLogger(&buf)

			logger.Info("sensitive check", tc.key, tc.value)

			output := buf.String()
			if strings.Contains(output, tc.value) {
				t.Fatalf("expected %s value to be redacted, got %s", tc.key, output)
			}

			var parsed map[string]any
			if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
				t.Fatalf("invalid JSON output: %v", err)
			}

			if parsed[tc.key] != "[REDACTED]" {
				t.Fatalf("expected %s to equal [REDACTED], got %v", tc.key, parsed[tc.key])
			}
		})
	}
}

func TestLoggerRedactsNestedGroupsAndPreservesNormalAttributes(t *testing.T) {
	var buf bytes.Buffer
	logger := newTestLogger(&buf)

	logger.Info(
		"ticket verification request",
		slog.String("request_id", "req-999"),
		slog.Int("status", 200),
		slog.Group(
			"ticket",
			slog.String("ticket_number", "TKT-2026-0001"),
			slog.String("qr_payload", "v1.TKT-2026-0001.deadbeef"),
			slog.Group(
				"auth",
				slog.String("RefreshToken", "raw-refresh-token-value"),
			),
		),
	)

	raw := buf.String()
	for _, secret := range []string{"v1.TKT-2026-0001.deadbeef", "raw-refresh-token-value"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("nested sensitive value %q leaked in log output: %s", secret, raw)
		}
	}

	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if parsed["request_id"] != "req-999" {
		t.Fatalf("expected request_id req-999, got %v", parsed["request_id"])
	}
	if parsed["status"] != float64(200) {
		t.Fatalf("expected status 200, got %v", parsed["status"])
	}

	ticketGroup, ok := parsed["ticket"].(map[string]any)
	if !ok {
		t.Fatalf("expected ticket group object, got %T", parsed["ticket"])
	}
	if ticketGroup["ticket_number"] != "TKT-2026-0001" {
		t.Fatalf("expected non-sensitive ticket_number preserved, got %v", ticketGroup["ticket_number"])
	}
	if ticketGroup["qr_payload"] != "[REDACTED]" {
		t.Fatalf("expected nested qr_payload to be [REDACTED], got %v", ticketGroup["qr_payload"])
	}

	authGroup, ok := ticketGroup["auth"].(map[string]any)
	if !ok {
		t.Fatalf("expected nested auth group object, got %T", ticketGroup["auth"])
	}
	if authGroup["RefreshToken"] != "[REDACTED]" {
		t.Fatalf("expected nested RefreshToken to be [REDACTED], got %v", authGroup["RefreshToken"])
	}
}
