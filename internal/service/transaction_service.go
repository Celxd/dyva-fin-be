package service

import (
	"context"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type transactionService struct {
	repo domain.TransactionRepo
}

func NewTransactionService(repo domain.TransactionRepo) domain.TransactionService {
	return &transactionService{
		repo: repo,
	}
}

func (s *transactionService) GetTransactionDetail(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *transactionService) GetTransactionByProject(ctx context.Context, projectID int32, limit, offset int) ([]domain.Transaction, int, error) {
	return s.repo.GetByProject(ctx, projectID, limit, offset)
}

func (s *transactionService) CreateTransaction(ctx context.Context, input domain.CreateTransactionInput) (domain.Transaction, error) {
	return s.repo.Create(ctx, input)
}

func (s *transactionService) UpdateTransaction(ctx context.Context, id uuid.UUID, input domain.UpdateTransactionInput) (domain.Transaction, error) {
	return s.repo.Update(ctx, id, input)
}

func (s *transactionService) DeleteTransaction(ctx context.Context, id uuid.UUID) error {
	return s.repo.Delete(ctx, id)
}
