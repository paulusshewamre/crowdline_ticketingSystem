package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type healthData struct {
	Status string `json:"status" example:"ok"`
}

type healthSuccessResponse struct {
	Data healthData `json:"data"`
}

type healthErrorBody struct {
	Code    string `json:"code" example:"DATABASE_UNAVAILABLE"`
	Message string `json:"message" example:"Database is unavailable"`
	Details any    `json:"details,omitempty"`
}

type healthErrorResponse struct {
	Error     healthErrorBody `json:"error"`
	RequestID string          `json:"request_id,omitempty"`
}

// HealthCheck godoc
// @Summary Check API health
// @Description Checks whether the API can communicate with its database.
// @Tags Health
// @Produce json
// @Success 200 {object} healthSuccessResponse "API and database are healthy"
// @Failure 503 {object} healthErrorResponse "Database is unavailable"
// @Router /health [get]
func HealthCheck(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if db == nil {
			RespondError(
				c,
				http.StatusServiceUnavailable,
				"DATABASE_UNAVAILABLE",
				"Database is unavailable",
				nil,
			)
			return
		}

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
