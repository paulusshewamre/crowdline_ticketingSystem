package dto

import (
	"crowdline/backend/internal/models"
)

// RegisterRequest represents the payload for POST /api/v1/auth/register (§15.1).
type RegisterRequest struct {
	FullName string          `json:"full_name" binding:"required,min=2,max=150"`
	Email    string          `json:"email" binding:"required,email,max=255"`
	Password string          `json:"password" binding:"required"`
	Phone    *string         `json:"phone" binding:"omitempty,max=30"`
	Role     models.UserRole `json:"role" binding:"required"`
}

// LoginRequest represents the payload for POST /api/v1/auth/login (§15.1).
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email,max=255"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse is the JSON data payload returned by POST /api/v1/auth/login (§15.1).
type LoginResponse struct {
	AccessToken string       `json:"access_token"`
	User        UserResponse `json:"user"`
}

// RefreshResponse is the JSON data payload returned by POST /api/v1/auth/refresh (§15.1).
type RefreshResponse struct {
	AccessToken string `json:"access_token"`
}

// UpdateMeRequest represents the payload for PATCH /api/v1/auth/me (§15.1).
type UpdateMeRequest struct {
	FullName        *string `json:"full_name" binding:"omitempty,min=2,max=150"`
	Phone           *string `json:"phone" binding:"omitempty,max=30"`
	CurrentPassword *string `json:"current_password" binding:"omitempty"`
	NewPassword     *string `json:"new_password" binding:"omitempty"`
}

// AuthSessionResult carries the login JSON payload plus the raw refresh token
// for the HTTP handler to place in an HttpOnly cookie (never serialized as JSON).
type AuthSessionResult struct {
	Response        LoginResponse `json:"-"`
	RawRefreshToken string        `json:"-"`
}

// RefreshSessionResult carries the rotated access token plus the new raw refresh token
// for the HTTP handler to rotate the HttpOnly cookie (never serialized as JSON).
type RefreshSessionResult struct {
	Response        RefreshResponse `json:"-"`
	RawRefreshToken string          `json:"-"`
}
