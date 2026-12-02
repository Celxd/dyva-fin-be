package service

import (
	"context"
	"testing"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type mockUsageRepo struct {
	budgetLinesFn    func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectBudgetLineRow, error)
	expensesByCatFn  func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectCategoryExpenseRow, error)
	usageForProjFn   func(ctx context.Context, filter domain.UsageFilter) ([]domain.ProjectUsageRawRow, error)
	allBudgetLinesFn func(ctx context.Context, filter domain.UsageFilter) ([]domain.BudgetLineRawRow, error)
}

func (m *mockUsageRepo) GetProjectBudgetLines(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectBudgetLineRow, error) {
	return m.budgetLinesFn(ctx, projectID)
}
func (m *mockUsageRepo) GetProjectExpensesByCategory(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectCategoryExpenseRow, error) {
	return m.expensesByCatFn(ctx, projectID)
}
func (m *mockUsageRepo) GetUsageForProjects(ctx context.Context, filter domain.UsageFilter) ([]domain.ProjectUsageRawRow, error) {
	return m.usageForProjFn(ctx, filter)
}
func (m *mockUsageRepo) GetBudgetLines(ctx context.Context, filter domain.UsageFilter) ([]domain.BudgetLineRawRow, error) {
	return m.allBudgetLinesFn(ctx, filter)
}

func TestUsageService_ResolveStatusBoundaryTable(t *testing.T) {
	svc := NewUsageService(&mockUsageRepo{}, config.BudgetThresholdConfig{
		Waspada:  70,
		Kritis:   90,
		Melebihi: 100,
	})

	cases := []struct {
		expense  int64
		budget   int64
		expected domain.BudgetStatus
	}{
		{0, 1000, domain.BudgetStatusAman},
		{-100, 1000, domain.BudgetStatusAman},
		{699, 1000, domain.BudgetStatusAman},
		{700, 1000, domain.BudgetStatusWaspada},
		{899, 1000, domain.BudgetStatusWaspada},
		{900, 1000, domain.BudgetStatusKritis},
		{999, 1000, domain.BudgetStatusKritis},
		{1000, 1000, domain.BudgetStatusMelebihi},
		{1500, 1000, domain.BudgetStatusMelebihi},
		{500, 0, domain.BudgetStatusNoBudget},
		{0, 0, domain.BudgetStatusNoBudget},
	}

	for _, tc := range cases {
		got := svc.ResolveStatus(tc.expense, tc.budget)
		if got != tc.expected {
			t.Errorf("ResolveStatus(%d, %d) = %s, want %s", tc.expense, tc.budget, got, tc.expected)
		}
	}
}

func TestUsageService_GetProjectUsage_WithUnbudgetedAndNoBudget(t *testing.T) {
	projID := uuid.New()
	cat1 := uuid.New()
	cat2 := uuid.New()

	t.Run("includes budgeted and unbudgeted in totals", func(t *testing.T) {
		repo := &mockUsageRepo{
			budgetLinesFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectBudgetLineRow, error) {
				return []domain.ProjectBudgetLineRow{
					{ID: uuid.New(), ProjectID: projID, CategoryID: cat1, CategoryName: "Venue", BudgetAmount: 1000},
				}, nil
			},
			expensesByCatFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectCategoryExpenseRow, error) {
				return []domain.ProjectCategoryExpenseRow{
					{CategoryID: cat1, CategoryName: "Venue", Expense: 700},
					{CategoryID: cat2, CategoryName: "Misc", Expense: 200},
				}, nil
			},
		}
		svc := NewUsageService(repo, config.BudgetThresholdConfig{Waspada: 70, Kritis: 90, Melebihi: 100})
		usage, err := svc.GetProjectUsage(context.Background(), projID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if usage.Totals.Budget != 1000 || usage.Totals.Expense != 900 || usage.Totals.Remaining != 100 {
			t.Fatalf("unexpected totals: %+v", usage.Totals)
		}
		if usage.Totals.BudgetStatus != domain.BudgetStatusKritis {
			t.Fatalf("expected kritis total status, got %s", usage.Totals.BudgetStatus)
		}
		if len(usage.Unbudgeted) != 1 || usage.Unbudgeted[0].CategoryID != cat2 || usage.Unbudgeted[0].Expense != 200 {
			t.Fatalf("unexpected unbudgeted: %+v", usage.Unbudgeted)
		}
	})

	t.Run("project with no budget lines has nil percentage and no_budget", func(t *testing.T) {
		repo := &mockUsageRepo{
			budgetLinesFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectBudgetLineRow, error) {
				return nil, nil
			},
			expensesByCatFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectCategoryExpenseRow, error) {
				return []domain.ProjectCategoryExpenseRow{
					{CategoryID: cat2, CategoryName: "Misc", Expense: 500},
				}, nil
			},
		}
		svc := NewUsageService(repo, config.BudgetThresholdConfig{Waspada: 70, Kritis: 90, Melebihi: 100})
		usage, err := svc.GetProjectUsage(context.Background(), projID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if usage.Totals.Percentage != nil || usage.Totals.BudgetStatus != domain.BudgetStatusNoBudget {
			t.Fatalf("expected nil percentage and no_budget, got %+v", usage.Totals)
		}
	})
}
