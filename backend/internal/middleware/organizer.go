package middleware

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

// RequireApprovedOrganizer enforces BR-01 by verifying that the authenticated ORGANIZER
// has an existing organizer profile with ApprovalStatus == APPROVED.
func RequireApprovedOrganizer(organizerRepo repositories.OrganizerRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := GetAuthUserID(c)
		if !ok {
			abortWithAuthError(c, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "Authentication required")
			return
		}

		profile, err := organizerRepo.GetByUserID(c.Request.Context(), userID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				abortWithAuthError(
					c,
					http.StatusForbidden,
					"ORGANIZER_NOT_APPROVED",
					"You must complete and receive approval for your organizer profile before managing events",
				)
				return
			}
			abortWithAuthError(c, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "An unexpected internal error occurred")
			return
		}

		if profile.ApprovalStatus != models.ApprovalStatusApproved {
			abortWithAuthError(
				c,
				http.StatusForbidden,
				"ORGANIZER_NOT_APPROVED",
				"Your organizer profile must be approved before creating or managing events",
			)
			return
		}

		c.Next()
	}
}
