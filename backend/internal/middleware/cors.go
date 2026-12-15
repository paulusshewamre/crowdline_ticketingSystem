package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/utils"
)

// CORS enforces an explicit origin allowlist with credential support (§9.4, §16).
func CORS(allowedOrigins []string) gin.HandlerFunc {
	allowMap := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		if normalized, ok := utils.NormalizeOrigin(origin); ok {
			allowMap[normalized] = struct{}{}
		}
	}

	return func(c *gin.Context) {
		c.Header("Vary", "Origin")

		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if origin == "" {
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
			c.Next()
			return
		}

		normalizedOrigin, ok := utils.NormalizeOrigin(origin)
		allowed := false
		if ok {
			_, allowed = allowMap[normalizedOrigin]
		}
		if !allowed {
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatusJSON(http.StatusForbidden, dto.ErrorResponse{
					Error: dto.ErrorBody{
						Code:    "CORS_ORIGIN_FORBIDDEN",
						Message: "Origin is not permitted by CORS policy",
					},
					RequestID: c.GetString("request_id"),
				})
				return
			}
			c.Next()
			return
		}

		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
		c.Header("Access-Control-Expose-Headers", "X-Request-ID, Retry-After")
		c.Header("Access-Control-Max-Age", "600")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
