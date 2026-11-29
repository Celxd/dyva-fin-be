package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository/sqlc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type userRepository struct {
	queries *sqlc.Queries
}

func NewUserRepository(db sqlc.DBTX) domain.UserRepository {
	return &userRepository{
		queries: sqlc.New(db),
	}
}

func (r *userRepository) Create(ctx context.Context, user domain.User) (domain.User, error) {
	role := sql.NullString{String: user.Role, Valid: user.Role != ""}
	row, err := r.queries.CreateUser(ctx, sqlc.CreateUserParams{
		Name:         user.Name,
		Email:        user.Email,
		PasswordHash: user.PasswordHash,
		Role:         role,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.User{}, domain.ErrConflict
		}
		return domain.User{}, fmt.Errorf("create user: %w", err)
	}

	created := domain.User{
		ID:    row.UserID,
		Name:  row.Name,
		Email: row.Email,
	}
	if row.Role.Valid {
		created.Role = row.Role.String
	}
	return created, nil
}

func (r *userRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	row, err := r.queries.GetById(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.User{}, domain.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("get user by id: %w", err)
	}

	return domain.User{
		ID:    row.UserID,
		Name:  row.Name,
		Email: row.Email,
	}, nil
}

func (r *userRepository) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	row, err := r.queries.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.User{}, domain.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("get user by email: %w", err)
	}

	user := domain.User{
		ID:           row.UserID,
		Name:         row.Name,
		Email:        row.Email,
		PasswordHash: row.PasswordHash,
	}
	if row.Role.Valid {
		user.Role = row.Role.String
	}
	return user, nil
}
