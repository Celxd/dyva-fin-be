package domain

import (
	"context"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type Transaction struct {
	TransactionID   uuid.UUID  `json:"transaction_id"`
	ProjectID       int32      `json:"project_id"`
	Direction       string     `json:"direction"`
	Amount          int64      `json:"amount"`
	TransactionDate civil.Date `json:"transaction_date"`
	Stage           string     `json:"stage"`
	CategoryID      *int32     `json:"category_id"`
	VendorID        *uuid.UUID `json:"vendor_id"`
	TerminID        *int32     `json:"termin_id"`
	Description     string     `json:"description"`
	Reference       *string    `json:"reference"`
	IsRefund        bool       `json:"is_refund"`
	IsVoid          bool       `json:"is_void"`
	HasFile         bool       `json:"has_file"`
	CreatedBy       uuid.UUID  `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type CreateTransactionInput struct {
	ProjectID       int32
	Direction       string
	Stage           string
	TransactionDate civil.Date
	Description     string
	Amount          int64
	CreatedBy       uuid.UUID
}

type UpdateTransactionInput struct {
	Direction       *string
	Stage           *string
	TransactionDate *civil.Date
	Description     *string
	Amount          *int64
}

type TransactionRepo interface {
	GetByID(ctx context.Context, id uuid.UUID) (Transaction, error)
	GetByProject(ctx context.Context, projectID int32, limit, offset int) ([]Transaction, int, error)
	Create(ctx context.Context, input CreateTransactionInput) (Transaction, error)
	Update(ctx context.Context, id uuid.UUID, input UpdateTransactionInput) (Transaction, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type TransactionService interface {
	GetTransactionDetail(ctx context.Context, id uuid.UUID) (Transaction, error)
	GetTransactionByProject(ctx context.Context, projectID int32, limit, offset int) ([]Transaction, int, error)
	CreateTransaction(ctx context.Context, input CreateTransactionInput) (Transaction, error)
	UpdateTransaction(ctx context.Context, id uuid.UUID, input UpdateTransactionInput) (Transaction, error)
	DeleteTransaction(ctx context.Context, id uuid.UUID) error
}
