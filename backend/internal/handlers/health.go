package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func HealthCheck(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil {
			RespondError(
				c,
				http.StatusServiceUnavailable,
				"DATABASE_UNAVAILABLE",
				"Database is unavailable",
				nil,
			)
			return
		}

		ctx, cancel := context.WithTimeout(
			c.Request.Context(),
			2*time.Second,
		)
		defer cancel()

		if err := sqlDB.PingContext(ctx); err != nil {
			RespondError(
				c,
				http.StatusServiceUnavailable,
				"DATABASE_UNAVAILABLE",
				"Database is unavailable",
				nil,
			)
			return
		}

		RespondSuccess(
			c,
			http.StatusOK,
			gin.H{"status": "ok"},
		)
	}
}
