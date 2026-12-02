package service

import (
	"context"
	"errors"
	"fmt"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type budgetService struct {
	repo        domain.BudgetRepository
	projectRepo domain.ProjectRepository
	masterRepo  domain.MasterDataRepository
	usageSvc    domain.UsageService
}

// NewBudgetService creates a BudgetService.
func NewBudgetService(
	repo domain.BudgetRepository,
	projectRepo domain.ProjectRepository,
	masterRepo domain.MasterDataRepository,
	usageSvc domain.UsageService,
) domain.BudgetService {
	return &budgetService{
		repo:        repo,
		projectRepo: projectRepo,
		masterRepo:  masterRepo,
		usageSvc:    usageSvc,
	}
}

func (s *budgetService) GetProjectBudgets(ctx context.Context, projectID uuid.UUID) (domain.ProjectUsage, error) {
	if _, err := s.projectRepo.GetByID(ctx, projectID); err != nil {
		return domain.ProjectUsage{}, err
	}
	return s.usageSvc.GetProjectUsage(ctx, projectID)
}

func (s *budgetService) CreateBudgetLine(ctx context.Context, projectID uuid.UUID, input domain.BudgetLineInput) (domain.CategoryUsage, error) {
	if _, err := s.projectRepo.GetByID(ctx, projectID); err != nil {
		return domain.CategoryUsage{}, err
	}
	if err := s.validateCategoryAndAmount(ctx, input); err != nil {
		return domain.CategoryUsage{}, err
	}

	created, err := s.repo.CreateLine(ctx, projectID, input.CategoryID, input.BudgetAmount)
	if err != nil {
		return domain.CategoryUsage{}, err
	}
	return s.findCategoryUsage(ctx, projectID, created.CategoryID)
}

func (s *budgetService) UpdateBudgetLine(ctx context.Context, projectID, budgetID uuid.UUID, amount int64) (domain.CategoryUsage, error) {
	if _, err := s.projectRepo.GetByID(ctx, projectID); err != nil {
		return domain.CategoryUsage{}, err
	}
	if amount <= 0 {
		return domain.CategoryUsage{}, fmt.Errorf("%w: budget_amount must be > 0", domain.ErrUnprocessable)
	}

	line, err := s.repo.GetByID(ctx, budgetID)
	if err != nil {
		return domain.CategoryUsage{}, err
	}
	if line.ProjectID != projectID {
		return domain.CategoryUsage{}, domain.ErrNotFound
	}

	if _, err := s.repo.UpdateLineAmount(ctx, budgetID, amount); err != nil {
		return domain.CategoryUsage{}, err
	}
	return s.findCategoryUsage(ctx, projectID, line.CategoryID)
}

func (s *budgetService) DeleteBudgetLine(ctx context.Context, projectID, budgetID uuid.UUID) error {
	if _, err := s.projectRepo.GetByID(ctx, projectID); err != nil {
		return err
	}
	line, err := s.repo.GetByID(ctx, budgetID)
	if err != nil {
		return err
	}
	if line.ProjectID != projectID {
		return domain.ErrNotFound
	}

	count, err := s.repo.CountNonVoidTransactions(ctx, projectID, line.CategoryID)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("%w: cannot delete budget line because %d non-void transaction(s) exist in this category (deleting would turn spending into unbudgeted spend)", domain.ErrConflict, count)
	}

	return s.repo.DeleteLine(ctx, projectID, budgetID)
}

func (s *budgetService) UpsertBudgetLines(ctx context.Context, projectID uuid.UUID, lines []domain.BudgetLineInput) (domain.ProjectUsage, error) {
	if _, err := s.projectRepo.GetByID(ctx, projectID); err != nil {
		return domain.ProjectUsage{}, err
	}
	if len(lines) == 0 {
		return domain.ProjectUsage{}, fmt.Errorf("%w: at least one budget line is required", domain.ErrUnprocessable)
	}

	seen := make(map[uuid.UUID]struct{}, len(lines))
	for _, line := range lines {
		if _, dup := seen[line.CategoryID]; dup {
			return domain.ProjectUsage{}, fmt.Errorf("%w: duplicate category_id %s", domain.ErrUnprocessable, line.CategoryID)
		}
		seen[line.CategoryID] = struct{}{}
		if err := s.validateCategoryAndAmount(ctx, line); err != nil {
			return domain.ProjectUsage{}, err
		}
	}

	if err := s.repo.UpsertLinesTx(ctx, projectID, lines); err != nil {
		return domain.ProjectUsage{}, err
	}
	return s.usageSvc.GetProjectUsage(ctx, projectID)
}

func (s *budgetService) validateCategoryAndAmount(ctx context.Context, line domain.BudgetLineInput) error {
	if line.BudgetAmount <= 0 {
		return fmt.Errorf("%w: budget_amount must be > 0", domain.ErrUnprocessable)
	}
	cat, err := s.masterRepo.GetCategoryByID(ctx, line.CategoryID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return fmt.Errorf("%w: category %s does not exist", domain.ErrUnprocessable, line.CategoryID)
		}
		return err
	}
	if !cat.IsActive {
		return fmt.Errorf("%w: category %q is inactive", domain.ErrUnprocessable, cat.Name)
	}
	return nil
}

func (s *budgetService) findCategoryUsage(ctx context.Context, projectID, categoryID uuid.UUID) (domain.CategoryUsage, error) {
	usage, err := s.usageSvc.GetProjectUsage(ctx, projectID)
	if err != nil {
		return domain.CategoryUsage{}, err
	}
	for _, cat := range usage.Categories {
		if cat.CategoryID == categoryID {
			return cat, nil
		}
	}
	return domain.CategoryUsage{}, domain.ErrNotFound
}
