package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository/sqlc"

	"github.com/google/uuid"
)

type masterDataRepository struct {
	queries *sqlc.Queries
}

// NewMasterDataRepository creates a MasterDataRepository backed by sqlc.
func NewMasterDataRepository(db sqlc.DBTX) domain.MasterDataRepository {
	return &masterDataRepository{
		queries: sqlc.New(db),
	}
}

func (r *masterDataRepository) ListCategories(ctx context.Context, filter domain.CategoryFilter) ([]domain.Category, int, error) {
	active := boolPtrToNullBool(filter.Active)
	q := stringToNullString(filter.Query)

	total, err := r.queries.CountCategories(ctx, sqlc.CountCategoriesParams{
		Active: active,
		Q:      q,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count categories: %w", err)
	}

	rows, err := r.queries.ListCategories(ctx, sqlc.ListCategoriesParams{
		Limit:  int32(filter.Limit),
		Offset: int32(filter.Offset),
		Active: active,
		Q:      q,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list categories: %w", err)
	}

	out := make([]domain.Category, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Category{
			CategoryID: row.CategoryID,
			Name:       row.Name,
			IsActive:   row.IsActive,
		})
	}
	return out, int(total), nil
}

func (r *masterDataRepository) ListAllActiveCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := r.queries.ListAllActiveCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list all active categories: %w", err)
	}
	out := make([]domain.Category, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Category{
			CategoryID: row.CategoryID,
			Name:       row.Name,
			IsActive:   row.IsActive,
		})
	}
	return out, nil
}

func (r *masterDataRepository) GetCategoryByID(ctx context.Context, id uuid.UUID) (domain.Category, error) {
	row, err := r.queries.GetCategoryByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Category{}, domain.ErrNotFound
		}
		return domain.Category{}, fmt.Errorf("get category by id: %w", err)
	}
	return domain.Category{
		CategoryID: row.CategoryID,
		Name:       row.Name,
		IsActive:   row.IsActive,
	}, nil
}

func (r *masterDataRepository) GetCategoryByNameInsensitive(ctx context.Context, name string) (domain.Category, error) {
	row, err := r.queries.GetCategoryByNameInsensitive(ctx, name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Category{}, domain.ErrNotFound
		}
		return domain.Category{}, fmt.Errorf("get category by name: %w", err)
	}
	return domain.Category{
		CategoryID: row.CategoryID,
		Name:       row.Name,
		IsActive:   row.IsActive,
	}, nil
}

func (r *masterDataRepository) CreateCategory(ctx context.Context, name string, isActive bool) (domain.Category, error) {
	row, err := r.queries.CreateCategory(ctx, sqlc.CreateCategoryParams{
		Name:     name,
		IsActive: isActive,
	})
	if err != nil {
		return domain.Category{}, fmt.Errorf("create category: %w", err)
	}
	return domain.Category{
		CategoryID: row.CategoryID,
		Name:       row.Name,
		IsActive:   row.IsActive,
	}, nil
}

func (r *masterDataRepository) UpdateCategory(ctx context.Context, id uuid.UUID, name string, isActive bool) (domain.Category, error) {
	row, err := r.queries.UpdateCategory(ctx, sqlc.UpdateCategoryParams{
		CategoryID: id,
		Name:       name,
		IsActive:   isActive,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Category{}, domain.ErrNotFound
		}
		return domain.Category{}, fmt.Errorf("update category: %w", err)
	}
	return domain.Category{
		CategoryID: row.CategoryID,
		Name:       row.Name,
		IsActive:   row.IsActive,
	}, nil
}

func (r *masterDataRepository) ListVendors(ctx context.Context, filter domain.VendorFilter) ([]domain.Vendor, int, error) {
	q := stringToNullString(filter.Query)
	total, err := r.queries.CountVendors(ctx, q)
	if err != nil {
		return nil, 0, fmt.Errorf("count vendors: %w", err)
	}

	rows, err := r.queries.ListVendors(ctx, sqlc.ListVendorsParams{
		Limit:  int32(filter.Limit),
		Offset: int32(filter.Offset),
		Q:      q,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list vendors: %w", err)
	}

	out := make([]domain.Vendor, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapVendor(row))
	}
	return out, int(total), nil
}

func (r *masterDataRepository) GetVendorByID(ctx context.Context, id uuid.UUID) (domain.Vendor, error) {
	row, err := r.queries.GetVendorByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Vendor{}, domain.ErrNotFound
		}
		return domain.Vendor{}, fmt.Errorf("get vendor by id: %w", err)
	}
	return mapVendor(row), nil
}

