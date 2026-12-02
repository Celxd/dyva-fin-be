package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

// WarningFilter holds filter parameters for warning list & summary.
type WarningFilter struct {
	ProjectID     *uuid.UUID
	CategoryID    *uuid.UUID
	Levels        []domain.BudgetStatus
	ProjectStatus *string
	Limit         int
	Offset        int
}

// WarningSummaryResponse is the payload for GET /warnings/summary.
type WarningSummaryResponse struct {
	Total       int            `json:"total"`
	ByLevel     map[string]int `json:"by_level"`
	GeneratedAt string         `json:"generated_at"`
}

// WarningService provides computed threshold warnings backed by UsageService.
type WarningService interface {
	ListWarnings(ctx context.Context, filter WarningFilter) ([]domain.BudgetLineUsage, int, error)
	GetSummary(ctx context.Context, filter WarningFilter) (WarningSummaryResponse, error)
	GetThresholds() config.BudgetThresholdConfig
}

type warningService struct {
	usageSvc domain.UsageService
}

// NewWarningService creates a WarningService.
func NewWarningService(usageSvc domain.UsageService) WarningService {
	return &warningService{usageSvc: usageSvc}
}

func (s *warningService) GetThresholds() config.BudgetThresholdConfig {
	return s.usageSvc.GetThresholds()
}

func (s *warningService) ListWarnings(ctx context.Context, filter WarningFilter) ([]domain.BudgetLineUsage, int, error) {
	items, err := s.filteredWarnings(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	sortWarnings(items)

	total := len(items)
	if filter.Offset >= total {
		return []domain.BudgetLineUsage{}, total, nil
	}
	end := filter.Offset + filter.Limit
	if filter.Limit <= 0 || end > total {
		end = total
	}
	return items[filter.Offset:end], total, nil
}

func (s *warningService) GetSummary(ctx context.Context, filter WarningFilter) (WarningSummaryResponse, error) {
	items, err := s.filteredWarnings(ctx, filter)
	if err != nil {
		return WarningSummaryResponse{}, err
	}

	byLevel := map[string]int{
		string(domain.BudgetStatusWaspada):  0,
		string(domain.BudgetStatusKritis):   0,
		string(domain.BudgetStatusMelebihi): 0,
		string(domain.BudgetStatusNoBudget): 0,
	}
	for _, item := range items {
		byLevel[string(item.Level)]++
	}

	return WarningSummaryResponse{
		Total:       len(items),
		ByLevel:     byLevel,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (s *warningService) filteredWarnings(ctx context.Context, filter WarningFilter) ([]domain.BudgetLineUsage, error) {
	var projectIDs []uuid.UUID
	if filter.ProjectID != nil {
		projectIDs = []uuid.UUID{*filter.ProjectID}
	}

	lines, err := s.usageSvc.GetBudgetLines(ctx, domain.UsageFilter{
		ProjectIDs:    projectIDs,
		ProjectStatus: filter.ProjectStatus,
		CategoryID:    filter.CategoryID,
	})
	if err != nil {
		return nil, err
	}

	allowedLevels := make(map[domain.BudgetStatus]struct{}, len(filter.Levels))
	for _, lvl := range filter.Levels {
		allowedLevels[lvl] = struct{}{}
	}

	out := make([]domain.BudgetLineUsage, 0, len(lines))
	for _, line := range lines {
		if line.Level == domain.BudgetStatusAman {
			continue
		}
		if len(allowedLevels) > 0 {
			if _, ok := allowedLevels[line.Level]; !ok {
				continue
			}
		}
		out = append(out, line)
	}
	return out, nil
}

func warningSeverityRank(level domain.BudgetStatus) int {
	switch level {
	case domain.BudgetStatusMelebihi:
		return 0
	case domain.BudgetStatusKritis:
		return 1
	case domain.BudgetStatusWaspada:
		return 2
	case domain.BudgetStatusNoBudget:
		return 3
	default:
		return 4
	}
}

func sortWarnings(items []domain.BudgetLineUsage) {
	sort.SliceStable(items, func(i, j int) bool {
		ri, rj := warningSeverityRank(items[i].Level), warningSeverityRank(items[j].Level)
		if ri != rj {
			return ri < rj
		}
		pi, pj := items[i].Percentage, items[j].Percentage
		if pi != nil && pj != nil && *pi != *pj {
			return *pi > *pj
		}
		if (pi == nil) != (pj == nil) {
			return pi != nil
		}
		return strings.ToLower(items[i].ProjectName) < strings.ToLower(items[j].ProjectName)
	})
}
