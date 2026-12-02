package repository

import (
	"context"
	"fmt"

	"dyva-fin-be/internal/repository/sqlc"

	"github.com/google/uuid"
)

// ReportTransactionRow holds a non-void transaction row enriched with category and vendor names.
type ReportTransactionRow struct {
	CategoryID      uuid.UUID
	CategoryName    string
	TransactionDate string
	Description     string
	VendorName      string
	Reference       string
	Direction       string
	IsRefund        bool
	Amount          int64
}

// ReportRepository defines queries needed for report export.
type ReportRepository interface {
	GetProjectTransactions(ctx context.Context, projectID uuid.UUID) ([]ReportTransactionRow, error)
}

type reportRepository struct {
	queries *sqlc.Queries
}

// NewReportRepository creates a ReportRepository backed by sqlc.
func NewReportRepository(db sqlc.DBTX) ReportRepository {
	return &reportRepository{queries: sqlc.New(db)}
}

func (r *reportRepository) GetProjectTransactions(ctx context.Context, projectID uuid.UUID) ([]ReportTransactionRow, error) {
	rows, err := r.queries.GetProjectReportTransactions(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("get project report transactions: %w", err)
	}
	out := make([]ReportTransactionRow, 0, len(rows))
	for _, row := range rows {
		desc := ""
		if row.Description.Valid {
			desc = row.Description.String
		}
		vendor := ""
		if row.VendorName.Valid {
			vendor = row.VendorName.String
		}
		ref := ""
		if row.Reference.Valid {
			ref = row.Reference.String
		}
		out = append(out, ReportTransactionRow{
			CategoryID:      row.CategoryID,
			CategoryName:    row.CategoryName,
			TransactionDate: row.TransactionDate.Format("2006-01-02"),
			Description:     desc,
			VendorName:      vendor,
			Reference:       ref,
			Direction:       row.Direction,
			IsRefund:        row.IsRefund,
			Amount:          row.Amount,
		})
	}
	return out, nil
}
