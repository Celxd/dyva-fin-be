package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"dyva-fin-be/internal/auth"
	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type mockUserRepo struct {
	createFunc     func(ctx context.Context, user domain.User) (domain.User, error)
	getByIDFunc    func(ctx context.Context, id uuid.UUID) (domain.User, error)
	getByEmailFunc func(ctx context.Context, email string) (domain.User, error)
}

func (m *mockUserRepo) Create(ctx context.Context, user domain.User) (domain.User, error) {
	return m.createFunc(ctx, user)
}

func (m *mockUserRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return m.getByIDFunc(ctx, id)
}

func (m *mockUserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	return m.getByEmailFunc(ctx, email)
}

func newTestTokenManager() auth.TokenManager {
	return auth.NewJWTManager(config.JWTConfig{
		Secret:         "unit-test-jwt-secret",
		Issuer:         "dyva-fin-be",
		AccessTokenTTL: time.Hour,
	})
}

func TestAuthService_Register_Success(t *testing.T) {
	var savedUser domain.User
	repo := &mockUserRepo{
		createFunc: func(ctx context.Context, user domain.User) (domain.User, error) {
			savedUser = user
			user.ID = uuid.New()
			return user, nil
		},
	}

	svc := NewAuthService(repo, newTestTokenManager())
	res, err := svc.Register(context.Background(), domain.RegisterInput{
		Name:     "  Alice  ",
		Email:    " Alice@Example.COM ",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if res.AccessToken == "" || res.TokenType != "Bearer" || res.ExpiresIn != 3600 {
		t.Errorf("unexpected auth result: %+v", res)
	}
	if savedUser.Email != "alice@example.com" || savedUser.Name != "Alice" || savedUser.Role != "user" {
		t.Errorf("unexpected normalized user: %+v", savedUser)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(savedUser.PasswordHash), []byte("password123")); err != nil {
		t.Errorf("expected bcrypt hash to match password: %v", err)
	}
}

func TestAuthService_Register_Conflict(t *testing.T) {
	repo := &mockUserRepo{
		createFunc: func(ctx context.Context, user domain.User) (domain.User, error) {
			return domain.User{}, domain.ErrConflict
		},
	}

	svc := NewAuthService(repo, newTestTokenManager())
	_, err := svc.Register(context.Background(), domain.RegisterInput{
		Name:     "Alice",
		Email:    "alice@example.com",
		Password: "password123",
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}

func TestAuthService_Login_Success(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	userID := uuid.New()
	repo := &mockUserRepo{
		getByEmailFunc: func(ctx context.Context, email string) (domain.User, error) {
			if email != "alice@example.com" {
				return domain.User{}, domain.ErrNotFound
			}
			return domain.User{
				ID:           userID,
				Name:         "Alice",
				Email:        email,
				PasswordHash: string(hash),
				Role:         "user",
			}, nil
		},
	}

	svc := NewAuthService(repo, newTestTokenManager())
	res, err := svc.Login(context.Background(), domain.LoginInput{
		Email:    "ALICE@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if res.AccessToken == "" || res.User.ID != userID || res.User.PasswordHash != "" {
		t.Errorf("unexpected login result: %+v", res)
	}
}

func TestAuthService_Login_InvalidCredentials(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	repo := &mockUserRepo{
		getByEmailFunc: func(ctx context.Context, email string) (domain.User, error) {
			if email == "missing@example.com" {
				return domain.User{}, domain.ErrNotFound
			}
			return domain.User{
				ID:           uuid.New(),
				Email:        email,
				PasswordHash: string(hash),
			}, nil
		},
	}

	svc := NewAuthService(repo, newTestTokenManager())

	if _, err := svc.Login(context.Background(), domain.LoginInput{Email: "missing@example.com", Password: "password123"}); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for unknown email, got %v", err)
	}
	if _, err := svc.Login(context.Background(), domain.LoginInput{Email: "alice@example.com", Password: "wrong"}); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for wrong password, got %v", err)
	}
}

func TestAuthService_Logout(t *testing.T) {
	svc := NewAuthService(&mockUserRepo{}, newTestTokenManager())
	if err := svc.Logout(context.Background(), uuid.New()); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}
