package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"crowdline/backend/internal/domain"
)

func TestLocalStorageServiceSaveOpenDeleteNoOverwriteAndSymlinks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	root := t.TempDir()
	svc, err := NewLocalStorageService(root)
	if err != nil {
		t.Fatalf("NewLocalStorageService: %v", err)
	}

	payload := []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\n")
	key := "550e8400-e29b-41d4-a716-446655440000.pdf"

	written, err := svc.Save(ctx, key, bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if written != int64(len(payload)) {
		t.Fatalf("expected %d bytes written, got %d", len(payload), written)
	}

	// Enforce no-overwrite semantics on duplicate storage key
	if _, err := svc.Save(ctx, key, bytes.NewReader([]byte("%PDF-1.7\noverwrite"))); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict when saving duplicate key, got %v", err)
	}

	info, err := os.Stat(filepath.Join(root, key))
	if err != nil {
		t.Fatalf("stat saved file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected file mode 0600, got %o", info.Mode().Perm())
	}

	rc, err := svc.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	readBack, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(readBack, payload) {
		t.Fatalf("read back mismatch: got %q, want %q", readBack, payload)
	}

	// Symlink inside storage root must be rejected on Save, Open, and Delete
	outsideFile := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	symlinkKey := "symlink-escape.pdf"
	if err := os.Symlink(outsideFile, filepath.Join(root, symlinkKey)); err != nil {
		t.Fatalf("create symlink: %v", err)
	}
	if _, err := svc.Open(ctx, symlinkKey); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("Open(symlink): expected ErrValidation, got %v", err)
	}
	if _, err := svc.Save(ctx, symlinkKey, bytes.NewReader(payload)); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("Save(symlink): expected ErrValidation, got %v", err)
	}
	if err := svc.Delete(ctx, symlinkKey); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("Delete(symlink): expected ErrValidation, got %v", err)
	}

	// Delete removes regular file and second Delete is idempotent
	if err := svc.Delete(ctx, key); err != nil {
		t.Fatalf("first Delete: %v", err)
	}
	if err := svc.Delete(ctx, key); err != nil {
		t.Fatalf("second idempotent Delete: %v", err)
	}

	_, err = svc.Open(ctx, key)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	// Path traversal & invalid keys must be rejected
	badKeys := []string{
		"",
		"../escape.pdf",
		"sub/../../escape.pdf",
		"/etc/passwd",
		`sub\file.pdf`,
		"trailing/",
		"bad\x00key.pdf",
	}
	for _, bad := range badKeys {
		if _, err := svc.Save(ctx, bad, bytes.NewReader(payload)); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("Save(%q): expected ErrValidation, got %v", bad, err)
		}
		if _, err := svc.Open(ctx, bad); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("Open(%q): expected ErrValidation, got %v", bad, err)
		}
		if err := svc.Delete(ctx, bad); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("Delete(%q): expected ErrValidation, got %v", bad, err)
		}
	}
}

