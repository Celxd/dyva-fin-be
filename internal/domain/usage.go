package domain

import (
	"context"

	"dyva-fin-be/internal/config"

	"github.com/google/uuid"
)

// BudgetStatus represents the threshold-based status of a budget or project.
type BudgetStatus string

const (
	BudgetStatusAman     BudgetStatus = "aman"
	BudgetStatusWaspada  BudgetStatus = "waspada"
	BudgetStatusKritis   BudgetStatus = "kritis"
	BudgetStatusMelebihi BudgetStatus = "melebihi"
	BudgetStatusNoBudget BudgetStatus = "no_budget"
)

// UsageTotals holds aggregated budget usage figures.
type UsageTotals struct {
	Budget       int64        `json:"budget"`
	Expense      int64        `json:"expense"`
	Remaining    int64        `json:"remaining"`
	Percentage   *float64     `json:"percentage"`
	BudgetStatus BudgetStatus `json:"budget_status"`
}

// CategoryUsage holds budget usage for a single budgeted category in a project.
type CategoryUsage struct {
	ID           uuid.UUID    `json:"id"`
	CategoryID   uuid.UUID    `json:"category_id"`
	CategoryName string       `json:"category_name"`
	BudgetAmount int64        `json:"budget_amount"`
	Expense      int64        `json:"expense"`
	Remaining    int64        `json:"remaining"`
	Percentage   *float64     `json:"percentage"`
	BudgetStatus BudgetStatus `json:"budget_status"`
}

// UnbudgetedCategory holds spending in a category that has no budget line in the project.
type UnbudgetedCategory struct {
	CategoryID   uuid.UUID `json:"category_id"`
	CategoryName string    `json:"category_name"`
	Expense      int64     `json:"expense"`
}

// ProjectUsage holds the complete budget breakdown for a single project.
type ProjectUsage struct {
	Totals     UsageTotals          `json:"totals"`
	Categories []CategoryUsage      `json:"categories"`
	Unbudgeted []UnbudgetedCategory `json:"unbudgeted"`
}

// ProjectUsageSummary holds project-level usage totals for multi-project views.
type ProjectUsageSummary struct {
	ProjectID     uuid.UUID    `json:"project_id"`
	Code          *string      `json:"code"`
	Name          string       `json:"name"`
	ClientID      uuid.UUID    `json:"client_id"`
	ClientName    string       `json:"client_name"`
	ProjectStatus *string      `json:"project_status"`
	Budget        int64        `json:"budget"`
	Expense       int64        `json:"expense"`
	Remaining     int64        `json:"remaining"`
	Percentage    *float64     `json:"percentage"`
	BudgetStatus  BudgetStatus `json:"budget_status"`
	HasBudget     bool         `json:"-"`
}

// BudgetLineUsage holds flat (project, category) usage for warnings.
type BudgetLineUsage struct {
	ProjectID     uuid.UUID    `json:"project_id"`
	ProjectCode   *string      `json:"project_code"`
	ProjectName   string       `json:"project_name"`
	ProjectStatus *string      `json:"-"`
	CategoryID    uuid.UUID    `json:"category_id"`
	CategoryName  string       `json:"category_name"`
	BudgetAmount  int64        `json:"budget_amount"`
	Expense       int64        `json:"expense"`
	Remaining     int64        `json:"remaining"`
	Percentage    *float64     `json:"percentage"`
	Level         BudgetStatus `json:"level"`
}

// UsageFilter filters multi-project and budget-line usage queries.
type UsageFilter struct {
	ProjectIDs    []uuid.UUID
	ClientID      *uuid.UUID
	ProjectStatus *string
	CategoryID    *uuid.UUID
}

// ProjectBudgetLineRow is the raw budget line row returned by the usage repository.
type ProjectBudgetLineRow struct {
	ID           uuid.UUID
	ProjectID    uuid.UUID
	CategoryID   uuid.UUID
	CategoryName string
	BudgetAmount int64
}

// ProjectCategoryExpenseRow is the raw expense row per category returned by the usage repository.
type ProjectCategoryExpenseRow struct {
	CategoryID   uuid.UUID
	CategoryName string
	Expense      int64
}

// ProjectUsageRawRow is the raw project-level aggregated row.
type ProjectUsageRawRow struct {
	ProjectID     uuid.UUID
	Code          *string
	Name          string
	ClientID      uuid.UUID
	ClientName    string
	ProjectStatus *string
	Budget        int64
	Expense       int64
	HasBudget     bool
}

// BudgetLineRawRow is the raw (project, category) aggregated row.
type BudgetLineRawRow struct {
	ProjectID     uuid.UUID
	ProjectCode   *string
	ProjectName   string
	ProjectStatus *string
	CategoryID    uuid.UUID
	CategoryName  string
	BudgetAmount  int64
	Expense       int64
}

// UsageRepository defines aggregated SQL queries for budget usage.
type UsageRepository interface {
	GetProjectBudgetLines(ctx context.Context, projectID uuid.UUID) ([]ProjectBudgetLineRow, error)
	GetProjectExpensesByCategory(ctx context.Context, projectID uuid.UUID) ([]ProjectCategoryExpenseRow, error)
	GetUsageForProjects(ctx context.Context, filter UsageFilter) ([]ProjectUsageRawRow, error)
	GetBudgetLines(ctx context.Context, filter UsageFilter) ([]BudgetLineRawRow, error)
}

// UsageService is the single source of truth for budget, expense, percentage, and status calculations.
type UsageService interface {
	GetThresholds() config.BudgetThresholdConfig
	ResolveStatus(expense, budget int64) BudgetStatus
	ComputePercentage(expense, budget int64) *float64
	GetProjectUsage(ctx context.Context, projectID uuid.UUID) (ProjectUsage, error)
	GetUsageForProjects(ctx context.Context, filter UsageFilter) ([]ProjectUsageSummary, error)
	GetBudgetLines(ctx context.Context, filter UsageFilter) ([]BudgetLineUsage, error)
}
