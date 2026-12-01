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

func (s *transactionService) GetTransactionByProject(ctx context.Context, projectID uuid.UUID) ([]domain.Transaction, error) {
	return s.repo.GetByProject(ctx, projectID)
}
