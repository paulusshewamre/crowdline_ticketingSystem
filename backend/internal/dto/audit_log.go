package dto

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

type AuditLogListQuery struct {
	EntityType string `form:"entity_type"`
	Action     string `form:"action"`
	UserID     string `form:"user_id"`
	From       string `form:"from"`
	To         string `form:"to"`
	Page       int    `form:"page"`
	Limit      int    `form:"limit"`
}

type AuditLogResponse struct {
	ID         uuid.UUID      `json:"id"`
	UserID     *uuid.UUID     `json:"user_id,omitempty"`
	ActorName  *string        `json:"actor_name,omitempty"`
	ActorEmail *string        `json:"actor_email,omitempty"`
	ActorRole  *string        `json:"actor_role,omitempty"`
	Action     string         `json:"action"`
	EntityType string         `json:"entity_type"`
	EntityID   *uuid.UUID     `json:"entity_id,omitempty"`
	Details    map[string]any `json:"details,omitempty"`
	IPAddress  *string        `json:"ip_address,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

var sensitiveAuditKeyFragments = []string{
	"password",
	"secret",
	"token",
	"api_key",
	"apikey",
	"hmac",
	"signature",
	"authorization",
	"cookie",
	"private_key",
	"qr_payload",
	"hash",
}

func isSensitiveAuditKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	for _, frag := range sensitiveAuditKeyFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

// SanitizeAuditDetails parses raw JSONB audit metadata and recursively redacts secret/token/hash fields.
func SanitizeAuditDetails(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	if len(parsed) == 0 {
		return nil
	}
	scrubbed, _ := sanitizeAuditValue(parsed).(map[string]any)
	return scrubbed
}

func sanitizeAuditValue(val any) any {
	switch typed := val.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, v := range typed {
			if isSensitiveAuditKey(k) {
				out[k] = "[REDACTED]"
				continue
			}
			out[k] = sanitizeAuditValue(v)
		}
		return out
	case []any:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			out = append(out, sanitizeAuditValue(item))
		}
		return out
	default:
		return val
	}
}
