package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

type stubOrganizerRepo struct {
	profiles map[uuid.UUID]models.OrganizerProfile
}

func (r *stubOrganizerRepo) CreateProfile(_ context.Context, _ *models.OrganizerProfile) error {
	return nil
}

func (r *stubOrganizerRepo) GetByUserID(_ context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	p, ok := r.profiles[userID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := p
	return &cp, nil
}

func (r *stubOrganizerRepo) GetByUserIDForUpdate(ctx context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	return r.GetByUserID(ctx, userID)
}

func (r *stubOrganizerRepo) GetByID(_ context.Context, _ uuid.UUID) (*models.OrganizerProfile, error) {
	return nil, domain.ErrNotFound
}

func (r *stubOrganizerRepo) GetByIDForUpdate(_ context.Context, _ uuid.UUID) (*models.OrganizerProfile, error) {
	return nil, domain.ErrNotFound
}

func (r *stubOrganizerRepo) GetAdminDetailByID(_ context.Context, _ uuid.UUID) (*repositories.OrganizerListRecord, error) {
	return nil, domain.ErrNotFound
}

func (r *stubOrganizerRepo) UpdateProfile(_ context.Context, p *models.OrganizerProfile) (*models.OrganizerProfile, error) {
	return p, nil
}

func (r *stubOrganizerRepo) UpdateApprovalStatus(_ context.Context, _ uuid.UUID, _ models.ApprovalStatus, _ *string, _ uuid.UUID, _ time.Time) (*models.OrganizerProfile, error) {
	return nil, domain.ErrNotFound
}

func (r *stubOrganizerRepo) List(_ context.Context, _ repositories.OrganizerListFilter) ([]repositories.OrganizerListRecord, int64, error) {
	return nil, 0, nil
}

func TestRequireApprovedOrganizer(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	missingUserID := uuid.New()
	pendingUserID := uuid.New()
	rejectedUserID := uuid.New()
	approvedUserID := uuid.New()

	repo := &stubOrganizerRepo{
		profiles: map[uuid.UUID]models.OrganizerProfile{
			pendingUserID:  {ID: uuid.New(), UserID: pendingUserID, ApprovalStatus: models.ApprovalStatusPending},
			rejectedUserID: {ID: uuid.New(), UserID: rejectedUserID, ApprovalStatus: models.ApprovalStatusRejected},
			approvedUserID: {ID: uuid.New(), UserID: approvedUserID, ApprovalStatus: models.ApprovalStatusApproved},
		},
	}

	buildRouter := func(injectID *uuid.UUID) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			if injectID != nil {
				c.Set(ContextKeyUserID, *injectID)
			}
			c.Next()
		})
		r.GET("/events", RequireApprovedOrganizer(repo), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})
		return r
	}

	t.Run("rejects unauthenticated context with 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		buildRouter(nil).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events", nil))
		require.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("blocks missing, PENDING, and REJECTED profiles with 403 ORGANIZER_NOT_APPROVED", func(t *testing.T) {
		for _, uid := range []uuid.UUID{missingUserID, pendingUserID, rejectedUserID} {
			u := uid
			w := httptest.NewRecorder()
			buildRouter(&u).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events", nil))
			require.Equal(t, http.StatusForbidden, w.Code)

			var errEnv dto.ErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &errEnv))
			require.Equal(t, "ORGANIZER_NOT_APPROVED", errEnv.Error.Code)
		}
	})

	t.Run("allows APPROVED organizer profile", func(t *testing.T) {
		u := approvedUserID
		w := httptest.NewRecorder()
		buildRouter(&u).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events", nil))
		require.Equal(t, http.StatusOK, w.Code)
	})
}
