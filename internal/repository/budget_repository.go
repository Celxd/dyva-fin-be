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

type budgetRepository struct {
	db      *sql.DB
	queries *sqlc.Queries
}

// NewBudgetRepository creates a BudgetRepository backed by PostgreSQL & sqlc.
func NewBudgetRepository(db *sql.DB) domain.BudgetRepository {
	return &budgetRepository{
		db:      db,
		queries: sqlc.New(db),
	}
}

func (r *budgetRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.BudgetLine, error) {
	row, err := r.queries.GetBudgetByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.BudgetLine{}, domain.ErrNotFound
		}
		return domain.BudgetLine{}, fmt.Errorf("get budget by id: %w", err)
	}
	return mapBudgetLine(row), nil
}

func (r *budgetRepository) GetByProjectAndCategory(ctx context.Context, projectID, categoryID uuid.UUID) (domain.BudgetLine, error) {
	row, err := r.queries.GetBudgetByProjectAndCategory(ctx, sqlc.GetBudgetByProjectAndCategoryParams{
		ProjectID:  projectID,
		CategoryID: categoryID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.BudgetLine{}, domain.ErrNotFound
		}
		return domain.BudgetLine{}, fmt.Errorf("get budget by project and category: %w", err)
	}
	return mapBudgetLine(row), nil
}

func (r *budgetRepository) CreateLine(ctx context.Context, projectID, categoryID uuid.UUID, amount int64) (domain.BudgetLine, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.BudgetLine{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	qtx := r.queries.WithTx(tx)

	if existing, err := qtx.GetBudgetByProjectAndCategory(ctx, sqlc.GetBudgetByProjectAndCategoryParams{
		ProjectID:  projectID,
		CategoryID: categoryID,
	}); err == nil && existing.ID != uuid.Nil {
		return domain.BudgetLine{}, fmt.Errorf("%w: budget line already exists for this project and category", domain.ErrConflict)
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return domain.BudgetLine{}, fmt.Errorf("check existing budget line: %w", err)
	}

	row, err := qtx.CreateBudget(ctx, sqlc.CreateBudgetParams{
		ProjectID:    projectID,
		CategoryID:   categoryID,
		BudgetAmount: amount,
	})
	if err != nil {
		return domain.BudgetLine{}, fmt.Errorf("create budget line: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return domain.BudgetLine{}, fmt.Errorf("commit create budget line: %w", err)
	}
	return mapBudgetLine(row), nil
}

func (r *budgetRepository) UpdateLineAmount(ctx context.Context, id uuid.UUID, amount int64) (domain.BudgetLine, error) {
	row, err := r.queries.UpdateBudgetAmount(ctx, sqlc.UpdateBudgetAmountParams{
		ID:           id,
		BudgetAmount: amount,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.BudgetLine{}, domain.ErrNotFound
		}
		return domain.BudgetLine{}, fmt.Errorf("update budget amount: %w", err)
	}
	return mapBudgetLine(row), nil
}

func (r *budgetRepository) DeleteLine(ctx context.Context, projectID, budgetID uuid.UUID) error {
	affected, err := r.queries.DeleteBudget(ctx, sqlc.DeleteBudgetParams{
		ID:        budgetID,
		ProjectID: projectID,
	})
	if err != nil {
		return fmt.Errorf("delete budget line: %w", err)
	}
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *budgetRepository) CountNonVoidTransactions(ctx context.Context, projectID, categoryID uuid.UUID) (int64, error) {
	count, err := r.queries.CountNonVoidTransactionsByProjectAndCategory(ctx, sqlc.CountNonVoidTransactionsByProjectAndCategoryParams{
		ProjectID:  projectID,
		CategoryID: categoryID,
	})
	if err != nil {
		return 0, fmt.Errorf("count non-void transactions: %w", err)
	}
	return count, nil
}

func (r *budgetRepository) UpsertLinesTx(ctx context.Context, projectID uuid.UUID, lines []domain.BudgetLineInput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	qtx := r.queries.WithTx(tx)

	for _, line := range lines {
		existing, err := qtx.GetBudgetByProjectAndCategory(ctx, sqlc.GetBudgetByProjectAndCategoryParams{
			ProjectID:  projectID,
			CategoryID: line.CategoryID,
		})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check budget line: %w", err)
		}
		if err == nil {
			if _, err := qtx.UpdateBudgetAmount(ctx, sqlc.UpdateBudgetAmountParams{
				ID:           existing.ID,
				BudgetAmount: line.BudgetAmount,
			}); err != nil {
				return fmt.Errorf("update budget line: %w", err)
			}
		} else {
			if _, err := qtx.CreateBudget(ctx, sqlc.CreateBudgetParams{
				ProjectID:    projectID,
				CategoryID:   line.CategoryID,
				BudgetAmount: line.BudgetAmount,
			}); err != nil {
				return fmt.Errorf("create budget line: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert budget lines: %w", err)
	}
	return nil
}

func mapBudgetLine(row sqlc.ProjectBudgetsPerCat) domain.BudgetLine {
	return domain.BudgetLine{
		ID:           row.ID,
		ProjectID:    row.ProjectID,
		CategoryID:   row.CategoryID,
		BudgetAmount: row.BudgetAmount,
	}
}
