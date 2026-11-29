package domain

import (
	"context"

	"github.com/google/uuid"
)

// RegisterInput holds the data required to register a new user.
type RegisterInput struct {
	Name     string
	Email    string
	Password string
}

// LoginInput holds the credentials required to authenticate a user.
type LoginInput struct {
	Email    string
	Password string
}

// AuthResult contains the issued JWT and authenticated user profile.
type AuthResult struct {
	AccessToken string
	TokenType   string
	ExpiresIn   int64
	User        User
}

// AuthService defines authentication operations.
type AuthService interface {
	Register(ctx context.Context, input RegisterInput) (AuthResult, error)
	Login(ctx context.Context, input LoginInput) (AuthResult, error)
	Logout(ctx context.Context, userID uuid.UUID) error
}
