package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository/sqlc"

	"github.com/google/uuid"
)

type projectRepository struct {
	db      *sql.DB
	queries *sqlc.Queries
}

// NewProjectRepository creates a ProjectRepository backed by PostgreSQL & sqlc.
func NewProjectRepository(db *sql.DB) domain.ProjectRepository {
	return &projectRepository{
		db:      db,
		queries: sqlc.New(db),
	}
}

func (r *projectRepository) List(ctx context.Context, filter domain.ProjectFilter) ([]domain.Project, int, error) {
	clientID := uuidPtrToNullUUID(filter.ClientID)
	status := stringPtrToNullString(filter.Status)
	q := stringToNullString(filter.Query)

	total, err := r.queries.CountProjects(ctx, sqlc.CountProjectsParams{
		ClientID: clientID,
		Status:   status,
		Q:        q,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count projects: %w", err)
	}

	rows, err := r.queries.ListProjects(ctx, sqlc.ListProjectsParams{
		Limit:    int32(filter.Limit),
		Offset:   int32(filter.Offset),
		ClientID: clientID,
		Status:   status,
		Q:        q,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list projects: %w", err)
	}

	out := make([]domain.Project, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Project{
			ProjectID:      row.ProjectID,
			ClientID:       nullUUIDToUUID(row.ClientID),
			ClientName:     nullStringValue(row.ClientName),
			Code:           nullStringToString(row.Code),
			Name:           row.Name,
			Description:    nullStringToString(row.Description),
			Status:         nullStringToString(row.Status),
			ContractAmount: nullInt64ToInt64(row.ContractAmount),
			ApprovedAt:     nullTimeToDateString(row.ApprovedAt),
			StartDate:      nullTimeToDateString(row.StartDate),
			EndDate:        nullTimeToDateString(row.EndDate),
			CreatedAt:      nullTimeToPtr(row.CreatedAt),
			UpdatedAt:      nullTimeToPtr(row.UpdatedAt),
		})
	}
	return out, int(total), nil
}

func (r *projectRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.Project, error) {
	row, err := r.queries.GetProjectByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Project{}, domain.ErrNotFound
		}
		return domain.Project{}, fmt.Errorf("get project by id: %w", err)
	}
	return domain.Project{
		ProjectID:      row.ProjectID,
		ClientID:       nullUUIDToUUID(row.ClientID),
		ClientName:     nullStringValue(row.ClientName),
		Code:           nullStringToString(row.Code),
		Name:           row.Name,
		Description:    nullStringToString(row.Description),
		Status:         nullStringToString(row.Status),
		ContractAmount: nullInt64ToInt64(row.ContractAmount),
		ApprovedAt:     nullTimeToDateString(row.ApprovedAt),
		StartDate:      nullTimeToDateString(row.StartDate),
		EndDate:        nullTimeToDateString(row.EndDate),
		CreatedAt:      nullTimeToPtr(row.CreatedAt),
		UpdatedAt:      nullTimeToPtr(row.UpdatedAt),
	}, nil
}

func (r *projectRepository) Create(ctx context.Context, input domain.CreateProjectInput) (domain.Project, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Project{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	qtx := r.queries.WithTx(tx)

	approvedAt, err := parseOptionalDate(input.ApprovedAt)
	if err != nil {
		return domain.Project{}, err
	}
	startDate, err := parseOptionalDate(input.StartDate)
	if err != nil {
		return domain.Project{}, err
	}
	endDate, err := parseOptionalDate(input.EndDate)
	if err != nil {
		return domain.Project{}, err
	}

	row, err := qtx.CreateProject(ctx, sqlc.CreateProjectParams{
		ClientID:       uuidPtrToNullUUID(input.ClientID),
		Code:           stringPtrToNullString(input.Code),
		Name:           input.Name,
		Description:    stringPtrToNullString(input.Description),
		Status:         stringPtrToNullString(input.Status),
		ContractAmount: int64PtrToNullInt64(input.ContractAmount),
		ApprovedAt:     approvedAt,
		StartDate:      startDate,
		EndDate:        endDate,
	})
	if err != nil {
		return domain.Project{}, fmt.Errorf("create project: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return domain.Project{}, fmt.Errorf("commit create project: %w", err)
	}

	return r.GetByID(ctx, row.ProjectID)
}

func (r *projectRepository) Update(ctx context.Context, id uuid.UUID, input domain.CreateProjectInput) (domain.Project, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Project{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	qtx := r.queries.WithTx(tx)

	approvedAt, err := parseOptionalDate(input.ApprovedAt)
	if err != nil {
		return domain.Project{}, err
	}
	startDate, err := parseOptionalDate(input.StartDate)
	if err != nil {
		return domain.Project{}, err
	}
	endDate, err := parseOptionalDate(input.EndDate)
	if err != nil {
		return domain.Project{}, err
	}

	row, err := qtx.UpdateProject(ctx, sqlc.UpdateProjectParams{
		ProjectID:      id,
		ClientID:       uuidPtrToNullUUID(input.ClientID),
		Code:           stringPtrToNullString(input.Code),
		Name:           input.Name,
		Description:    stringPtrToNullString(input.Description),
		Status:         stringPtrToNullString(input.Status),
		ContractAmount: int64PtrToNullInt64(input.ContractAmount),
		ApprovedAt:     approvedAt,
		StartDate:      startDate,
		EndDate:        endDate,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Project{}, domain.ErrNotFound
		}
		return domain.Project{}, fmt.Errorf("update project: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return domain.Project{}, fmt.Errorf("commit update project: %w", err)
	}

	return r.GetByID(ctx, row.ProjectID)
}

func (r *projectRepository) Delete(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.DeleteProject(ctx, id)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func parseOptionalDate(v *string) (sql.NullTime, error) {
	if v == nil || *v == "" {
		return sql.NullTime{}, nil
	}
	t, err := time.Parse("2006-01-02", *v)
	if err != nil {
		return sql.NullTime{}, fmt.Errorf("%w: invalid date %q, expected YYYY-MM-DD", domain.ErrUnprocessable, *v)
	}
	return sql.NullTime{Time: t, Valid: true}, nil
}

func nullTimeToDateString(v sql.NullTime) *string {
	if !v.Valid {
		return nil
	}
	s := v.Time.Format("2006-01-02")
	return &s
}

func nullTimeToPtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}

func nullUUIDToUUID(v uuid.NullUUID) *uuid.UUID {
	if !v.Valid {
		return nil
	}
	return &v.UUID
}

func nullInt64ToInt64(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

func int64PtrToNullInt64(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func nullStringValue(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

func uuidPtrToNullUUID(v *uuid.UUID) uuid.NullUUID {
	if v == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *v, Valid: true}
}

func stringToNullString(v string) sql.NullString {
	if v == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: v, Valid: true}
}

func stringPtrToNullString(v *string) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *v, Valid: true}
}