func (r *masterDataRepository) CreateVendor(ctx context.Context, input domain.CreateVendorInput) (domain.Vendor, error) {
	row, err := r.queries.CreateVendor(ctx, sqlc.CreateVendorParams{
		Name:        input.Name,
		Contact:     stringPtrToNullString(input.Contact),
		BankAccount: stringPtrToNullString(input.BankAccount),
		Notes:       stringPtrToNullString(input.Notes),
	})
	if err != nil {
		return domain.Vendor{}, fmt.Errorf("create vendor: %w", err)
	}
	return mapVendor(row), nil
}

func (r *masterDataRepository) UpdateVendor(ctx context.Context, id uuid.UUID, input domain.CreateVendorInput) (domain.Vendor, error) {
	row, err := r.queries.UpdateVendor(ctx, sqlc.UpdateVendorParams{
		VendorID:    id,
		Name:        input.Name,
		Contact:     stringPtrToNullString(input.Contact),
		BankAccount: stringPtrToNullString(input.BankAccount),
		Notes:       stringPtrToNullString(input.Notes),
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Vendor{}, domain.ErrNotFound
		}
		return domain.Vendor{}, fmt.Errorf("update vendor: %w", err)
	}
	return mapVendor(row), nil
}

func (r *masterDataRepository) DeleteVendor(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.DeleteVendor(ctx, id)
	if err != nil {
		return fmt.Errorf("delete vendor: %w", err)
	}
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *masterDataRepository) CountTransactionsByVendor(ctx context.Context, id uuid.UUID) (int64, error) {
	count, err := r.queries.CountTransactionsByVendor(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("count transactions by vendor: %w", err)
	}
	return count, nil
}

func (r *masterDataRepository) ListClients(ctx context.Context, filter domain.ClientFilter) ([]domain.Client, int, error) {
	q := stringToNullString(filter.Query)
	total, err := r.queries.CountClients(ctx, q)
	if err != nil {
		return nil, 0, fmt.Errorf("count clients: %w", err)
	}

	rows, err := r.queries.ListClients(ctx, sqlc.ListClientsParams{
		Limit:  int32(filter.Limit),
		Offset: int32(filter.Offset),
		Q:      q,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list clients: %w", err)
	}

	out := make([]domain.Client, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapClient(row))
	}
	return out, int(total), nil
}

func (r *masterDataRepository) GetClientByID(ctx context.Context, id uuid.UUID) (domain.Client, error) {
	row, err := r.queries.GetClientByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Client{}, domain.ErrNotFound
		}
		return domain.Client{}, fmt.Errorf("get client by id: %w", err)
	}
	return mapClient(row), nil
}

func (r *masterDataRepository) CreateClient(ctx context.Context, input domain.CreateClientInput) (domain.Client, error) {
	row, err := r.queries.CreateClient(ctx, sqlc.CreateClientParams{
		Name:    input.Name,
		Contact: stringPtrToNullString(input.Contact),
	})
	if err != nil {
		return domain.Client{}, fmt.Errorf("create client: %w", err)
	}
	return mapClient(row), nil
}

func (r *masterDataRepository) UpdateClient(ctx context.Context, id uuid.UUID, input domain.CreateClientInput) (domain.Client, error) {
	row, err := r.queries.UpdateClient(ctx, sqlc.UpdateClientParams{
		ClientID: id,
		Name:     input.Name,
		Contact:  stringPtrToNullString(input.Contact),
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Client{}, domain.ErrNotFound
		}
		return domain.Client{}, fmt.Errorf("update client: %w", err)
	}
	return mapClient(row), nil
}

func (r *masterDataRepository) DeleteClient(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.DeleteClient(ctx, id)
	if err != nil {
		return fmt.Errorf("delete client: %w", err)
	}
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *masterDataRepository) CountProjectsByClient(ctx context.Context, id uuid.UUID) (int64, error) {
	count, err := r.queries.CountProjectsByClient(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("count projects by client: %w", err)
	}
	return count, nil
}

func mapVendor(row sqlc.Vendor) domain.Vendor {
	return domain.Vendor{
		VendorID:    row.VendorID,
		Name:        row.Name,
		Contact:     nullStringToString(row.Contact),
		BankAccount: nullStringToString(row.BankAccount),
		Notes:       nullStringToString(row.Notes),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func mapClient(row sqlc.Client) domain.Client {
	return domain.Client{
		ClientID:  row.ClientID,
		Name:      row.Name,
		Contact:   nullStringToString(row.Contact),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func stringPtrToNullString(v *string) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *v, Valid: true}
}

func stringToNullString(v string) sql.NullString {
	if v == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: v, Valid: true}
}

func boolPtrToNullBool(v *bool) sql.NullBool {
	if v == nil {
		return sql.NullBool{}
	}
	return sql.NullBool{Bool: *v, Valid: true}
}
