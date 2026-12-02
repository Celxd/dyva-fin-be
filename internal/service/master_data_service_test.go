package service

import (
	"context"
	"errors"
	"testing"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type mockMasterDataRepo struct {
	listCategoriesFn             func(ctx context.Context, filter domain.CategoryFilter) ([]domain.Category, int, error)
	listAllActiveCategoriesFn    func(ctx context.Context) ([]domain.Category, error)
	getCategoryByIDFn            func(ctx context.Context, id uuid.UUID) (domain.Category, error)
	getCategoryByNameInsensFn    func(ctx context.Context, name string) (domain.Category, error)
	createCategoryFn             func(ctx context.Context, name string, isActive bool) (domain.Category, error)
	updateCategoryFn             func(ctx context.Context, id uuid.UUID, name string, isActive bool) (domain.Category, error)
	listVendorsFn                func(ctx context.Context, filter domain.VendorFilter) ([]domain.Vendor, int, error)
	getVendorByIDFn              func(ctx context.Context, id uuid.UUID) (domain.Vendor, error)
	createVendorFn               func(ctx context.Context, input domain.CreateVendorInput) (domain.Vendor, error)
	updateVendorFn               func(ctx context.Context, id uuid.UUID, input domain.CreateVendorInput) (domain.Vendor, error)
	deleteVendorFn               func(ctx context.Context, id uuid.UUID) error
	countTransactionsByVendorFn  func(ctx context.Context, id uuid.UUID) (int64, error)
	listClientsFn                func(ctx context.Context, filter domain.ClientFilter) ([]domain.Client, int, error)
	getClientByIDFn              func(ctx context.Context, id uuid.UUID) (domain.Client, error)
	createClientFn               func(ctx context.Context, input domain.CreateClientInput) (domain.Client, error)
	updateClientFn               func(ctx context.Context, id uuid.UUID, input domain.CreateClientInput) (domain.Client, error)
	deleteClientFn               func(ctx context.Context, id uuid.UUID) error
	countProjectsByClientFn      func(ctx context.Context, id uuid.UUID) (int64, error)
}

func (m *mockMasterDataRepo) ListCategories(ctx context.Context, f domain.CategoryFilter) ([]domain.Category, int, error) {
	return m.listCategoriesFn(ctx, f)
}
func (m *mockMasterDataRepo) ListAllActiveCategories(ctx context.Context) ([]domain.Category, error) {
	return m.listAllActiveCategoriesFn(ctx)
}
func (m *mockMasterDataRepo) GetCategoryByID(ctx context.Context, id uuid.UUID) (domain.Category, error) {
	return m.getCategoryByIDFn(ctx, id)
}
func (m *mockMasterDataRepo) GetCategoryByNameInsensitive(ctx context.Context, name string) (domain.Category, error) {
	return m.getCategoryByNameInsensFn(ctx, name)
}
func (m *mockMasterDataRepo) CreateCategory(ctx context.Context, name string, isActive bool) (domain.Category, error) {
	return m.createCategoryFn(ctx, name, isActive)
}
func (m *mockMasterDataRepo) UpdateCategory(ctx context.Context, id uuid.UUID, name string, isActive bool) (domain.Category, error) {
	return m.updateCategoryFn(ctx, id, name, isActive)
}
func (m *mockMasterDataRepo) ListVendors(ctx context.Context, f domain.VendorFilter) ([]domain.Vendor, int, error) {
	return m.listVendorsFn(ctx, f)
}
func (m *mockMasterDataRepo) GetVendorByID(ctx context.Context, id uuid.UUID) (domain.Vendor, error) {
	return m.getVendorByIDFn(ctx, id)
}
func (m *mockMasterDataRepo) CreateVendor(ctx context.Context, input domain.CreateVendorInput) (domain.Vendor, error) {
	return m.createVendorFn(ctx, input)
}
func (m *mockMasterDataRepo) UpdateVendor(ctx context.Context, id uuid.UUID, input domain.CreateVendorInput) (domain.Vendor, error) {
	return m.updateVendorFn(ctx, id, input)
}
func (m *mockMasterDataRepo) DeleteVendor(ctx context.Context, id uuid.UUID) error {
	return m.deleteVendorFn(ctx, id)
}
func (m *mockMasterDataRepo) CountTransactionsByVendor(ctx context.Context, id uuid.UUID) (int64, error) {
	return m.countTransactionsByVendorFn(ctx, id)
}
func (m *mockMasterDataRepo) ListClients(ctx context.Context, f domain.ClientFilter) ([]domain.Client, int, error) {
	return m.listClientsFn(ctx, f)
}
func (m *mockMasterDataRepo) GetClientByID(ctx context.Context, id uuid.UUID) (domain.Client, error) {
	return m.getClientByIDFn(ctx, id)
}
func (m *mockMasterDataRepo) CreateClient(ctx context.Context, input domain.CreateClientInput) (domain.Client, error) {
	return m.createClientFn(ctx, input)
}
func (m *mockMasterDataRepo) UpdateClient(ctx context.Context, id uuid.UUID, input domain.CreateClientInput) (domain.Client, error) {
	return m.updateClientFn(ctx, id, input)
}
func (m *mockMasterDataRepo) DeleteClient(ctx context.Context, id uuid.UUID) error {
	return m.deleteClientFn(ctx, id)
}
func (m *mockMasterDataRepo) CountProjectsByClient(ctx context.Context, id uuid.UUID) (int64, error) {
	return m.countProjectsByClientFn(ctx, id)
}

func TestMasterDataService_CategoryCreateDuplicateAndTrim(t *testing.T) {
	existingID := uuid.New()
	repo := &mockMasterDataRepo{
		getCategoryByNameInsensFn: func(ctx context.Context, name string) (domain.Category, error) {
			if name == "Venue" {
				return domain.Category{CategoryID: existingID, Name: "venue"}, nil
			}
			return domain.Category{}, domain.ErrNotFound
		},
		createCategoryFn: func(ctx context.Context, name string, isActive bool) (domain.Category, error) {
			return domain.Category{CategoryID: uuid.New(), Name: name, IsActive: isActive}, nil
		},
	}

	svc := NewMasterDataService(repo)

	if _, err := svc.CreateCategory(context.Background(), domain.CreateCategoryInput{Name: "  Venue  "}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate category, got %v", err)
	}

	created, err := svc.CreateCategory(context.Background(), domain.CreateCategoryInput{Name: "  Catering  "})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if created.Name != "Catering" || !created.IsActive {
		t.Fatalf("unexpected created category: %+v", created)
	}
}

func TestMasterDataService_VendorEmptyOptionalStringsBecomeNil(t *testing.T) {
	var saved domain.CreateVendorInput
	repo := &mockMasterDataRepo{
		createVendorFn: func(ctx context.Context, input domain.CreateVendorInput) (domain.Vendor, error) {
			saved = input
			return domain.Vendor{VendorID: uuid.New(), Name: input.Name}, nil
		},
	}
	svc := NewMasterDataService(repo)
	empty := "   "
	bank := " 1234567890 "
	if _, err := svc.CreateVendor(context.Background(), domain.CreateVendorInput{
		Name:        "  PT Vendor  ",
		Contact:     &empty,
		BankAccount: &bank,
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.Name != "PT Vendor" {
		t.Fatalf("expected trimmed name, got %q", saved.Name)
	}
	if saved.Contact != nil {
		t.Fatalf("expected nil contact for whitespace input, got %v", *saved.Contact)
	}
	if saved.BankAccount == nil || *saved.BankAccount != "1234567890" {
		t.Fatalf("expected trimmed bank account, got %v", saved.BankAccount)
	}
}

func TestMasterDataService_DeleteBlockedByReferences(t *testing.T) {
	id := uuid.New()
	repo := &mockMasterDataRepo{
		getVendorByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Vendor, error) {
			return domain.Vendor{VendorID: id, Name: "V"}, nil
		},
		countTransactionsByVendorFn: func(ctx context.Context, id uuid.UUID) (int64, error) {
			return 2, nil
		},
		getClientByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Client, error) {
			return domain.Client{ClientID: id, Name: "C"}, nil
		},
		countProjectsByClientFn: func(ctx context.Context, id uuid.UUID) (int64, error) {
			return 1, nil
		},
	}
	svc := NewMasterDataService(repo)

	if err := svc.DeleteVendor(context.Background(), id); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on vendor delete, got %v", err)
	}
	if err := svc.DeleteClient(context.Background(), id); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on client delete, got %v", err)
	}
}
