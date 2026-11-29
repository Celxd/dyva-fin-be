package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"dyva-fin-be/internal/auth"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const defaultUserRole = "user"

type authService struct {
	repo         domain.UserRepository
	tokenManager auth.TokenManager
}

// NewAuthService constructs a domain.AuthService using the given user repository and JWT manager.
func NewAuthService(repo domain.UserRepository, tokenManager auth.TokenManager) domain.AuthService {
	return &authService{
		repo:         repo,
		tokenManager: tokenManager,
	}
}

func (s *authService) Register(ctx context.Context, input domain.RegisterInput) (domain.AuthResult, error) {
	email := normalizeEmail(input.Email)
	name := strings.TrimSpace(input.Name)

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return domain.AuthResult{}, fmt.Errorf("hash password: %w", err)
	}

	user, err := s.repo.Create(ctx, domain.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hash),
		Role:         defaultUserRole,
	})
	if err != nil {
		return domain.AuthResult{}, err
	}

	return s.buildAuthResult(user)
}

func (s *authService) Login(ctx context.Context, input domain.LoginInput) (domain.AuthResult, error) {
	email := normalizeEmail(input.Email)

	user, err := s.repo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.AuthResult{}, domain.ErrInvalidCredentials
		}
		return domain.AuthResult{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		return domain.AuthResult{}, domain.ErrInvalidCredentials
	}

	user.PasswordHash = ""
	return s.buildAuthResult(user)
}

func (s *authService) Logout(_ context.Context, _ uuid.UUID) error {
	// Stateless JWT logout: the client discards the bearer token.
	return nil
}

func (s *authService) buildAuthResult(user domain.User) (domain.AuthResult, error) {
	token, expiresIn, err := s.tokenManager.GenerateToken(user)
	if err != nil {
		return domain.AuthResult{}, fmt.Errorf("generate access token: %w", err)
	}

	return domain.AuthResult{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   expiresIn,
		User:        user,
	}, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
