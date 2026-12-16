package storage

import (
	"context"
	"fmt"
	"strings"
)

const (
	// ProviderLocal selects local filesystem object storage (development and single-node Docker).
	ProviderLocal = "local"
	// ProviderR2 selects Cloudflare R2 S3-compatible object storage (production / serverless).
	ProviderR2 = "r2"
)

// ProviderConfig selects and configures the storage backend implementation.
type ProviderConfig struct {
	Provider string
	LocalDir string
	R2       R2Config
}

// NewManagedStorage constructs the configured ManagedStorage backend without initializing
// unused providers (e.g., R2 initialization never touches the local filesystem).
func NewManagedStorage(ctx context.Context, cfg ProviderConfig) (ManagedStorage, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = ProviderLocal
	}

	switch provider {
	case ProviderLocal:
		return NewLocalStorageService(cfg.LocalDir)
	case ProviderR2:
		return NewR2StorageService(ctx, cfg.R2)
	default:
		return nil, fmt.Errorf("unsupported storage provider %q: must be %q or %q", provider, ProviderLocal, ProviderR2)
	}
}
