package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// RequestLogger logs structured HTTP access metadata using slog without
// recording sensitive headers, cookies, query tokens, or request bodies.
func RequestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		c.Next()

		if logger == nil {
			return
		}

		latency := time.Since(start)
		attrs := []any{
			"request_id", c.GetString("request_id"),
			"method", method,
			"path", path,
			"status", c.Writer.Status(),
			"latency_ms", latency.Milliseconds(),
			"duration", latency.String(),
			"client_ip", c.ClientIP(),
		}

		if uid, ok := GetAuthUserID(c); ok {
			attrs = append(attrs, "user_id", uid.String())
		} else if userID, exists := c.Get("user_id"); exists {
			attrs = append(attrs, "user_id", userID)
		}

		status := c.Writer.Status()
		switch {
		case status >= 500:
			logger.Error("HTTP request completed", attrs...)
		case status >= 400:
			logger.Warn("HTTP request completed", attrs...)
		default:
			logger.Info("HTTP request completed", attrs...)
		}
	}
}
