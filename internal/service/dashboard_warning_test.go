package service

import (
	"context"
	"testing"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

func TestDashboardService_SummaryAndNullPercentageSort(t *testing.T) {
	p1, p2, p3 := uuid.New(), uuid.New(), uuid.New()
	c1 := uuid.New()

	usageSvc := NewUsageService(&mockUsageRepo{
		usageForProjFn: func(ctx context.Context, filter domain.UsageFilter) ([]domain.ProjectUsageRawRow, error) {
			return []domain.ProjectUsageRawRow{
				{ProjectID: p1, Name: "Alpha", ClientID: c1, ClientName: "C1", Budget: 1000, Expense: 500, HasBudget: true},
				{ProjectID: p2, Name: "Beta", ClientID: c1, ClientName: "C1", Budget: 1000, Expense: 950, HasBudget: true},
				{ProjectID: p3, Name: "Gamma", ClientID: c1, ClientName: "C1", Budget: 0, Expense: 200, HasBudget: false},
			}, nil
		},
	}, config.BudgetThresholdConfig{Waspada: 70, Kritis: 90, Melebihi: 100})

	dashSvc := NewDashboardService(usageSvc, &mockProjectRepoForTermin{})

	summary, err := dashSvc.GetSummary(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("GetSummary failed: %v", err)
	}
	if summary.ProjectsCount != 3 || summary.ProjectsWithBudget != 2 {
		t.Fatalf("unexpected project counts: %+v", summary)
	}
	if summary.Totals.Budget != 2000 || summary.Totals.Expense != 1650 {
		t.Fatalf("unexpected totals: %+v", summary.Totals)
	}
	if summary.StatusCounts["aman"] != 1 || summary.StatusCounts["kritis"] != 1 || summary.StatusCounts["no_budget"] != 1 {
		t.Fatalf("unexpected status_counts: %+v", summary.StatusCounts)
	}

	// Sort percentage_desc: Beta (95%), Alpha (50%), Gamma (null last)
	listDesc, total, err := dashSvc.ListProjects(context.Background(), DashboardProjectsFilter{Sort: "percentage_desc", Limit: 20})
	if err != nil || total != 3 {
		t.Fatalf("ListProjects failed: err=%v total=%d", err, total)
	}
	if listDesc[0].ProjectID != p2 || listDesc[1].ProjectID != p1 || listDesc[2].ProjectID != p3 {
		t.Fatalf("unexpected percentage_desc order: %v, %v, %v", listDesc[0].Name, listDesc[1].Name, listDesc[2].Name)
	}

	// Sort percentage_asc: Alpha (50%), Beta (95%), Gamma (null last)
	listAsc, _, err := dashSvc.ListProjects(context.Background(), DashboardProjectsFilter{Sort: "percentage_asc", Limit: 20})
	if err != nil {
		t.Fatalf("ListProjects asc failed: %v", err)
	}
	if listAsc[0].ProjectID != p1 || listAsc[1].ProjectID != p2 || listAsc[2].ProjectID != p3 {
		t.Fatalf("unexpected percentage_asc order: %v, %v, %v", listAsc[0].Name, listAsc[1].Name, listAsc[2].Name)
	}
}

func TestWarningService_ExcludeAmanSortAndSummaryMatchesList(t *testing.T) {
	p1 := uuid.New()
	usageSvc := NewUsageService(&mockUsageRepo{
		allBudgetLinesFn: func(ctx context.Context, filter domain.UsageFilter) ([]domain.BudgetLineRawRow, error) {
			return []domain.BudgetLineRawRow{
				{ProjectID: p1, ProjectName: "Event", CategoryID: uuid.New(), CategoryName: "Safe", BudgetAmount: 1000, Expense: 500},
				{ProjectID: p1, ProjectName: "Event", CategoryID: uuid.New(), CategoryName: "Waspada", BudgetAmount: 1000, Expense: 700},
				{ProjectID: p1, ProjectName: "Event", CategoryID: uuid.New(), CategoryName: "Kritis", BudgetAmount: 1000, Expense: 900},
				{ProjectID: p1, ProjectName: "Event", CategoryID: uuid.New(), CategoryName: "Over", BudgetAmount: 1000, Expense: 1200},
				{ProjectID: p1, ProjectName: "Event", CategoryID: uuid.New(), CategoryName: "Unbudgeted", BudgetAmount: 0, Expense: 300},
			}, nil
		},
	}, config.BudgetThresholdConfig{Waspada: 70, Kritis: 90, Melebihi: 100})

	warnSvc := NewWarningService(usageSvc)
	items, total, err := warnSvc.ListWarnings(context.Background(), WarningFilter{Limit: 20})
	if err != nil {
		t.Fatalf("ListWarnings failed: %v", err)
	}
	if total != 4 || len(items) != 4 {
		t.Fatalf("expected 4 warnings (aman excluded), got total=%d len=%d", total, len(items))
	}
	if items[0].Level != domain.BudgetStatusMelebihi ||
		items[1].Level != domain.BudgetStatusKritis ||
		items[2].Level != domain.BudgetStatusWaspada ||
		items[3].Level != domain.BudgetStatusNoBudget {
		t.Fatalf("unexpected warning sort order: %s, %s, %s, %s", items[0].Level, items[1].Level, items[2].Level, items[3].Level)
	}

	summary, err := warnSvc.GetSummary(context.Background(), WarningFilter{})
	if err != nil {
		t.Fatalf("GetSummary failed: %v", err)
	}
	if summary.Total != total {
		t.Fatalf("summary total (%d) != list total (%d)", summary.Total, total)
	}
}
