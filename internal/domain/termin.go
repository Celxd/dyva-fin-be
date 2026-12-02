package domain

import (
	"context"

	"github.com/google/uuid"
)

// TerminPaymentStatus defines computed payment status values for a termin.
type TerminPaymentStatus string

const (
	TerminStatusCancelled TerminPaymentStatus = "cancelled"
	TerminStatusPaid      TerminPaymentStatus = "paid"
	TerminStatusPartial   TerminPaymentStatus = "partial"
	TerminStatusUnpaid    TerminPaymentStatus = "unpaid"
)

// Termin represents a scheduled client payment installment with computed payment fields.
type Termin struct {
	TerminID        uuid.UUID           `json:"termin_id"`
	ProjectID       uuid.UUID           `json:"project_id"`
	SequenceNo      *int32              `json:"sequence_no"`
	Label           *string             `json:"label"`
	Amount          int64               `json:"amount"`
	DueDate         string              `json:"due_date"`
	IsCancelled     bool                `json:"is_cancelled"`
	PaidAmount      int64               `json:"paid_amount"`
	RemainingAmount int64               `json:"remaining_amount"`
	PaymentStatus   TerminPaymentStatus `json:"payment_status"`
	IsOverdue       bool                `json:"is_overdue"`
}

// CreateTerminInput holds input for creating a termin.
type CreateTerminInput struct {
	ProjectID  uuid.UUID
	SequenceNo *int32
	Label      *string
	Amount     int64
	DueDate    string
}

// UpdateTerminInput holds partial update fields for a termin.
type UpdateTerminInput struct {
	SequenceNo  *int32
	Label       *string
	Amount      *int64
	DueDate     *string
	IsCancelled *bool
}

// TerminRawRow is the raw aggregated row from the termin repository.
type TerminRawRow struct {
	TerminID    uuid.UUID
	ProjectID   uuid.UUID
	SequenceNo  *int32
	Label       *string
	Amount      int64
	DueDate     string
	IsCancelled bool
	PaidAmount  int64
}

// TerminRepository defines persistence operations for termins.
type TerminRepository interface {
	ListByProject(ctx context.Context, projectID uuid.UUID) ([]TerminRawRow, error)
	GetByID(ctx context.Context, id uuid.UUID) (TerminRawRow, error)
	Create(ctx context.Context, input CreateTerminInput) (TerminRawRow, error)
	Update(ctx context.Context, id uuid.UUID, projectID uuid.UUID, seqNo *int32, label *string, amount int64, dueDate string, isCancelled bool) (TerminRawRow, error)
	CountNonVoidTransactions(ctx context.Context, terminID uuid.UUID) (int64, error)
}

// TerminService defines business operations for termins.
type TerminService interface {
	ListByProject(ctx context.Context, projectID uuid.UUID) ([]Termin, error)
	GetByID(ctx context.Context, id uuid.UUID) (Termin, error)
	Create(ctx context.Context, input CreateTerminInput) (Termin, error)
	Update(ctx context.Context, id uuid.UUID, input UpdateTerminInput) (Termin, error)
}
