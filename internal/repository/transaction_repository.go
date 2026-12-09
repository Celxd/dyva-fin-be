package repository

import (
	"context"
	"database/sql"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository/sqlc"
	"errors"
	"fmt"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type transactionRepository struct {
	queries *sqlc.Queries
}

func NewTransactionRepository(db sqlc.DBTX) domain.TransactionRepo {
	return &transactionRepository{
		queries: sqlc.New(db),
	}
}

func (r *transactionRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
	row, err := r.queries.GetTransactionById(ctx, id)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Transaction{}, domain.ErrNotFound
		}
		return domain.Transaction{}, fmt.Errorf("get transaction by id: %w", err)
	}

	return transactionFromSQL(row), nil
}

func (r *transactionRepository) Create(ctx context.Context, input domain.CreateTransactionInput) (domain.Transaction, error) {
	row, err := r.queries.CreateTransaction(ctx, sqlc.CreateTransactionParams{
		ProjectID: input.ProjectID,
		Direction: sqlc.NullDirection{Direction: sqlc.Direction(input.Direction), Valid: true},
		Amount:    input.Amount,
		Stage:     sqlc.NullStage{Stage: sqlc.Stage(input.Stage), Valid: true},
		TransactionDate: time.Date(
			input.TransactionDate.Year,
			time.Month(input.TransactionDate.Month),
			input.TransactionDate.Day,
			0, 0, 0, 0, time.UTC,
		),
		Description: input.Description,
		CreatedBy:   input.CreatedBy,
	})
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("create transaction: %w", err)
	}

	return transactionFromSQL(row), nil
}

func (r *transactionRepository) Update(ctx context.Context, id uuid.UUID, input domain.UpdateTransactionInput) (domain.Transaction, error) {
	params := sqlc.UpdateTransactionParams{
		TransactionID: id,
	}
	if input.Direction != nil {
		params.Direction = sqlc.NullDirection{Direction: sqlc.Direction(*input.Direction), Valid: true}
	}
	if input.Stage != nil {
		params.Stage = sqlc.NullStage{Stage: sqlc.Stage(*input.Stage), Valid: true}
	}
	if input.TransactionDate != nil {
		params.TransactionDate = sql.NullTime{
			Time: time.Date(
				input.TransactionDate.Year,
				time.Month(input.TransactionDate.Month),
				input.TransactionDate.Day,
				0, 0, 0, 0, time.UTC,
			),
			Valid: true,
		}
	}
	if input.Description != nil {
		params.Description = sql.NullString{String: *input.Description, Valid: true}
	}
	if input.Amount != nil {
		params.Amount = sql.NullInt64{Int64: *input.Amount, Valid: true}
	}

	row, err := r.queries.UpdateTransaction(ctx, params)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Transaction{}, domain.ErrNotFound
		}
		return domain.Transaction{}, fmt.Errorf("update transaction: %w", err)
	}

	return transactionFromSQL(row), nil
}

func (r *transactionRepository) Delete(ctx context.Context, id uuid.UUID) error {
	rowsAffected, err := r.queries.DeleteTransaction(ctx, id)
	if err != nil {
		return fmt.Errorf("delete transaction: %w", err)
	}
	if rowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func transactionFromSQL(row sqlc.Transaction) domain.Transaction {
	return domain.Transaction{
		TransactionID:   row.TransactionID,
		ProjectID:       row.ProjectID,
		Direction:       string(row.Direction.Direction),
		Amount:          row.Amount,
		TransactionDate: civil.DateOf(row.TransactionDate),
		Stage:           string(row.Stage.Stage),
		CategoryID:      nullInt32ToPtr(row.CategoryID),
		VendorID:        nullUUIDToUUID(row.VendorID),
		TerminID:        nullInt32ToPtr(row.TerminID),
		Description:     row.Description,
		Reference:       nullStringToString(row.Reference),
		IsRefund:        row.IsRefund,
		IsVoid:          row.IsVoid,
		HasFile:         row.FileLink.Valid,
		CreatedBy:       row.CreatedBy,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func (r *transactionRepository) GetByProject(ctx context.Context, projectID int32, limit, offset int) ([]domain.Transaction, int, error) {
	total, err := r.queries.CountTransactionsByProject(ctx, projectID)
	if err != nil {
		return nil, 0, fmt.Errorf("count transactions by project: %w", err)
	}

	rows, err := r.queries.GetTransactionByProject(ctx, sqlc.GetTransactionByProjectParams{
		ProjectID:  projectID,
		PageLimit:  int64(limit),
		PageOffset: int64(offset),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("get transaction by project: %w", err)
	}

	transactions := make([]domain.Transaction, 0, len(rows))
	for _, row := range rows {
		transactions = append(transactions, transactionFromSQL(row))
	}

	return transactions, int(total), nil
}

func nullStringToString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func nullInt32ToPtr(value sql.NullInt32) *int32 {
	if !value.Valid {
		return nil
	}
	return &value.Int32
}
