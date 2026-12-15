package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

type stubUserRepo struct {
	mu    sync.RWMutex
	users map[uuid.UUID]models.User
}

func newStubUserRepo(users ...models.User) *stubUserRepo {
	m := make(map[uuid.UUID]models.User, len(users))
	for _, u := range users {
		m[u.ID] = u
	}
	return &stubUserRepo{users: m}
}

func (r *stubUserRepo) Create(_ context.Context, user *models.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users[user.ID] = *user
	return nil
}

func (r *stubUserRepo) GetByID(_ context.Context, id uuid.UUID) (*models.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &u, nil
}

func (r *stubUserRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return r.GetByID(ctx, id)
}

func (r *stubUserRepo) GetByEmail(_ context.Context, email string) (*models.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, u := range r.users {
		if u.Email == email {
			cp := u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *stubUserRepo) UpdateProfile(_ context.Context, id uuid.UUID, fullName string, phone *string) (*models.User, error) {
	return r.GetByID(context.Background(), id)
}

func (r *stubUserRepo) UpdatePasswordAndBumpTokenVersion(_ context.Context, id uuid.UUID, passwordHash string) (*models.User, error) {
	return r.GetByID(context.Background(), id)
}

func (r *stubUserRepo) UpdateStatus(_ context.Context, id uuid.UUID, isActive bool, bumpTokenVersion bool) (*models.User, error) {
	return r.GetByID(context.Background(), id)
}

func (r *stubUserRepo) List(_ context.Context, _ repositories.UserListFilter) ([]models.User, int64, error) {
	return nil, 0, nil
}

func TestJWTAuthAndRequireRole(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	jwtMgr, err := utils.NewJWTManager("0123456789abcdef0123456789abcdef", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}

	adminUser := models.User{
		ID:           uuid.New(),
		Email:        "admin@crowdline.et",
		Role:         models.RoleAdmin,
		IsActive:     true,
		TokenVersion: 1,
	}
	customerUser := models.User{
		ID:           uuid.New(),
		Email:        "cust@crowdline.et",
		Role:         models.RoleCustomer,
		IsActive:     true,
		TokenVersion: 2,
	}
	deactivatedUser := models.User{
		ID:           uuid.New(),
		Email:        "inactive@crowdline.et",
		Role:         models.RoleOrganizer,
		IsActive:     false,
		TokenVersion: 1,
	}

	repo := newStubUserRepo(adminUser, customerUser, deactivatedUser)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("request_id", "req-auth-mw")
		c.Next()
	})

	protected := r.Group("/api/v1")
	protected.Use(JWTAuth(jwtMgr, repo))
	protected.GET("/me", func(c *gin.Context) {
		uid, _ := GetAuthUserID(c)
		role, _ := GetAuthUserRole(c)
		tv, _ := GetAuthTokenVersion(c)
		c.JSON(http.StatusOK, gin.H{
			"user_id":       uid.String(),
			"role":          role,
			"token_version": tv,
		})
	})
	protected.GET("/admin/users", RequireRole(models.RoleAdmin), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	adminToken, err := jwtMgr.GenerateAccessToken(adminUser.ID, adminUser.Role, 1)
	if err != nil {
		t.Fatalf("sign admin token: %v", err)
	}
	staleCustomerToken, err := jwtMgr.GenerateAccessToken(customerUser.ID, customerUser.Role, 1)
	if err != nil {
		t.Fatalf("sign stale customer token: %v", err)
	}
	validCustomerToken, err := jwtMgr.GenerateAccessToken(customerUser.ID, customerUser.Role, 2)
	if err != nil {
		t.Fatalf("sign valid customer token: %v", err)
	}
	deactivatedToken, err := jwtMgr.GenerateAccessToken(deactivatedUser.ID, deactivatedUser.Role, 1)
	if err != nil {
		t.Fatalf("sign deactivated token: %v", err)
	}
	deletedUserToken, err := jwtMgr.GenerateAccessToken(uuid.New(), models.RoleCustomer, 1)
	if err != nil {
		t.Fatalf("sign deleted user token: %v", err)
	}

	doGet := func(path, authHeader string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if authHeader != "" {
			req.Header.Set("Authorization", authHeader)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	t.Run("rejects missing and malformed Authorization headers with 401", func(t *testing.T) {
		t.Parallel()
		for _, hdr := range []string{"", "Basic abc123", "Bearer ", "Bearer invalid.jwt.token"} {
			w := doGet("/api/v1/me", hdr)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("header %q expected 401, got %d", hdr, w.Code)
			}
		}
	})

	t.Run("rejects mismatched token_version immediately with 401 TOKEN_REVOKED", func(t *testing.T) {
		t.Parallel()
		w := doGet("/api/v1/me", "Bearer "+staleCustomerToken)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for stale token_version, got %d", w.Code)
		}
		var errResp dto.ErrorResponse
		if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
			t.Fatalf("unmarshal 401 body: %v", err)
		}
		if errResp.Error.Code != "TOKEN_REVOKED" || errResp.RequestID != "req-auth-mw" {
			t.Fatalf("unexpected error envelope: %+v", errResp)
		}
	})

	t.Run("rejects deactivated account with 403 ACCOUNT_DEACTIVATED", func(t *testing.T) {
		t.Parallel()
		w := doGet("/api/v1/me", "Bearer "+deactivatedToken)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for deactivated account, got %d", w.Code)
		}
		var errResp dto.ErrorResponse
		if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
			t.Fatalf("unmarshal 403 body: %v", err)
		}
		if errResp.Error.Code != "ACCOUNT_DEACTIVATED" {
			t.Fatalf("unexpected error envelope: %+v", errResp)
		}
	})

	t.Run("rejects deleted user with 401", func(t *testing.T) {
		t.Parallel()
		w := doGet("/api/v1/me", "Bearer "+deletedUserToken)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for deleted user, got %d", w.Code)
		}
	})

	t.Run("enforces RequireRole on admin routes", func(t *testing.T) {
		t.Parallel()
		wCust := doGet("/api/v1/admin/users", "Bearer "+validCustomerToken)
		if wCust.Code != http.StatusForbidden {
			t.Fatalf("expected 403 when CUSTOMER accesses admin route, got %d", wCust.Code)
		}

		wAdmin := doGet("/api/v1/admin/users", "Bearer "+adminToken)
		if wAdmin.Code != http.StatusOK {
			t.Fatalf("expected 200 when ADMIN accesses admin route, got %d", wAdmin.Code)
		}
	})
}

