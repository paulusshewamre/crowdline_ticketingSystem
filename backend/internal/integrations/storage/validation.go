package storage

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"daftech/backend/internal/domain"
)

// MaxDocumentBytes enforces the 10 MiB maximum size for organizer legal documents (§4.2, §18.2).
const MaxDocumentBytes int64 = 10 << 20

// MaxMultipartRequestBytes bounds the total HTTP multipart request body (10 MiB file + 1 MiB form overhead).
// HTTP handlers must wrap c.Request.Body with http.MaxBytesReader using this limit before parsing multipart data.
const MaxMultipartRequestBytes int64 = MaxDocumentBytes + (1 << 20)

// UnknownDeclaredSize indicates that the caller cannot determine the stream length ahead of reading.
const UnknownDeclaredSize int64 = -1

const sniffHeaderBytes = 512

var allowedDocumentExtensions = map[string]string{
	".pdf":  "application/pdf",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
}

// ValidatedUpload wraps a verified upload stream alongside its canonical MIME type and extension.
type ValidatedUpload struct {
	Reader    io.Reader
	MimeType  string
	Extension string
}

type boundedReader struct {
	r         io.Reader
	remaining int64
}

func (b *boundedReader) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		var probe [1]byte
		n, err := b.r.Read(probe[:])
		if n > 0 {
			return 0, domain.NewError(
				domain.ErrPayloadTooLarge,
				"PAYLOAD_TOO_LARGE",
				"Uploaded document exceeds the maximum allowed size of 10 MB",
				map[string]int64{"max_bytes": MaxDocumentBytes},
			)
		}
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}

	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}

	n, err := b.r.Read(p)
	b.remaining -= int64(n)
	return n, err
}

// ValidateDocumentUpload validates extension, declared size (1..10 MiB or UnknownDeclaredSize),
// and magic-byte content signature for organizer legal documents (PDF, JPEG, PNG).
func ValidateDocumentUpload(fileName string, declaredSize int64, r io.Reader) (*ValidatedUpload, error) {
	if r == nil {
		return nil, domain.NewError(domain.ErrValidation, "EMPTY_FILE", "Document file is required", nil)
	}

	if declaredSize < UnknownDeclaredSize {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_FILE_SIZE", "Declared file size cannot be negative", nil)
	}

	if declaredSize == 0 {
		return nil, domain.NewError(domain.ErrValidation, "EMPTY_FILE", "Uploaded document cannot be empty", nil)
	}

	if declaredSize > MaxDocumentBytes {
		return nil, domain.NewError(
			domain.ErrPayloadTooLarge,
			"PAYLOAD_TOO_LARGE",
			"Uploaded document exceeds the maximum allowed size of 10 MB",
			map[string]int64{"max_bytes": MaxDocumentBytes},
		)
	}

	baseName := strings.TrimSpace(filepath.Base(fileName))
	ext := strings.ToLower(filepath.Ext(baseName))
	expectedMIME, allowed := allowedDocumentExtensions[ext]
	if !allowed {
		return nil, domain.NewError(
			domain.ErrUnsupportedMediaType,
			"UNSUPPORTED_MEDIA_TYPE",
			"Only PDF, JPEG, and PNG documents are supported",
			map[string]string{"extension": ext},
		)
	}

	header := make([]byte, sniffHeaderBytes)
	n, err := io.ReadFull(r, header)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	header = header[:n]

	if len(header) == 0 {
		return nil, domain.NewError(domain.ErrValidation, "EMPTY_FILE", "Uploaded document cannot be empty", nil)
	}

	detectedMIME := detectMagicMIME(header)
	if detectedMIME == "" || detectedMIME != expectedMIME {
		return nil, domain.NewError(
			domain.ErrUnsupportedMediaType,
			"UNSUPPORTED_MEDIA_TYPE",
			"File content does not match an allowed PDF, JPEG, or PNG format",
			map[string]string{
				"expected_mime": expectedMIME,
				"detected_mime": detectedMIME,
			},
		)
	}

	combined := io.MultiReader(bytes.NewReader(header), r)
	return &ValidatedUpload{
		Reader: &boundedReader{
			r:         combined,
			remaining: MaxDocumentBytes,
		},
		MimeType:  detectedMIME,
		Extension: ext,
	}, nil
}

func detectMagicMIME(header []byte) string {
	if bytes.HasPrefix(header, []byte("%PDF-")) {
		return "application/pdf"
	}
	if bytes.HasPrefix(header, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		if http.DetectContentType(header) == "image/png" {
			return "image/png"
		}
		return ""
	}
	if len(header) >= 3 && header[0] == 0xff && header[1] == 0xd8 && header[2] == 0xff {
		if http.DetectContentType(header) == "image/jpeg" {
			return "image/jpeg"
		}
		return ""
	}
	return ""
}
