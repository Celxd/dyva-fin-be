package service

import (
	"context"
	"errors"
	"testing"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

func TestUserServiceGetUserProfile(t *testing.T) {
	userID := uuid.New()
	expected := domain.User{ID: userID, Name: "Alice", Email: "alice@example.com"}
	repo := &mockUserRepo{
		getByIDFunc: func(_ context.Context, id uuid.UUID) (domain.User, error) {
			if id != userID {
				t.Fatalf("expected user ID %s, got %s", userID, id)
			}
			return expected, nil
		},
	}

	user, err := NewUserService(repo).GetUserProfile(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetUserProfile returned an error: %v", err)
	}
	if user != expected {
		t.Fatalf("expected user %+v, got %+v", expected, user)
	}
}

func TestUserServiceGetUserProfilePassesRepositoryError(t *testing.T) {
	repoErr := errors.New("database unavailable")
	repo := &mockUserRepo{
		getByIDFunc: func(context.Context, uuid.UUID) (domain.User, error) {
			return domain.User{}, repoErr
		},
	}

	_, err := NewUserService(repo).GetUserProfile(context.Background(), uuid.New())
	if !errors.Is(err, repoErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}
