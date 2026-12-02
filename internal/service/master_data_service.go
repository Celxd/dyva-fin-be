package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type masterDataService struct {
	repo domain.MasterDataRepository
}

// NewMasterDataService creates a MasterDataService.
func NewMasterDataService(repo domain.MasterDataRepository) domain.MasterDataService {
	return &masterDataService{repo: repo}
}

func (s *masterDataService) ListCategories(ctx context.Context, filter domain.CategoryFilter) ([]domain.Category, int, error) {
	filter.Query = strings.TrimSpace(filter.Query)
	return s.repo.ListCategories(ctx, filter)
}

func (s *masterDataService) GetCategory(ctx context.Context, id uuid.UUID) (domain.Category, error) {
	return s.repo.GetCategoryByID(ctx, id)
}

func (s *masterDataService) CreateCategory(ctx context.Context, input domain.CreateCategoryInput) (domain.Category, error) {
	name := strings.TrimSpace(input.Name)
	if len(name) == 0 || len(name) > 255 {
		return domain.Category{}, fmt.Errorf("%w: category name must be between 1 and 255 characters", domain.ErrUnprocessable)
	}

	existing, err := s.repo.GetCategoryByNameInsensitive(ctx, name)
	if err == nil && existing.CategoryID != uuid.Nil {
		return domain.Category{}, fmt.Errorf("%w: category with this name already exists", domain.ErrConflict)
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.Category{}, err
	}

	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	return s.repo.CreateCategory(ctx, name, isActive)
}

func (s *masterDataService) UpdateCategory(ctx context.Context, id uuid.UUID, input domain.UpdateCategoryInput) (domain.Category, error) {
	current, err := s.repo.GetCategoryByID(ctx, id)
	if err != nil {
		return domain.Category{}, err
	}

	name := current.Name
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if len(trimmed) == 0 || len(trimmed) > 255 {
			return domain.Category{}, fmt.Errorf("%w: category name must be between 1 and 255 characters", domain.ErrUnprocessable)
		}
		existing, err := s.repo.GetCategoryByNameInsensitive(ctx, trimmed)
		if err == nil && existing.CategoryID != id {
			return domain.Category{}, fmt.Errorf("%w: category with this name already exists", domain.ErrConflict)
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return domain.Category{}, err
		}
		name = trimmed
	}

	isActive := current.IsActive
	if input.IsActive != nil {
		isActive = *input.IsActive
	}

	return s.repo.UpdateCategory(ctx, id, name, isActive)
}

func (s *masterDataService) ListVendors(ctx context.Context, filter domain.VendorFilter) ([]domain.Vendor, int, error) {
	filter.Query = strings.TrimSpace(filter.Query)
	return s.repo.ListVendors(ctx, filter)
}

func (s *masterDataService) GetVendor(ctx context.Context, id uuid.UUID) (domain.Vendor, error) {
	return s.repo.GetVendorByID(ctx, id)
}

func (s *masterDataService) CreateVendor(ctx context.Context, input domain.CreateVendorInput) (domain.Vendor, error) {
	name := strings.TrimSpace(input.Name)
	if len(name) == 0 || len(name) > 255 {
		return domain.Vendor{}, fmt.Errorf("%w: vendor name must be between 1 and 255 characters", domain.ErrUnprocessable)
	}
	return s.repo.CreateVendor(ctx, domain.CreateVendorInput{
		Name:        name,
		Contact:     normalizeOptionalString(input.Contact),
		BankAccount: normalizeOptionalString(input.BankAccount),
		Notes:       normalizeOptionalString(input.Notes),
	})
}

func (s *masterDataService) UpdateVendor(ctx context.Context, id uuid.UUID, input domain.UpdateVendorInput) (domain.Vendor, error) {
	current, err := s.repo.GetVendorByID(ctx, id)
	if err != nil {
		return domain.Vendor{}, err
	}

	merged := domain.CreateVendorInput{
		Name:        current.Name,
		Contact:     current.Contact,
		BankAccount: current.BankAccount,
		Notes:       current.Notes,
	}
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if len(trimmed) == 0 || len(trimmed) > 255 {
			return domain.Vendor{}, fmt.Errorf("%w: vendor name must be between 1 and 255 characters", domain.ErrUnprocessable)
		}
		merged.Name = trimmed
	}
	if input.Contact != nil {
		merged.Contact = normalizeOptionalString(input.Contact)
	}
	if input.BankAccount != nil {
		merged.BankAccount = normalizeOptionalString(input.BankAccount)
	}
	if input.Notes != nil {
		merged.Notes = normalizeOptionalString(input.Notes)
	}

	return s.repo.UpdateVendor(ctx, id, merged)
}

func (s *masterDataService) DeleteVendor(ctx context.Context, id uuid.UUID) error {
	if _, err := s.repo.GetVendorByID(ctx, id); err != nil {
		return err
	}
	count, err := s.repo.CountTransactionsByVendor(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("%w: vendor is referenced by %d transaction(s)", domain.ErrConflict, count)
	}
	return s.repo.DeleteVendor(ctx, id)
}

func (s *masterDataService) ListClients(ctx context.Context, filter domain.ClientFilter) ([]domain.Client, int, error) {
	filter.Query = strings.TrimSpace(filter.Query)
	return s.repo.ListClients(ctx, filter)
}

func (s *masterDataService) GetClient(ctx context.Context, id uuid.UUID) (domain.Client, error) {
	return s.repo.GetClientByID(ctx, id)
}

func (s *masterDataService) CreateClient(ctx context.Context, input domain.CreateClientInput) (domain.Client, error) {
	name := strings.TrimSpace(input.Name)
	if len(name) == 0 || len(name) > 255 {
		return domain.Client{}, fmt.Errorf("%w: client name must be between 1 and 255 characters", domain.ErrUnprocessable)
	}
	return s.repo.CreateClient(ctx, domain.CreateClientInput{
		Name:    name,
		Contact: normalizeOptionalString(input.Contact),
	})
}

func (s *masterDataService) UpdateClient(ctx context.Context, id uuid.UUID, input domain.UpdateClientInput) (domain.Client, error) {
	current, err := s.repo.GetClientByID(ctx, id)
	if err != nil {
		return domain.Client{}, err
	}

	merged := domain.CreateClientInput{
		Name:    current.Name,
		Contact: current.Contact,
	}
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if len(trimmed) == 0 || len(trimmed) > 255 {
			return domain.Client{}, fmt.Errorf("%w: client name must be between 1 and 255 characters", domain.ErrUnprocessable)
		}
		merged.Name = trimmed
	}
	if input.Contact != nil {
		merged.Contact = normalizeOptionalString(input.Contact)
	}

	return s.repo.UpdateClient(ctx, id, merged)
}

func (s *masterDataService) DeleteClient(ctx context.Context, id uuid.UUID) error {
	if _, err := s.repo.GetClientByID(ctx, id); err != nil {
		return err
	}
	count, err := s.repo.CountProjectsByClient(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("%w: client has %d project(s)", domain.ErrConflict, count)
	}
	return s.repo.DeleteClient(ctx, id)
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
