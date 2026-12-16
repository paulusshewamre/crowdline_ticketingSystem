package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"crowdline/backend/internal/domain"
)

// StorageService abstracts binary file storage outside the webroot (§18.2, DEC-24).
type StorageService interface {
	Save(ctx context.Context, key string, r io.Reader) (int64, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// ManagedStorage extends StorageService with key enumeration for orphan reconciliation.
type ManagedStorage interface {
	StorageService
	ListKeysOlderThan(ctx context.Context, minAge time.Duration) ([]string, error)
}

// PublicURLProvider is optionally implemented by storage backends that can expose
// direct public CDN URLs for approved public assets (such as promotional event images).
type PublicURLProvider interface {
	PublicURL(key string) (string, bool)
}

// LocalStorageService stores private uploads on the local filesystem under a canonicalized root directory.
type LocalStorageService struct {
	rootDir string
}

// NewLocalStorageService initializes a LocalStorageService rooted at rootDir.
func NewLocalStorageService(rootDir string) (*LocalStorageService, error) {
	trimmed := strings.TrimSpace(rootDir)
	if trimmed == "" {
		return nil, fmt.Errorf("storage root directory cannot be empty")
	}

	absRoot, err := filepath.Abs(trimmed)
	if err != nil {
		return nil, fmt.Errorf("resolve storage root directory: %w", err)
	}

	if err := os.MkdirAll(absRoot, 0o700); err != nil {
		return nil, fmt.Errorf("create storage root directory: %w", err)
	}

	canonicalRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, fmt.Errorf("canonicalize storage root directory: %w", err)
	}

	return &LocalStorageService{rootDir: canonicalRoot}, nil
}

// validateStorageKey normalizes and validates a slash-separated storage key against
// path traversal, empty segments, null bytes, backslashes, and leading/trailing slashes.
func validateStorageKey(key string) (string, error) {
	if key == "" || strings.ContainsRune(key, '\x00') || strings.ContainsRune(key, '\\') {
		return "", domain.NewError(domain.ErrValidation, "INVALID_STORAGE_KEY", "Invalid storage key", nil)
	}
	if strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") {
		return "", domain.NewError(domain.ErrValidation, "INVALID_STORAGE_KEY", "Invalid storage key", nil)
	}

	cleaned := filepath.Clean(filepath.FromSlash(key))
	if !filepath.IsLocal(cleaned) || cleaned == "." {
		return "", domain.NewError(domain.ErrValidation, "INVALID_STORAGE_KEY", "Storage key escapes root directory", nil)
	}

	for _, segment := range strings.Split(cleaned, string(os.PathSeparator)) {
		if segment == "" || segment == "." || segment == ".." {
			return "", domain.NewError(domain.ErrValidation, "INVALID_STORAGE_KEY", "Invalid storage key segment", nil)
		}
	}

	return filepath.ToSlash(cleaned), nil
}

func (s *LocalStorageService) resolveSafePath(key string) (string, error) {
	normalized, err := validateStorageKey(key)
	if err != nil {
		return "", err
	}

	cleaned := filepath.FromSlash(normalized)

	// Reject any symbolic link at any existing path segment under rootDir.
	current := s.rootDir
	for _, segment := range strings.Split(cleaned, string(os.PathSeparator)) {
		current = filepath.Join(current, segment)
		info, statErr := os.Lstat(current)
		if statErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return "", domain.NewError(domain.ErrValidation, "SYMLINK_NOT_ALLOWED", "Symbolic links are not permitted in storage paths", nil)
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return "", fmt.Errorf("stat storage path segment: %w", statErr)
		}
	}

	rel, err := filepath.Rel(s.rootDir, current)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", domain.NewError(domain.ErrValidation, "INVALID_STORAGE_KEY", "Storage key escapes root directory", nil)
	}

	return current, nil
}

