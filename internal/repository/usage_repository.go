package repository

import (
	"context"
	"database/sql"
	"fmt"

	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository/sqlc"

	"github.com/google/uuid"
)

type usageRepository struct {
	queries *sqlc.Queries
}

// NewUsageRepository creates a UsageRepository backed by sqlc.
func NewUsageRepository(db sqlc.DBTX) domain.UsageRepository {
	return &usageRepository{queries: sqlc.New(db)}
}

func (r *usageRepository) GetProjectBudgetLines(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectBudgetLineRow, error) {
	rows, err := r.queries.GetProjectBudgetLinesWithCategory(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("get project budget lines: %w", err)
	}
	out := make([]domain.ProjectBudgetLineRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.ProjectBudgetLineRow{
			ID:           row.ID,
			ProjectID:    row.ProjectID,
			CategoryID:   row.CategoryID,
			CategoryName: row.CategoryName,
			BudgetAmount: row.BudgetAmount,
		})
	}
	return out, nil
}

func (r *usageRepository) GetProjectExpensesByCategory(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectCategoryExpenseRow, error) {
	rows, err := r.queries.GetProjectExpensesByCategory(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("get project expenses by category: %w", err)
	}
	out := make([]domain.ProjectCategoryExpenseRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.ProjectCategoryExpenseRow{
			CategoryID:   row.CategoryID,
			CategoryName: row.CategoryName,
			Expense:      row.Expense,
		})
	}
	return out, nil
}

func (r *usageRepository) GetUsageForProjects(ctx context.Context, filter domain.UsageFilter) ([]domain.ProjectUsageRawRow, error) {
	rows, err := r.queries.GetUsageForProjectsAggregated(ctx, sqlc.GetUsageForProjectsAggregatedParams{
		ProjectIds:    filter.ProjectIDs,
		ClientID:      uuidPtrToNullUUID(filter.ClientID),
		ProjectStatus: stringPtrToNullString(filter.ProjectStatus),
	})
	if err != nil {
		return nil, fmt.Errorf("get usage for projects: %w", err)
	}
	out := make([]domain.ProjectUsageRawRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.ProjectUsageRawRow{
			ProjectID:     row.ProjectID,
			Code:          nullStringToString(row.Code),
			Name:          row.Name,
			ClientID:      row.ClientID,
			ClientName:    row.ClientName,
			ProjectStatus: nullStringToString(row.ProjectStatus),
			Budget:        row.Budget,
			Expense:       row.Expense,
			HasBudget:     row.HasBudget,
		})
	}
	return out, nil
}

func (r *usageRepository) GetBudgetLines(ctx context.Context, filter domain.UsageFilter) ([]domain.BudgetLineRawRow, error) {
	rows, err := r.queries.GetBudgetLinesUsageAggregated(ctx, sqlc.GetBudgetLinesUsageAggregatedParams{
		ProjectIds:    filter.ProjectIDs,
		ClientID:      uuidPtrToNullUUID(filter.ClientID),
		ProjectStatus: stringPtrToNullString(filter.ProjectStatus),
		CategoryID:    uuidPtrToNullUUID(filter.CategoryID),
	})
	if err != nil {
		return nil, fmt.Errorf("get budget lines usage: %w", err)
	}
	out := make([]domain.BudgetLineRawRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.BudgetLineRawRow{
			ProjectID:     row.ProjectID,
			ProjectCode:   nullStringToString(row.ProjectCode),
			ProjectName:   row.ProjectName,
			ProjectStatus: nullStringToString(row.ProjectStatus),
			CategoryID:    row.CategoryID,
			CategoryName:  row.CategoryName,
			BudgetAmount:  row.BudgetAmount,
			Expense:       row.Expense,
		})
	}
	return out, nil
}

func uuidPtrToNullUUID(v *uuid.UUID) uuid.NullUUID {
	if v == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *v, Valid: true}
}

var _ = sql.NullString{}