func TestOptionalJWTAuth(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	jwtMgr, err := utils.NewJWTManager("0123456789abcdef0123456789abcdef", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}

	user := models.User{
		ID:           uuid.New(),
		Email:        "opt@crowdline.et",
		Role:         models.RoleCustomer,
		IsActive:     true,
		TokenVersion: 1,
	}
	repo := newStubUserRepo(user)

	r := gin.New()
	r.POST("/logout", OptionalJWTAuth(jwtMgr, repo), func(c *gin.Context) {
		uid, ok := GetAuthUserID(c)
		c.JSON(http.StatusOK, gin.H{"authenticated": ok, "user_id": uid.String()})
	})

	// Missing header -> proceeds unauthenticated
	reqAnon := httptest.NewRequest(http.MethodPost, "/logout", nil)
	wAnon := httptest.NewRecorder()
	r.ServeHTTP(wAnon, reqAnon)
	if wAnon.Code != http.StatusOK {
		t.Fatalf("expected 200 for anonymous logout, got %d", wAnon.Code)
	}

	// Valid header -> proceeds with user_id populated
	tok, _ := jwtMgr.GenerateAccessToken(user.ID, user.Role, 1)
	reqAuth := httptest.NewRequest(http.MethodPost, "/logout", nil)
	reqAuth.Header.Set("Authorization", "Bearer "+tok)
	wAuth := httptest.NewRecorder()
	r.ServeHTTP(wAuth, reqAuth)
	if wAuth.Code != http.StatusOK {
		t.Fatalf("expected 200 for authenticated logout, got %d", wAuth.Code)
	}
}
