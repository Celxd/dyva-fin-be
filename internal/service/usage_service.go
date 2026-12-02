package service

import (
	"context"
	"math"
	"math/big"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type usageService struct {
	repo       domain.UsageRepository
	thresholds config.BudgetThresholdConfig
}

// NewUsageService creates the shared budget usage calculation service.
func NewUsageService(repo domain.UsageRepository, thresholds config.BudgetThresholdConfig) domain.UsageService {
	return &usageService{
		repo:       repo,
		thresholds: thresholds,
	}
}

func (s *usageService) GetThresholds() config.BudgetThresholdConfig {
	return s.thresholds
}

func (s *usageService) ResolveStatus(expense, budget int64) domain.BudgetStatus {
	if budget <= 0 {
		return domain.BudgetStatusNoBudget
	}
	if expense <= 0 {
		return domain.BudgetStatusAman
	}

	if meetsThreshold(expense, budget, s.thresholds.Melebihi) {
		return domain.BudgetStatusMelebihi
	}
	if meetsThreshold(expense, budget, s.thresholds.Kritis) {
		return domain.BudgetStatusKritis
	}
	if meetsThreshold(expense, budget, s.thresholds.Waspada) {
		return domain.BudgetStatusWaspada
	}
	return domain.BudgetStatusAman
}

// meetsThreshold checks expense * 100 >= budget * threshold using arbitrary-precision integers.
func meetsThreshold(expense, budget, threshold int64) bool {
	lhs := new(big.Int).Mul(big.NewInt(expense), big.NewInt(100))
	rhs := new(big.Int).Mul(big.NewInt(budget), big.NewInt(threshold))
	return lhs.Cmp(rhs) >= 0
}

func (s *usageService) ComputePercentage(expense, budget int64) *float64 {
	if budget <= 0 {
		return nil
	}
	pct := math.Round((float64(expense)/float64(budget))*10000) / 100
	return &pct
}

func (s *usageService) GetProjectUsage(ctx context.Context, projectID uuid.UUID) (domain.ProjectUsage, error) {
	budgetLines, err := s.repo.GetProjectBudgetLines(ctx, projectID)
	if err != nil {
		return domain.ProjectUsage{}, err
	}
	expenseRows, err := s.repo.GetProjectExpensesByCategory(ctx, projectID)
	if err != nil {
		return domain.ProjectUsage{}, err
	}

	expenseByCategory := make(map[uuid.UUID]int64, len(expenseRows))
	for _, er := range expenseRows {
		expenseByCategory[er.CategoryID] = er.Expense
	}

	budgetedCategories := make(map[uuid.UUID]struct{}, len(budgetLines))
	categories := make([]domain.CategoryUsage, 0, len(budgetLines))

	var totalBudget int64
	for _, bl := range budgetLines {
		budgetedCategories[bl.CategoryID] = struct{}{}
		exp := expenseByCategory[bl.CategoryID]
		totalBudget += bl.BudgetAmount

		categories = append(categories, domain.CategoryUsage{
			ID:           bl.ID,
			CategoryID:   bl.CategoryID,
			CategoryName: bl.CategoryName,
			BudgetAmount: bl.BudgetAmount,
			Expense:      exp,
			Remaining:    bl.BudgetAmount - exp,
			Percentage:   s.ComputePercentage(exp, bl.BudgetAmount),
			BudgetStatus: s.ResolveStatus(exp, bl.BudgetAmount),
		})
	}

	var totalExpense int64
	unbudgeted := make([]domain.UnbudgetedCategory, 0)
	for _, er := range expenseRows {
		totalExpense += er.Expense
		if _, hasBudget := budgetedCategories[er.CategoryID]; !hasBudget && er.Expense > 0 {
			unbudgeted = append(unbudgeted, domain.UnbudgetedCategory(er))
		}
	}

	totals := domain.UsageTotals{
		Budget:       totalBudget,
		Expense:      totalExpense,
		Remaining:    totalBudget - totalExpense,
		Percentage:   s.ComputePercentage(totalExpense, totalBudget),
		BudgetStatus: s.ResolveStatus(totalExpense, totalBudget),
	}

	return domain.ProjectUsage{
		Totals:     totals,
		Categories: categories,
		Unbudgeted: unbudgeted,
	}, nil
}

func (s *usageService) GetUsageForProjects(ctx context.Context, filter domain.UsageFilter) ([]domain.ProjectUsageSummary, error) {
	rows, err := s.repo.GetUsageForProjects(ctx, filter)
	if err != nil {
		return nil, err
	}

	out := make([]domain.ProjectUsageSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.ProjectUsageSummary{
			ProjectID:     row.ProjectID,
			Code:          row.Code,
			Name:          row.Name,
			ClientID:      row.ClientID,
			ClientName:    row.ClientName,
			ProjectStatus: row.ProjectStatus,
			Budget:        row.Budget,
			Expense:       row.Expense,
			Remaining:     row.Budget - row.Expense,
			Percentage:    s.ComputePercentage(row.Expense, row.Budget),
			BudgetStatus:  s.ResolveStatus(row.Expense, row.Budget),
			HasBudget:     row.HasBudget,
		})
	}
	return out, nil
}

func (s *usageService) GetBudgetLines(ctx context.Context, filter domain.UsageFilter) ([]domain.BudgetLineUsage, error) {
	rows, err := s.repo.GetBudgetLines(ctx, filter)
	if err != nil {
		return nil, err
	}

	out := make([]domain.BudgetLineUsage, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.BudgetLineUsage{
			ProjectID:     row.ProjectID,
			ProjectCode:   row.ProjectCode,
			ProjectName:   row.ProjectName,
			ProjectStatus: row.ProjectStatus,
			CategoryID:    row.CategoryID,
			CategoryName:  row.CategoryName,
			BudgetAmount:  row.BudgetAmount,
			Expense:       row.Expense,
			Remaining:     row.BudgetAmount - row.Expense,
			Percentage:    s.ComputePercentage(row.Expense, row.BudgetAmount),
			Level:         s.ResolveStatus(row.Expense, row.BudgetAmount),
		})
	}
	return out, nil
}
