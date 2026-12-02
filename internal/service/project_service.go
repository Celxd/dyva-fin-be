package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type projectService struct {
	repo       domain.ProjectRepository
}

// NewProjectService creates a ProjectService.
func NewProjectService(repo domain.ProjectRepository) domain.ProjectService {
	return &projectService{
		repo:       repo,
	}
}

func (s *projectService) ListProjects(ctx context.Context, filter domain.ProjectFilter) ([]domain.Project, int, error) {
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.Status != nil {
		st := strings.TrimSpace(*filter.Status)
		if st != "" && !domain.IsValidProjectStatus(st) {
			return nil, 0, fmt.Errorf("%w: invalid project status %q", domain.ErrUnprocessable, st)
		}
		filter.Status = &st
	}
	return s.repo.List(ctx, filter)
}

func (s *projectService) GetProject(ctx context.Context, id uuid.UUID) (domain.Project, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *projectService) CreateProject(ctx context.Context, input domain.CreateProjectInput) (domain.Project, error) {
	name := strings.TrimSpace(input.Name)
	if len(name) == 0 || len(name) > 255 {
		return domain.Project{}, fmt.Errorf("%w: project name must be between 1 and 255 characters", domain.ErrUnprocessable)
	}
	if input.ContractAmount != nil && *input.ContractAmount < 0 {
		return domain.Project{}, fmt.Errorf("%w: contract_amount must be >= 0", domain.ErrUnprocessable)
	}

	status := normalizeOptionalString(input.Status)
	if status != nil {
		trimmed := strings.TrimSpace(*status)
		if !domain.IsValidProjectStatus(trimmed) {
			return domain.Project{}, fmt.Errorf("%w: invalid project status %q", domain.ErrUnprocessable, trimmed)
		}
		status = &trimmed
	}

	approvedAt := normalizeOptionalString(input.ApprovedAt)
	startDate := normalizeOptionalString(input.StartDate)
	endDate := normalizeOptionalString(input.EndDate)
	if err := validateProjectDates(approvedAt, startDate, endDate); err != nil {
		return domain.Project{}, err
	}

	return s.repo.Create(ctx, domain.CreateProjectInput{
		ClientID:       input.ClientID,
		Code:           normalizeOptionalString(input.Code),
		Name:           name,
		Description:    normalizeOptionalString(input.Description),
		Status:         status,
		ContractAmount: input.ContractAmount,
		ApprovedAt:     approvedAt,
		StartDate:      startDate,
		EndDate:        endDate,
	})
}

func (s *projectService) UpdateProject(ctx context.Context, id uuid.UUID, input domain.UpdateProjectInput) (domain.Project, error) {
	current, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.Project{}, err
	}

	merged := domain.CreateProjectInput{
		ClientID:       current.ClientID,
		Code:           current.Code,
		Name:           current.Name,
		Description:    current.Description,
		Status:         current.Status,
		ContractAmount: current.ContractAmount,
		ApprovedAt:     current.ApprovedAt,
		StartDate:      current.StartDate,
		EndDate:        current.EndDate,
	}

	if input.Code != nil {
		merged.Code = normalizeOptionalString(input.Code)
	}
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if len(trimmed) == 0 || len(trimmed) > 255 {
			return domain.Project{}, fmt.Errorf("%w: project name must be between 1 and 255 characters", domain.ErrUnprocessable)
		}
		merged.Name = trimmed
	}
	if input.Description != nil {
		merged.Description = normalizeOptionalString(input.Description)
	}
	if input.Status != nil {
		st := strings.TrimSpace(*input.Status)
		if !domain.IsValidProjectStatus(st) {
			return domain.Project{}, fmt.Errorf("%w: invalid project status %q", domain.ErrUnprocessable, st)
		}
		merged.Status = &st
	}
	if input.ContractAmount != nil {
		if *input.ContractAmount < 0 {
			return domain.Project{}, fmt.Errorf("%w: contract_amount must be >= 0", domain.ErrUnprocessable)
		}
		merged.ContractAmount = input.ContractAmount
	}
	if input.ApprovedAt != nil {
		merged.ApprovedAt = normalizeOptionalString(input.ApprovedAt)
	}
	if input.StartDate != nil {
		merged.StartDate = normalizeOptionalString(input.StartDate)
	}
	if input.EndDate != nil {
		merged.EndDate = normalizeOptionalString(input.EndDate)
	}

	if err := validateProjectDates(merged.ApprovedAt, merged.StartDate, merged.EndDate); err != nil {
		return domain.Project{}, err
	}

	return s.repo.Update(ctx, id, merged)
}

func (s *projectService) DeleteProject(ctx context.Context, id uuid.UUID) error {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}

func validateProjectDates(approvedAt, startDate, endDate *string) error {
	if approvedAt != nil {
		if _, err := time.Parse("2006-01-02", *approvedAt); err != nil {
			return fmt.Errorf("%w: approved_at must be a valid YYYY-MM-DD date", domain.ErrUnprocessable)
		}
	}
	var startT, endT *time.Time
	if startDate != nil {
		t, err := time.Parse("2006-01-02", *startDate)
		if err != nil {
			return fmt.Errorf("%w: start_date must be a valid YYYY-MM-DD date", domain.ErrUnprocessable)
		}
		startT = &t
	}
	if endDate != nil {
		t, err := time.Parse("2006-01-02", *endDate)
		if err != nil {
			return fmt.Errorf("%w: end_date must be a valid YYYY-MM-DD date", domain.ErrUnprocessable)
		}
		endT = &t
	}
	if startT != nil && endT != nil && endT.Before(*startT) {
		return fmt.Errorf("%w: end_date must be on or after start_date", domain.ErrUnprocessable)
	}
	return nil
}

func normalizeOptionalString(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
