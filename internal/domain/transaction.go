package domain

import (
	"context"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type Transaction struct {
	TransactionID   uuid.UUID  `json:"transaction_id"`
	ProjectID       uuid.UUID  `json:"project_id"`
	Direction       string     `json:"direction"`
	Amount          int64      `json:"amount"`
	TransactionDate civil.Date `json:"transaction_date"`
	CategoryID      uuid.UUID  `json:"category_id"`
	VendorID        uuid.UUID  `json:"vendor_id"`
	TerminID        uuid.UUID  `json:"termin_id"`
	Description     *string    `json:"description"`
	Reference       *string    `json:"reference"`
	IsRefund        bool       `json:"is_refund"`
	IsVoid          bool       `json:"is_void"`
	CreatedBy       uuid.UUID  `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type TransactionRepo interface {
	GetByID(ctx context.Context, id uuid.UUID) (Transaction, error)
	GetByProject(ctx context.Context, projectID uuid.UUID) ([]Transaction, error)
}

type TransactionService interface {
	GetTransactionDetail(ctx context.Context, id uuid.UUID) (Transaction, error)
	GetTransactionByProject(ctx context.Context, projectID uuid.UUID) ([]Transaction, error)
}
