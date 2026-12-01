package service

import (
	"context"
	"errors"
	"testing"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type mockTransactionRepo struct {
	getByIDFunc      func(ctx context.Context, id uuid.UUID) (domain.Transaction, error)
	getByProjectFunc func(ctx context.Context, projectID uuid.UUID) ([]domain.Transaction, error)
}

func (m *mockTransactionRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
	return m.getByIDFunc(ctx, id)
}

func (m *mockTransactionRepo) GetByProject(ctx context.Context, projectID uuid.UUID) ([]domain.Transaction, error) {
	return m.getByProjectFunc(ctx, projectID)
}

func TestTransactionService_GetTransactionDetail(t *testing.T) {
	transactionID := uuid.New()
	expected := domain.Transaction{
		TransactionID: transactionID,
		Direction:      "out",
		Amount:         2500,
	}
	repo := &mockTransactionRepo{
		getByIDFunc: func(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
			if id != transactionID {
				t.Fatalf("expected transaction ID %s, got %s", transactionID, id)
			}
			return expected, nil
		},
	}

	svc := NewTransactionService(repo)
	actual, err := svc.GetTransactionDetail(context.Background(), transactionID)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if actual != expected {
		t.Fatalf("expected transaction %+v, got %+v", expected, actual)
	}
}

func TestTransactionService_GetTransactionDetail_PassesRepositoryError(t *testing.T) {
	repoErr := errors.New("database unavailable")
	repo := &mockTransactionRepo{
		getByIDFunc: func(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
			return domain.Transaction{}, repoErr
		},
	}

	svc := NewTransactionService(repo)
	_, err := svc.GetTransactionDetail(context.Background(), uuid.New())
	if !errors.Is(err, repoErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestTransactionService_GetTransactionByProject(t *testing.T) {
	projectID := uuid.New()
	expected := []domain.Transaction{
		{TransactionID: uuid.New(), ProjectID: projectID, Amount: 1000},
		{TransactionID: uuid.New(), ProjectID: projectID, Amount: 2000},
	}
	repo := &mockTransactionRepo{
		getByProjectFunc: func(ctx context.Context, id uuid.UUID) ([]domain.Transaction, error) {
			if id != projectID {
				t.Fatalf("expected project ID %s, got %s", projectID, id)
			}
			return expected, nil
		},
	}

	svc := NewTransactionService(repo)
	actual, err := svc.GetTransactionByProject(context.Background(), projectID)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(actual) != len(expected) {
		t.Fatalf("expected %d transactions, got %d", len(expected), len(actual))
	}
	for i := range expected {
		if actual[i] != expected[i] {
			t.Errorf("expected transaction %d %+v, got %+v", i, expected[i], actual[i])
		}
	}
}

func TestTransactionService_GetTransactionByProject_PassesRepositoryError(t *testing.T) {
	repoErr := errors.New("database unavailable")
	repo := &mockTransactionRepo{
		getByProjectFunc: func(ctx context.Context, projectID uuid.UUID) ([]domain.Transaction, error) {
			return nil, repoErr
		},
	}

	svc := NewTransactionService(repo)
	_, err := svc.GetTransactionByProject(context.Background(), uuid.New())
	if !errors.Is(err, repoErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}
