package repository

import (
	"context"
	"database/sql"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository/sqlc"
	"errors"
	"fmt"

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

	return domain.Transaction{
		TransactionID:   row.TransactionID,
		ProjectID:       row.ProjectID,
		Direction:       string(row.Direction.Direction),
		Amount:          row.Amount,
		TransactionDate: civil.DateOf(row.TransactionDate),
		CategoryID:      nullInt32ToPtr(row.CategoryID),
		VendorID:        nullUUIDToUUID(row.VendorID),
		TerminID:        nullInt32ToPtr(row.TerminID),
		Description:     stringValueToPtr(row.Description),
		Reference:       nullStringToString(row.Reference),
		IsRefund:        row.IsRefund,
		IsVoid:          row.IsVoid,
		CreatedBy:       row.CreatedBy,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}, nil
}

func (r *transactionRepository) GetByProject(ctx context.Context, projectID uuid.UUID) ([]domain.Transaction, error) {
	rows, err := r.queries.GetTransactionByProject(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("get transaction by project: %w", err)
	}

	transactions := make([]domain.Transaction, 0, len(rows))
	for _, row := range rows {
		transactions = append(transactions, domain.Transaction{
			TransactionID:   row.TransactionID,
			ProjectID:       row.ProjectID,
			Direction:       string(row.Direction.Direction),
			Amount:          row.Amount,
			TransactionDate: civil.DateOf(row.TransactionDate),
			CategoryID:      nullInt32ToPtr(row.CategoryID),
			VendorID:        nullUUIDToUUID(row.VendorID),
			TerminID:        nullInt32ToPtr(row.TerminID),
			Description:     stringValueToPtr(row.Description),
			Reference:       nullStringToString(row.Reference),
			IsRefund:        row.IsRefund,
			IsVoid:          row.IsVoid,
			CreatedBy:       row.CreatedBy,
			CreatedAt:       row.CreatedAt,
			UpdatedAt:       row.UpdatedAt,
		})
	}

	return transactions, nil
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

func stringValueToPtr(value string) *string {
	return &value
}
