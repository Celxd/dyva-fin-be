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
	getByProjectFunc func(ctx context.Context, projectID int32) ([]domain.Transaction, error)
	createFunc       func(ctx context.Context, input domain.CreateTransactionInput) (domain.Transaction, error)
	updateFunc       func(ctx context.Context, id uuid.UUID, input domain.UpdateTransactionInput) (domain.Transaction, error)
	deleteFunc       func(ctx context.Context, id uuid.UUID) error
}

func (m *mockTransactionRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
	return m.getByIDFunc(ctx, id)
}

func (m *mockTransactionRepo) GetByProject(ctx context.Context, projectID int32) ([]domain.Transaction, error) {
	return m.getByProjectFunc(ctx, projectID)
}

func (m *mockTransactionRepo) Create(ctx context.Context, input domain.CreateTransactionInput) (domain.Transaction, error) {
	return m.createFunc(ctx, input)
}

func (m *mockTransactionRepo) Update(ctx context.Context, id uuid.UUID, input domain.UpdateTransactionInput) (domain.Transaction, error) {
	return m.updateFunc(ctx, id, input)
}

func (m *mockTransactionRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return m.deleteFunc(ctx, id)
}

func TestTransactionService_GetTransactionDetail(t *testing.T) {
	transactionID := uuid.New()
	expected := domain.Transaction{
		TransactionID: transactionID,
		Direction:     "out",
		Amount:        2500,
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
	projectID := int32(17)
	expected := []domain.Transaction{
		{TransactionID: uuid.New(), ProjectID: projectID, Amount: 1000},
		{TransactionID: uuid.New(), ProjectID: projectID, Amount: 2000},
	}
	repo := &mockTransactionRepo{
		getByProjectFunc: func(ctx context.Context, id int32) ([]domain.Transaction, error) {
			if id != projectID {
				t.Fatalf("expected project ID %d, got %d", projectID, id)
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
		getByProjectFunc: func(ctx context.Context, projectID int32) ([]domain.Transaction, error) {
			return nil, repoErr
		},
	}

	svc := NewTransactionService(repo)
	_, err := svc.GetTransactionByProject(context.Background(), 17)
	if !errors.Is(err, repoErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestTransactionService_CreateTransaction(t *testing.T) {
	input := domain.CreateTransactionInput{ProjectID: 17, Direction: "out", Stage: "planned"}
	expected := domain.Transaction{TransactionID: uuid.New(), ProjectID: input.ProjectID}
	repo := &mockTransactionRepo{
		createFunc: func(_ context.Context, actual domain.CreateTransactionInput) (domain.Transaction, error) {
			if actual != input {
				t.Fatalf("expected input %+v, got %+v", input, actual)
			}
			return expected, nil
		},
	}

	actual, err := NewTransactionService(repo).CreateTransaction(context.Background(), input)
	if err != nil || actual != expected {
		t.Fatalf("expected transaction %+v without error, got %+v, %v", expected, actual, err)
	}
}

func TestTransactionService_UpdateTransaction(t *testing.T) {
	transactionID := uuid.New()
	amount := int64(900)
	input := domain.UpdateTransactionInput{Amount: &amount}
	expected := domain.Transaction{TransactionID: transactionID, Amount: amount}
	repo := &mockTransactionRepo{
		updateFunc: func(_ context.Context, id uuid.UUID, actual domain.UpdateTransactionInput) (domain.Transaction, error) {
			if id != transactionID || actual.Amount == nil || *actual.Amount != amount {
				t.Fatalf("unexpected update arguments: %s %+v", id, actual)
			}
			return expected, nil
		},
	}

	actual, err := NewTransactionService(repo).UpdateTransaction(context.Background(), transactionID, input)
	if err != nil || actual != expected {
		t.Fatalf("expected transaction %+v without error, got %+v, %v", expected, actual, err)
	}
}

func TestTransactionService_DeleteTransaction(t *testing.T) {
	transactionID := uuid.New()
	repo := &mockTransactionRepo{
		deleteFunc: func(_ context.Context, id uuid.UUID) error {
			if id != transactionID {
				t.Fatalf("expected transaction ID %s, got %s", transactionID, id)
			}
			return nil
		},
	}

	if err := NewTransactionService(repo).DeleteTransaction(context.Background(), transactionID); err != nil {
		t.Fatalf("DeleteTransaction returned an error: %v", err)
	}
}
