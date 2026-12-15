package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"crowdline/backend/internal/dto"
)

// DefaultMaxRequestBodyBytes caps incoming HTTP request bodies at 12 MiB at
// the global router level (accommodating 10 MiB legal document uploads plus
// multipart framing while preventing memory-exhaustion DoS). JSON route groups
// may apply tighter per-route limits.
const DefaultMaxRequestBodyBytes int64 = 12 << 20

// MaxBodySize enforces an upper bound on request body size using
// http.MaxBytesReader and rejects requests whose declared Content-Length
// exceeds maxBytes with 413 Payload Too Large.
func MaxBodySize(maxBytes int64) gin.HandlerFunc {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxRequestBodyBytes
	}

	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, dto.ErrorResponse{
				Error: dto.ErrorBody{
					Code:    "PAYLOAD_TOO_LARGE",
					Message: "Request body exceeds the maximum allowed size",
				},
				RequestID: c.GetString("request_id"),
			})
			return
		}

		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}

		c.Next()
	}
}