// Save writes r atomically to key inside the storage root using no-overwrite semantics.
// Returns domain.ErrConflict if key already exists.
func (s *LocalStorageService) Save(ctx context.Context, key string, r io.Reader) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if r == nil {
		return 0, domain.NewError(domain.ErrValidation, "EMPTY_UPLOAD", "Upload stream cannot be nil", nil)
	}

	targetPath, err := s.resolveSafePath(key)
	if err != nil {
		return 0, err
	}

	if _, statErr := os.Lstat(targetPath); statErr == nil {
		return 0, domain.NewError(domain.ErrConflict, "STORAGE_KEY_EXISTS", "A file already exists for this storage key", nil)
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return 0, fmt.Errorf("check target storage key: %w", statErr)
	}

	parentDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(parentDir, 0o700); err != nil {
		return 0, fmt.Errorf("create storage subdirectory: %w", err)
	}

	// Re-verify parent directory canonical path after creation to defeat symlink swaps.
	resolvedParent, err := filepath.EvalSymlinks(parentDir)
	if err != nil {
		return 0, fmt.Errorf("resolve storage parent directory: %w", err)
	}
	if resolvedParent != s.rootDir && !strings.HasPrefix(resolvedParent, s.rootDir+string(os.PathSeparator)) {
		return 0, domain.NewError(domain.ErrValidation, "SYMLINK_NOT_ALLOWED", "Storage directory resolves outside root", nil)
	}

	tmpFile, err := os.CreateTemp(parentDir, ".upload-*")
	if err != nil {
		return 0, fmt.Errorf("create temp upload file: %w", err)
	}
	tmpPath := tmpFile.Name()

	cleanupTemp := func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}

	if err := tmpFile.Chmod(0o600); err != nil {
		cleanupTemp()
		return 0, fmt.Errorf("chmod temp upload file: %w", err)
	}

	written, copyErr := io.Copy(tmpFile, r)
	if copyErr != nil {
		cleanupTemp()
		return 0, copyErr
	}

	if err := ctx.Err(); err != nil {
		cleanupTemp()
		return 0, err
	}

	if err := tmpFile.Sync(); err != nil {
		cleanupTemp()
		return 0, fmt.Errorf("sync temp upload file: %w", err)
	}

	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return 0, fmt.Errorf("close temp upload file: %w", err)
	}

	// Atomic hard-link publish guarantees no-overwrite semantics (EEXIST -> ErrConflict).
	if err := os.Link(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		if errors.Is(err, os.ErrExist) {
			return 0, domain.NewError(domain.ErrConflict, "STORAGE_KEY_EXISTS", "A file already exists for this storage key", nil)
		}
		return 0, fmt.Errorf("commit upload file: %w", err)
	}
	_ = os.Remove(tmpPath)

	return written, nil
}

// Open opens a regular file at key for streaming reads. Rejects symlinks and non-regular files.
func (s *LocalStorageService) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	targetPath, err := s.resolveSafePath(key)
	if err != nil {
		return nil, err
	}

	info, err := os.Lstat(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, domain.NewError(domain.ErrNotFound, "FILE_NOT_FOUND", "Stored document could not be found", nil)
		}
		return nil, fmt.Errorf("stat stored file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_STORAGE_OBJECT", "Stored object is not a regular file", nil)
	}

	f, err := os.Open(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, domain.NewError(domain.ErrNotFound, "FILE_NOT_FOUND", "Stored document could not be found", nil)
		}
		return nil, fmt.Errorf("open stored file: %w", err)
	}

	return f, nil
}

// Delete removes a regular file at key. Missing files are treated idempotently (nil error).
func (s *LocalStorageService) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	targetPath, err := s.resolveSafePath(key)
	if err != nil {
		return err
	}

	info, err := os.Lstat(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat stored file for delete: %w", err)
	}
	if !info.Mode().IsRegular() {
		return domain.NewError(domain.ErrValidation, "INVALID_STORAGE_OBJECT", "Refusing to delete non-regular file", nil)
	}

	if err := os.Remove(targetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete stored file: %w", err)
	}

	return nil
}

// ListKeysOlderThan scans rootDir without following symlinks and returns safe storage keys
// for regular files whose modification time is at least minAge old (§18.2).
func (s *LocalStorageService) ListKeysOlderThan(ctx context.Context, minAge time.Duration) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if minAge < 0 {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_MIN_AGE", "minAge cannot be negative", nil)
	}

	cutoff := time.Now().UTC().Add(-minAge)
	var keys []string

	walkErr := filepath.WalkDir(s.rootDir, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			return err
		}
		if path == s.rootDir {
			return nil
		}

		// Never traverse or index symlinks.
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}

		rel, relErr := filepath.Rel(s.rootDir, path)
		if relErr != nil {
			return relErr
		}
		key := filepath.ToSlash(rel)
		if _, safeErr := s.resolveSafePath(key); safeErr != nil {
			return nil
		}

		info, infoErr := d.Info()
		if infoErr != nil {
			if errors.Is(infoErr, os.ErrNotExist) {
				return nil
			}
			return infoErr
		}
		if info.ModTime().UTC().After(cutoff) {
			return nil
		}

		keys = append(keys, key)
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("scan storage keys: %w", walkErr)
	}

	sort.Strings(keys)
	return keys, nil
}