func TestValidateDocumentUpload(t *testing.T) {
	t.Parallel()

	validPDF := []byte("%PDF-1.7\n%âãÏÓ\n1 0 obj << >> endobj\n")
	validPNG := []byte{
		0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n',
		0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R',
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53, 0xde,
	}
	validJPEG := []byte{
		0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00,
		0x01, 0x01, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0xff, 0xd9,
	}

	t.Run("accepts valid PDF, PNG, and JPEG files", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name     string
			data     []byte
			wantMIME string
			wantExt  string
		}{
			{"license.PDF", validPDF, "application/pdf", ".pdf"},
			{"tin_cert.png", validPNG, "image/png", ".png"},
			{"permit.JPG", validJPEG, "image/jpeg", ".jpg"},
			{"permit.jpeg", validJPEG, "image/jpeg", ".jpeg"},
		}

		for _, tc := range cases {
			validated, err := ValidateDocumentUpload(tc.name, int64(len(tc.data)), bytes.NewReader(tc.data))
			if err != nil {
				t.Fatalf("%s: unexpected error: %v", tc.name, err)
			}
			if validated.MimeType != tc.wantMIME || validated.Extension != tc.wantExt {
				t.Fatalf("%s: got mime=%q ext=%q, want mime=%q ext=%q", tc.name, validated.MimeType, validated.Extension, tc.wantMIME, tc.wantExt)
			}
			out, err := io.ReadAll(validated.Reader)
			if err != nil {
				t.Fatalf("%s: read validated stream: %v", tc.name, err)
			}
			if !bytes.Equal(out, tc.data) {
				t.Fatalf("%s: stream content altered", tc.name)
			}
		}
	})

	t.Run("rejects negative and empty declared sizes with ErrValidation (400)", func(t *testing.T) {
		t.Parallel()
		if _, err := ValidateDocumentUpload("neg.pdf", -2, bytes.NewReader(validPDF)); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("expected ErrValidation for negative size -2, got %v", err)
		}
		if _, err := ValidateDocumentUpload("empty.pdf", 0, bytes.NewReader(nil)); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("expected ErrValidation for declared 0 bytes, got %v", err)
		}
		if _, err := ValidateDocumentUpload("empty.pdf", UnknownDeclaredSize, bytes.NewReader(nil)); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("expected ErrValidation for 0-byte stream, got %v", err)
		}
	})

	t.Run("rejects oversized files (>10 MiB) upfront and cleans up partial temp files on stream overflow", func(t *testing.T) {
		t.Parallel()
		if _, err := ValidateDocumentUpload("huge.pdf", MaxDocumentBytes+1, bytes.NewReader(validPDF)); !errors.Is(err, domain.ErrPayloadTooLarge) {
			t.Fatalf("expected ErrPayloadTooLarge for declared >10MiB, got %v", err)
		}

		// Stream exceeding 10 MiB when declaredSize is UnknownDeclaredSize (-1)
		oversizedStream := io.MultiReader(
			bytes.NewReader(validPDF),
			io.LimitReader(zeroReader{}, MaxDocumentBytes),
		)
		validated, err := ValidateDocumentUpload("sneaky.pdf", UnknownDeclaredSize, oversizedStream)
		if err != nil {
			t.Fatalf("ValidateDocumentUpload: unexpected header error: %v", err)
		}

		root := t.TempDir()
		svc, err := NewLocalStorageService(root)
		if err != nil {
			t.Fatalf("NewLocalStorageService: %v", err)
		}
		_, saveErr := svc.Save(context.Background(), "sneaky.pdf", validated.Reader)
		if !errors.Is(saveErr, domain.ErrPayloadTooLarge) {
			t.Fatalf("expected ErrPayloadTooLarge during Save, got %v", saveErr)
		}

		// Verify zero residual target or .upload-* temp files remain in root
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatalf("ReadDir: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected empty storage dir after failed oversized Save, found %d entries", len(entries))
		}
	})

	t.Run("rejects disallowed extensions and spoofed magic bytes with ErrUnsupportedMediaType (415)", func(t *testing.T) {
		t.Parallel()
		spoofCases := []struct {
			name string
			data []byte
		}{
			{"malware.exe", []byte("MZ\x90\x00\x03\x00\x00\x00")},
			{"script.html", []byte("<html><body>hello</body></html>")},
			{"fake.pdf", []byte("<html><body>not a pdf</body></html>")},
			{"png_as_pdf.pdf", validPNG},
			{"pdf_as_jpg.jpg", validPDF},
		}

		for _, tc := range spoofCases {
			_, err := ValidateDocumentUpload(tc.name, int64(len(tc.data)), bytes.NewReader(tc.data))
			if !errors.Is(err, domain.ErrUnsupportedMediaType) {
				t.Errorf("%s: expected ErrUnsupportedMediaType (415), got %v", tc.name, err)
			}
		}
	})
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

func TestLocalStorageServiceListKeysOlderThan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	root := t.TempDir()
	svc, err := NewLocalStorageService(root)
	if err != nil {
		t.Fatalf("NewLocalStorageService: %v", err)
	}

	oldKey := "events/old-doc.pdf"
	newKey := "events/new-doc.pdf"
	for _, k := range []string{oldKey, newKey} {
		if _, err := svc.Save(ctx, k, bytes.NewReader([]byte("%PDF-1.7\nok"))); err != nil {
			t.Fatalf("Save(%s): %v", k, err)
		}
	}

	oldTime := time.Now().UTC().Add(-25 * time.Hour)
	if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(oldKey)), oldTime, oldTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	outsideFile := filepath.Join(t.TempDir(), "outside.pdf")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(root, "escape-link.pdf")); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	keys, err := svc.ListKeysOlderThan(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("ListKeysOlderThan: %v", err)
	}
	if len(keys) != 1 || keys[0] != oldKey {
		t.Fatalf("expected [%s], got %v", oldKey, keys)
	}

	if _, err := svc.ListKeysOlderThan(ctx, -1*time.Second); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for negative minAge, got %v", err)
	}
}
