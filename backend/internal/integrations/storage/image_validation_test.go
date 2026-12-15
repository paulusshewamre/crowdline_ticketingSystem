package storage

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
)

func TestValidateImageUpload(t *testing.T) {
	t.Parallel()

	pngHeader := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	jpegHeader := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	webpHeader := []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}

	t.Run("accepts valid PNG, JPEG, and WEBP images", func(t *testing.T) {
		cases := []struct {
			name     string
			data     []byte
			wantMIME string
			wantExt  string
		}{
			{"banner.png", pngHeader, "image/png", ".png"},
			{"poster.JPG", jpegHeader, "image/jpeg", ".jpg"},
			{"stage.webp", webpHeader, "image/webp", ".webp"},
		}

		for _, tc := range cases {
			validated, err := ValidateImageUpload(tc.name, int64(len(tc.data)), bytes.NewReader(tc.data))
			require.NoError(t, err)
			require.Equal(t, tc.wantMIME, validated.MimeType)
			require.Equal(t, tc.wantExt, validated.Extension)

			readBack, err := io.ReadAll(validated.Reader)
			require.NoError(t, err)
			require.Equal(t, tc.data, readBack)
		}
	})

	t.Run("rejects PDF or spoofed payloads with 415 Unsupported Media Type", func(t *testing.T) {
		pdfData := []byte("%PDF-1.7\n1 0 obj<<>>endobj\n")
		_, err := ValidateImageUpload("document.pdf", int64(len(pdfData)), bytes.NewReader(pdfData))
		require.ErrorIs(t, err, domain.ErrUnsupportedMediaType)

		_, err = ValidateImageUpload("spoofed.webp", int64(len(pdfData)), bytes.NewReader(pdfData))
		require.ErrorIs(t, err, domain.ErrUnsupportedMediaType)
	})

	t.Run("rejects empty or >5 MiB image uploads", func(t *testing.T) {
		_, err := ValidateImageUpload("empty.png", 0, bytes.NewReader(nil))
		require.ErrorIs(t, err, domain.ErrValidation)

		_, err = ValidateImageUpload("huge.png", MaxImageBytes+1, bytes.NewReader(pngHeader))
		require.ErrorIs(t, err, domain.ErrPayloadTooLarge)

		oversizedStream := io.MultiReader(bytes.NewReader(webpHeader), bytes.NewReader(make([]byte, MaxImageBytes)))
		validated, err := ValidateImageUpload("stream-huge.webp", UnknownDeclaredSize, oversizedStream)
		require.NoError(t, err)
		_, err = io.ReadAll(validated.Reader)
		require.ErrorIs(t, err, domain.ErrPayloadTooLarge)
	})
}
