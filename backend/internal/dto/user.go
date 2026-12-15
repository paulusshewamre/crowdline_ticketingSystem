package dto

import (
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

// UserResponse is the public/authenticated representation of a user (§15.1).
// Sensitive fields such as password_hash are strictly excluded.
type UserResponse struct {
	ID        uuid.UUID       `json:"id"`
	FullName  string          `json:"full_name"`
	Email     string          `json:"email"`
	Phone     *string         `json:"phone"`
	Role      models.UserRole `json:"role"`
	IsActive  bool            `json:"is_active"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// ToUserResponse converts a domain User model into a client-safe UserResponse DTO.
func ToUserResponse(u *models.User) UserResponse {
	if u == nil {
		return UserResponse{}
	}
	return UserResponse{
		ID:        u.ID,
		FullName:  u.FullName,
		Email:     u.Email,
		Phone:     u.Phone,
		Role:      u.Role,
		IsActive:  u.IsActive,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

// AdminUsersQuery represents query parameters for GET /api/v1/admin/users (§15.1).
type AdminUsersQuery struct {
	Role     string `form:"role"`
	IsActive string `form:"is_active"`
	Query    string `form:"q"`
	Page     int    `form:"page"`
	Limit    int    `form:"limit"`
}

// UpdateUserStatusRequest represents the payload for PATCH /api/v1/admin/users/:id/status (§15.1).
// Uses *bool so explicit false passes validator "required".
type UpdateUserStatusRequest struct {
	IsActive *bool `json:"is_active" binding:"required"`
}
