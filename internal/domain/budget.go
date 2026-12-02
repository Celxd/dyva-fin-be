package domain

import (
	"context"

	"github.com/google/uuid"
)

// BudgetLine represents a row in project_budgets_per_cat.
type BudgetLine struct {
	ID           uuid.UUID `json:"id"`
	ProjectID    uuid.UUID `json:"project_id"`
	CategoryID   uuid.UUID `json:"category_id"`
	BudgetAmount int64     `json:"budget_amount"`
}

// BudgetLineInput represents a single line for create or upsert.
type BudgetLineInput struct {
	CategoryID   uuid.UUID `json:"category_id"`
	BudgetAmount int64     `json:"budget_amount"`
}

// BudgetRepository defines persistence operations for project budgets.
type BudgetRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (BudgetLine, error)
	GetByProjectAndCategory(ctx context.Context, projectID, categoryID uuid.UUID) (BudgetLine, error)
	CreateLine(ctx context.Context, projectID, categoryID uuid.UUID, amount int64) (BudgetLine, error)
	UpdateLineAmount(ctx context.Context, id uuid.UUID, amount int64) (BudgetLine, error)
	DeleteLine(ctx context.Context, projectID, budgetID uuid.UUID) error
	CountNonVoidTransactions(ctx context.Context, projectID, categoryID uuid.UUID) (int64, error)
	UpsertLinesTx(ctx context.Context, projectID uuid.UUID, lines []BudgetLineInput) error
}

// BudgetService defines business operations for project budgets.
type BudgetService interface {
	GetProjectBudgets(ctx context.Context, projectID uuid.UUID) (ProjectUsage, error)
	CreateBudgetLine(ctx context.Context, projectID uuid.UUID, input BudgetLineInput) (CategoryUsage, error)
	UpdateBudgetLine(ctx context.Context, projectID, budgetID uuid.UUID, amount int64) (CategoryUsage, error)
	DeleteBudgetLine(ctx context.Context, projectID, budgetID uuid.UUID) error
	UpsertBudgetLines(ctx context.Context, projectID uuid.UUID, lines []BudgetLineInput) (ProjectUsage, error)
}
