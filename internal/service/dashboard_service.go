package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

// DashboardSummaryResponse is the payload for GET /dashboard/summary.
type DashboardSummaryResponse struct {
	ProjectsCount      int                 `json:"projects_count"`
	ProjectsWithBudget int                 `json:"projects_with_budget"`
	Totals             domain.UsageTotals  `json:"totals"`
	StatusCounts       map[string]int      `json:"status_counts"`
	GeneratedAt        string              `json:"generated_at"`
}

// DashboardProjectsFilter holds filter/sort/pagination parameters for GET /dashboard/projects.
type DashboardProjectsFilter struct {
	ClientID      *uuid.UUID
	ProjectStatus *string
	BudgetStatus  *domain.BudgetStatus
	Query         string
	Sort          string
	Limit         int
	Offset        int
}

// ProjectBudgetSummaryResponse is the payload for GET /projects/:id/budget-summary.
type ProjectBudgetSummaryResponse struct {
	ID             uuid.UUID                   `json:"id"`
	Code           *string                     `json:"code"`
	Name           string                      `json:"name"`
	ClientName     string                      `json:"client_name"`
	ContractAmount int64                       `json:"contract_amount"`
	Totals         domain.UsageTotals          `json:"totals"`
	Categories     []domain.CategoryUsage      `json:"categories"`
	Unbudgeted     []domain.UnbudgetedCategory `json:"unbudgeted"`
}

// DashboardService provides read-only dashboard aggregations backed by UsageService.
type DashboardService interface {
	GetSummary(ctx context.Context, clientID *uuid.UUID, projectStatus *string) (DashboardSummaryResponse, error)
	ListProjects(ctx context.Context, filter DashboardProjectsFilter) ([]domain.ProjectUsageSummary, int, error)
	GetProjectBudgetSummary(ctx context.Context, projectID uuid.UUID) (ProjectBudgetSummaryResponse, error)
}

type dashboardService struct {
	usageSvc    domain.UsageService
	projectRepo domain.ProjectRepository
}

// NewDashboardService creates a DashboardService.
func NewDashboardService(usageSvc domain.UsageService, projectRepo domain.ProjectRepository) DashboardService {
	return &dashboardService{
		usageSvc:    usageSvc,
		projectRepo: projectRepo,
	}
}

func (s *dashboardService) GetSummary(ctx context.Context, clientID *uuid.UUID, projectStatus *string) (DashboardSummaryResponse, error) {
	items, err := s.usageSvc.GetUsageForProjects(ctx, domain.UsageFilter{
		ClientID:      clientID,
		ProjectStatus: projectStatus,
	})
	if err != nil {
		return DashboardSummaryResponse{}, err
	}

	statusCounts := map[string]int{
		string(domain.BudgetStatusAman):     0,
		string(domain.BudgetStatusWaspada):  0,
		string(domain.BudgetStatusKritis):   0,
		string(domain.BudgetStatusMelebihi): 0,
		string(domain.BudgetStatusNoBudget): 0,
	}

	var totalBudget, totalExpense int64
	projectsWithBudget := 0
	for _, item := range items {
		if item.HasBudget {
			projectsWithBudget++
		}
		totalBudget += item.Budget
		totalExpense += item.Expense
		statusCounts[string(item.BudgetStatus)]++
	}

	return DashboardSummaryResponse{
		ProjectsCount:      len(items),
		ProjectsWithBudget: projectsWithBudget,
		Totals: domain.UsageTotals{
			Budget:       totalBudget,
			Expense:      totalExpense,
			Remaining:    totalBudget - totalExpense,
			Percentage:   s.usageSvc.ComputePercentage(totalExpense, totalBudget),
			BudgetStatus: s.usageSvc.ResolveStatus(totalExpense, totalBudget),
		},
		StatusCounts: statusCounts,
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (s *dashboardService) ListProjects(ctx context.Context, filter DashboardProjectsFilter) ([]domain.ProjectUsageSummary, int, error) {
	items, err := s.usageSvc.GetUsageForProjects(ctx, domain.UsageFilter{
		ClientID:      filter.ClientID,
		ProjectStatus: filter.ProjectStatus,
	})
	if err != nil {
		return nil, 0, err
	}

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	filtered := make([]domain.ProjectUsageSummary, 0, len(items))
	for _, item := range items {
		if filter.BudgetStatus != nil && item.BudgetStatus != *filter.BudgetStatus {
			continue
		}
		if q != "" {
			nameMatch := strings.Contains(strings.ToLower(item.Name), q)
			codeMatch := item.Code != nil && strings.Contains(strings.ToLower(*item.Code), q)
			if !nameMatch && !codeMatch {
				continue
			}
		}
		filtered = append(filtered, item)
	}

	sortDashboardProjects(filtered, filter.Sort)

	total := len(filtered)
	if filter.Offset >= total {
		return []domain.ProjectUsageSummary{}, total, nil
	}
	end := filter.Offset + filter.Limit
	if filter.Limit <= 0 || end > total {
		end = total
	}
	return filtered[filter.Offset:end], total, nil
}

func (s *dashboardService) GetProjectBudgetSummary(ctx context.Context, projectID uuid.UUID) (ProjectBudgetSummaryResponse, error) {
	proj, err := s.projectRepo.GetByID(ctx, projectID)
	if err != nil {
		return ProjectBudgetSummaryResponse{}, err
	}
	usage, err := s.usageSvc.GetProjectUsage(ctx, projectID)
	if err != nil {
		return ProjectBudgetSummaryResponse{}, err
	}

	return ProjectBudgetSummaryResponse{
		ID:             proj.ProjectID,
		Code:           proj.Code,
		Name:           proj.Name,
		ClientName:     proj.ClientName,
		ContractAmount: proj.ContractAmount,
		Totals:         usage.Totals,
		Categories:     usage.Categories,
		Unbudgeted:     usage.Unbudgeted,
	}, nil
}

func sortDashboardProjects(items []domain.ProjectUsageSummary, sortBy string) {
	switch sortBy {
	case "percentage_asc":
		sort.SliceStable(items, func(i, j int) bool {
			pi, pj := items[i].Percentage, items[j].Percentage
			if pi == nil && pj == nil {
				return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
			}
			if pi == nil {
				return false
			}
			if pj == nil {
				return true
			}
			if *pi != *pj {
				return *pi < *pj
			}
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})
	case "name":
		sort.SliceStable(items, func(i, j int) bool {
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})
	case "budget_desc":
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].Budget != items[j].Budget {
				return items[i].Budget > items[j].Budget
			}
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})
	default: // percentage_desc
		sort.SliceStable(items, func(i, j int) bool {
			pi, pj := items[i].Percentage, items[j].Percentage
			if pi == nil && pj == nil {
				return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
			}
			if pi == nil {
				return false
			}
			if pj == nil {
				return true
			}
			if *pi != *pj {
				return *pi > *pj
			}
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})
	}
}
