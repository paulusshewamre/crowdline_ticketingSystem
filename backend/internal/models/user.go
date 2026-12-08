package models

import (
	"time"

	"github.com/google/uuid"
)

type UserRole string

const (
	RoleAdmin     UserRole = "ADMIN"
	RoleOrganizer UserRole = "ORGANIZER"
	RoleCustomer  UserRole = "CUSTOMER"
)

func (r UserRole) IsValid() bool {
	switch r {
	case RoleAdmin, RoleOrganizer, RoleCustomer:
		return true
	default:
		return false
	}
}

func (r UserRole) IsSelfRegistrable() bool {
	return r == RoleCustomer || r == RoleOrganizer
}

// User maps to the `users` table in migration 000001_initial_schema.
type User struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	FullName     string    `gorm:"type:varchar(150);not null"`
	Email        string    `gorm:"type:varchar(255);not null"`
	PasswordHash string    `gorm:"type:text;not null" json:"-"`
	Phone        *string   `gorm:"type:varchar(30)"`
	Role         UserRole  `gorm:"type:varchar(20);not null"`
	IsActive     bool      `gorm:"not null"`
	TokenVersion int       `gorm:"not null;default:1"`
	CreatedAt    time.Time `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt    time.Time `gorm:"type:timestamptz;not null;default:now()"`
}

func (User) TableName() string {
	return "users"
}
