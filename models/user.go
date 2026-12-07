package models

import (
	"context"
	"time"

	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
)

type User struct {
	ID              uuid.UUID        `json:"id"`
	Name            string           `json:"name"`
	Email           string           `json:"email"`
	EmailVerifiedAt *time.Time       `json:"email_verified_at"`
	Password        *string          `json:"-"`
	RememberToken   *string          `json:"-"`
	Role            string           `json:"role" db:",default"`
	Provider        *social.Provider `json:"provider"`
	ProviderID      *string          `json:"-"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

func (u *User) IsAdmin() bool {
	return u != nil && u.Role == "admin"
}
