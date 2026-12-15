package storage

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"crowdline/backend/internal/domain"
)

// MaxDocumentBytes enforces the 10 MiB maximum size for legal documents (§4.2, §18.2).
const MaxDocumentBytes int64 = 10 << 20

// MaxMultipartRequestBytes bounds the total HTTP multipart request body for documents (10 MiB file + 1 MiB overhead).
const MaxMultipartRequestBytes int64 = MaxDocumentBytes + (1 << 20)

// MaxImageBytes enforces the 5 MiB maximum size for promotional event images (§4.2, §18.2).
const MaxImageBytes int64 = 5 << 20

// MaxImageMultipartRequestBytes bounds the total HTTP multipart request body for images (5 MiB file + 1 MiB overhead).
const MaxImageMultipartRequestBytes int64 = MaxImageBytes + (1 << 20)

// UnknownDeclaredSize indicates that the caller cannot determine the stream length ahead of reading.
const UnknownDeclaredSize int64 = -1

const sniffHeaderBytes = 512

var allowedDocumentExtensions = map[string]string{
	".pdf":  "application/pdf",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
}

var allowedImageExtensions = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
}

// ValidatedUpload wraps a verified upload stream alongside its canonical MIME type and extension.
type ValidatedUpload struct {
	Reader    io.Reader
	MimeType  string
	Extension string
}

type boundedReader struct {
	r               io.Reader
	remaining       int64
	maxBytes        int64
	tooLargeMessage string
}

func (b *boundedReader) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		var probe [1]byte
		n, err := b.r.Read(probe[:])
		if n > 0 {
			return 0, domain.NewError(
				domain.ErrPayloadTooLarge,
				"PAYLOAD_TOO_LARGE",
				b.tooLargeMessage,
				map[string]int64{"max_bytes": b.maxBytes},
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
// and magic-byte content signature for legal documents (PDF, JPEG, PNG).
func ValidateDocumentUpload(fileName string, declaredSize int64, r io.Reader) (*ValidatedUpload, error) {
	return validateUploadWithPolicy(
		fileName,
		declaredSize,
		r,
		MaxDocumentBytes,
		"Uploaded document cannot be empty",
		"Uploaded document exceeds the maximum allowed size of 10 MB",
		"Only PDF, JPEG, and PNG documents are supported",
		"File content does not match an allowed PDF, JPEG, or PNG format",
		allowedDocumentExtensions,
		detectMagicDocumentMIME,
	)
}

// ValidateImageUpload validates extension, declared size (1..5 MiB or UnknownDeclaredSize),
// and magic-byte content signature for promotional event images (JPEG, PNG, WEBP).
func ValidateImageUpload(fileName string, declaredSize int64, r io.Reader) (*ValidatedUpload, error) {
	return validateUploadWithPolicy(
		fileName,
		declaredSize,
		r,
		MaxImageBytes,
		"Uploaded image cannot be empty",
		"Uploaded image exceeds the maximum allowed size of 5 MB",
		"Only JPEG, PNG, and WEBP images are supported",
		"File content does not match an allowed JPEG, PNG, or WEBP image format",
		allowedImageExtensions,
		detectMagicImageMIME,
	)
}

func validateUploadWithPolicy(
	fileName string,
	declaredSize int64,
	r io.Reader,
	maxBytes int64,
	emptyMsg string,
	tooLargeMsg string,
	badExtMsg string,
	badMagicMsg string,
	allowedExts map[string]string,
	detector func([]byte) string,
) (*ValidatedUpload, error) {
	if r == nil {
		return nil, domain.NewError(domain.ErrValidation, "EMPTY_FILE", emptyMsg, nil)
	}

	if declaredSize < UnknownDeclaredSize {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_FILE_SIZE", "Declared file size cannot be negative", nil)
	}

	if declaredSize == 0 {
		return nil, domain.NewError(domain.ErrValidation, "EMPTY_FILE", emptyMsg, nil)
	}

	if declaredSize > maxBytes {
		return nil, domain.NewError(
			domain.ErrPayloadTooLarge,
			"PAYLOAD_TOO_LARGE",
			tooLargeMsg,
			map[string]int64{"max_bytes": maxBytes},
		)
	}

	baseName := strings.TrimSpace(filepath.Base(fileName))
	ext := strings.ToLower(filepath.Ext(baseName))
	expectedMIME, allowed := allowedExts[ext]
	if !allowed {
		return nil, domain.NewError(
			domain.ErrUnsupportedMediaType,
			"UNSUPPORTED_MEDIA_TYPE",
			badExtMsg,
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
		return nil, domain.NewError(domain.ErrValidation, "EMPTY_FILE", emptyMsg, nil)
	}

	detectedMIME := detector(header)
	if detectedMIME == "" || detectedMIME != expectedMIME {
		return nil, domain.NewError(
			domain.ErrUnsupportedMediaType,
			"UNSUPPORTED_MEDIA_TYPE",
			badMagicMsg,
			map[string]string{
				"expected_mime": expectedMIME,
				"detected_mime": fmt.Sprint(detectedMIME),
			},
		)
	}

	combined := io.MultiReader(bytes.NewReader(header), r)
	return &ValidatedUpload{
		Reader: &boundedReader{
			r:               combined,
			remaining:       maxBytes,
			maxBytes:        maxBytes,
			tooLargeMessage: tooLargeMsg,
		},
		MimeType:  detectedMIME,
		Extension: ext,
	}, nil
}

func detectMagicDocumentMIME(header []byte) string {
	if bytes.HasPrefix(header, []byte("%PDF-")) {
		return "application/pdf"
	}
	return detectPNGOrJPEG(header)
}

func detectMagicImageMIME(header []byte) string {
	if len(header) >= 12 &&
		bytes.Equal(header[0:4], []byte("RIFF")) &&
		bytes.Equal(header[8:12], []byte("WEBP")) {
		return "image/webp"
	}
	return detectPNGOrJPEG(header)
}

func detectPNGOrJPEG(header []byte) string {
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
