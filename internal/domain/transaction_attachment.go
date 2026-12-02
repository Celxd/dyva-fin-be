package domain

import (
	"context"
	"errors"
	"io"

	"github.com/google/uuid"
)

const MaxTransactionAttachmentBytes int64 = 10_000_000

var (
	ErrAttachmentTooLarge    = errors.New("transaction attachment exceeds size limit")
	ErrUnsupportedAttachment = errors.New("unsupported transaction attachment type")
	ErrInvalidAttachment     = errors.New("invalid transaction attachment")
)

type TransactionAttachment struct {
	File        io.ReadSeekCloser
	Filename    string
	ContentType string
	Size        int64
}

type TransactionAttachmentMutation interface {
	CurrentLink() *string
	SetLink(ctx context.Context, link *string) error
	Commit() error
	Rollback() error
}

type TransactionAttachmentRepo interface {
	GetLink(ctx context.Context, transactionID uuid.UUID) (*string, error)
	BeginMutation(ctx context.Context, transactionID uuid.UUID) (TransactionAttachmentMutation, error)
	DeleteTransaction(ctx context.Context, transactionID uuid.UUID) (*string, error)
}

type TransactionAttachmentService interface {
	Upload(ctx context.Context, transactionID uuid.UUID, content io.Reader) error
	Open(ctx context.Context, transactionID uuid.UUID) (TransactionAttachment, error)
	Delete(ctx context.Context, transactionID uuid.UUID) error
	DeleteTransaction(ctx context.Context, transactionID uuid.UUID) error
}
