package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository/sqlc"

	"github.com/google/uuid"
)

type transactionAttachmentRepository struct {
	db *sql.DB
}

func NewTransactionAttachmentRepository(db *sql.DB) domain.TransactionAttachmentRepo {
	return &transactionAttachmentRepository{db: db}
}

func (r *transactionAttachmentRepository) GetLink(ctx context.Context, transactionID uuid.UUID) (*string, error) {
	link, err := r.queries().GetTransactionAttachmentLink(ctx, transactionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get transaction attachment link: %w", err)
	}
	return stringFromNull(link), nil
}

func (r *transactionAttachmentRepository) BeginMutation(ctx context.Context, transactionID uuid.UUID) (domain.TransactionAttachmentMutation, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin transaction attachment mutation: %w", err)
	}

	link, err := sqlc.New(tx).LockTransactionForAttachmentUpdate(ctx, transactionID)
	if err != nil {
		_ = tx.Rollback()
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("lock transaction for attachment mutation: %w", err)
	}

	return &transactionAttachmentMutation{
		tx:            tx,
		queries:       sqlc.New(tx),
		transactionID: transactionID,
		currentLink:   stringFromNull(link),
	}, nil
}

func (r *transactionAttachmentRepository) DeleteTransaction(ctx context.Context, transactionID uuid.UUID) (*string, error) {
	link, err := r.queries().DeleteTransactionAndGetAttachmentLink(ctx, transactionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("delete transaction and retrieve attachment link: %w", err)
	}
	return stringFromNull(link), nil
}

func (r *transactionAttachmentRepository) queries() *sqlc.Queries {
	return sqlc.New(r.db)
}

type transactionAttachmentMutation struct {
	tx            *sql.Tx
	queries       *sqlc.Queries
	transactionID uuid.UUID
	currentLink   *string
}

func (m *transactionAttachmentMutation) CurrentLink() *string {
	return cloneString(m.currentLink)
}

func (m *transactionAttachmentMutation) SetLink(ctx context.Context, link *string) error {
	value := sql.NullString{}
	if link != nil {
		value = sql.NullString{String: *link, Valid: true}
	}
	rows, err := m.queries.SetTransactionAttachmentLink(ctx, sqlc.SetTransactionAttachmentLinkParams{
		FileLink:      value,
		TransactionID: m.transactionID,
	})
	if err != nil {
		return fmt.Errorf("update transaction attachment link: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (m *transactionAttachmentMutation) Commit() error {
	if err := m.tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction attachment mutation: %w", err)
	}
	return nil
}

func (m *transactionAttachmentMutation) Rollback() error {
	err := m.tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("rollback transaction attachment mutation: %w", err)
	}
	return nil
}

func stringFromNull(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	link := value.String
	return &link
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
