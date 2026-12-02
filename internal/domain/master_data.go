package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Category represents a budget/expense category.
type Category struct {
	CategoryID uuid.UUID `json:"category_id"`
	Name       string    `json:"name"`
	IsActive   bool      `json:"is_active"`
}

// CategoryFilter holds filter & pagination parameters for listing categories.
type CategoryFilter struct {
	Active *bool
	Query  string
	Limit  int
	Offset int
}

// CreateCategoryInput holds validated data to create a category.
type CreateCategoryInput struct {
	Name     string
	IsActive *bool
}

// UpdateCategoryInput holds partial update data for a category.
type UpdateCategoryInput struct {
	Name     *string
	IsActive *bool
}

// Vendor represents a supplier or payee.
type Vendor struct {
	VendorID    uuid.UUID `json:"vendor_id"`
	Name        string    `json:"name"`
	Contact     *string   `json:"contact"`
	BankAccount *string   `json:"bank_account"`
	Notes       *string   `json:"notes"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// VendorFilter holds filter & pagination parameters for listing vendors.
type VendorFilter struct {
	Query  string
	Limit  int
	Offset int
}

// CreateVendorInput holds data to create a vendor.
type CreateVendorInput struct {
	Name        string
	Contact     *string
	BankAccount *string
	Notes       *string
}

// UpdateVendorInput holds partial update data for a vendor.
type UpdateVendorInput struct {
	Name        *string
	Contact     *string
	BankAccount *string
	Notes       *string
}

// Client represents a customer who owns projects.
type Client struct {
	ClientID  uuid.UUID `json:"client_id"`
	Name      string    `json:"name"`
	Contact   *string   `json:"contact"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ClientFilter holds filter & pagination parameters for listing clients.
type ClientFilter struct {
	Query  string
	Limit  int
	Offset int
}

// CreateClientInput holds data to create a client.
type CreateClientInput struct {
	Name    string
	Contact *string
}

// UpdateClientInput holds partial update data for a client.
type UpdateClientInput struct {
	Name    *string
	Contact *string
}

// MasterDataRepository defines persistence operations for categories, vendors, and clients.
type MasterDataRepository interface {
	ListCategories(ctx context.Context, filter CategoryFilter) ([]Category, int, error)
	ListAllActiveCategories(ctx context.Context) ([]Category, error)
	GetCategoryByID(ctx context.Context, id uuid.UUID) (Category, error)
	GetCategoryByNameInsensitive(ctx context.Context, name string) (Category, error)
	CreateCategory(ctx context.Context, name string, isActive bool) (Category, error)
	UpdateCategory(ctx context.Context, id uuid.UUID, name string, isActive bool) (Category, error)

	ListVendors(ctx context.Context, filter VendorFilter) ([]Vendor, int, error)
	GetVendorByID(ctx context.Context, id uuid.UUID) (Vendor, error)
	CreateVendor(ctx context.Context, input CreateVendorInput) (Vendor, error)
	UpdateVendor(ctx context.Context, id uuid.UUID, input CreateVendorInput) (Vendor, error)
	DeleteVendor(ctx context.Context, id uuid.UUID) error
	CountTransactionsByVendor(ctx context.Context, id uuid.UUID) (int64, error)

	ListClients(ctx context.Context, filter ClientFilter) ([]Client, int, error)
	GetClientByID(ctx context.Context, id uuid.UUID) (Client, error)
	CreateClient(ctx context.Context, input CreateClientInput) (Client, error)
	UpdateClient(ctx context.Context, id uuid.UUID, input CreateClientInput) (Client, error)
	DeleteClient(ctx context.Context, id uuid.UUID) error
	CountProjectsByClient(ctx context.Context, id uuid.UUID) (int64, error)
}

// MasterDataService defines business operations for categories, vendors, and clients.
type MasterDataService interface {
	ListCategories(ctx context.Context, filter CategoryFilter) ([]Category, int, error)
	GetCategory(ctx context.Context, id uuid.UUID) (Category, error)
	CreateCategory(ctx context.Context, input CreateCategoryInput) (Category, error)
	UpdateCategory(ctx context.Context, id uuid.UUID, input UpdateCategoryInput) (Category, error)

	ListVendors(ctx context.Context, filter VendorFilter) ([]Vendor, int, error)
	GetVendor(ctx context.Context, id uuid.UUID) (Vendor, error)
	CreateVendor(ctx context.Context, input CreateVendorInput) (Vendor, error)
	UpdateVendor(ctx context.Context, id uuid.UUID, input UpdateVendorInput) (Vendor, error)
	DeleteVendor(ctx context.Context, id uuid.UUID) error

	ListClients(ctx context.Context, filter ClientFilter) ([]Client, int, error)
	GetClient(ctx context.Context, id uuid.UUID) (Client, error)
	CreateClient(ctx context.Context, input CreateClientInput) (Client, error)
	UpdateClient(ctx context.Context, id uuid.UUID, input UpdateClientInput) (Client, error)
	DeleteClient(ctx context.Context, id uuid.UUID) error
}
