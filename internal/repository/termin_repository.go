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

type terminRepository struct {
	db      *sql.DB
	queries *sqlc.Queries
}

// NewTerminRepository creates a TerminRepository backed by PostgreSQL & sqlc.
func NewTerminRepository(db *sql.DB) domain.TerminRepository {
	return &terminRepository{
		db:      db,
		queries: sqlc.New(db),
	}
}

func (r *terminRepository) ListByProject(ctx context.Context, projectID uuid.UUID) ([]domain.TerminRawRow, error) {
	rows, err := r.queries.ListTerminsByProject(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("list termins by project: %w", err)
	}
	out := make([]domain.TerminRawRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.TerminRawRow{
			TerminID:    row.TerminID,
			ProjectID:   row.ProjectID,
			SequenceNo:  nullInt32ToPtr(row.SequenceNo),
			Label:       nullStringToString(row.Label),
			Amount:      row.Amount,
			DueDate:     row.DueDate.Format("2006-01-02"),
			IsCancelled: row.IsCancelled,
			PaidAmount:  row.PaidAmount,
		})
	}
	return out, nil
}

func (r *terminRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.TerminRawRow, error) {
	row, err := r.queries.GetTerminByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.TerminRawRow{}, domain.ErrNotFound
		}
		return domain.TerminRawRow{}, fmt.Errorf("get termin by id: %w", err)
	}
	return domain.TerminRawRow{
		TerminID:    row.TerminID,
		ProjectID:   row.ProjectID,
		SequenceNo:  nullInt32ToPtr(row.SequenceNo),
		Label:       nullStringToString(row.Label),
		Amount:      row.Amount,
		DueDate:     row.DueDate.Format("2006-01-02"),
		IsCancelled: row.IsCancelled,
		PaidAmount:  row.PaidAmount,
	}, nil
}

func (r *terminRepository) Create(ctx context.Context, input domain.CreateTerminInput) (domain.TerminRawRow, error) {
	dueDate, err := time.Parse("2006-01-02", input.DueDate)
	if err != nil {
		return domain.TerminRawRow{}, fmt.Errorf("%w: invalid due_date, expected YYYY-MM-DD", domain.ErrUnprocessable)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.TerminRawRow{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	qtx := r.queries.WithTx(tx)

	var seqNo int32
	if input.SequenceNo == nil {
		maxSeq, err := qtx.GetMaxTerminSequenceNo(ctx, input.ProjectID)
		if err != nil {
			return domain.TerminRawRow{}, fmt.Errorf("get max sequence no: %w", err)
		}
		seqNo = maxSeq + 1
	} else {
		seqNo = *input.SequenceNo
		if _, err := qtx.GetTerminByProjectAndSequence(ctx, sqlc.GetTerminByProjectAndSequenceParams{
			ProjectID:  input.ProjectID,
			SequenceNo: sql.NullInt32{Int32: seqNo, Valid: true},
		}); err == nil {
			return domain.TerminRawRow{}, fmt.Errorf("%w: sequence_no %d already exists in project", domain.ErrConflict, seqNo)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return domain.TerminRawRow{}, fmt.Errorf("check sequence_no: %w", err)
		}
	}

	id, err := qtx.CreateTermin(ctx, sqlc.CreateTerminParams{
		ProjectID:  input.ProjectID,
		SequenceNo: sql.NullInt32{Int32: seqNo, Valid: true},
		Label:      stringPtrToNullString(input.Label),
		Amount:     input.Amount,
		DueDate:    dueDate,
	})
	if err != nil {
		return domain.TerminRawRow{}, fmt.Errorf("create termin: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return domain.TerminRawRow{}, fmt.Errorf("commit create termin: %w", err)
	}

	return r.GetByID(ctx, id)
}

func (r *terminRepository) Update(ctx context.Context, id uuid.UUID, projectID uuid.UUID, seqNo *int32, label *string, amount int64, dueDateStr string, isCancelled bool) (domain.TerminRawRow, error) {
	dueDate, err := time.Parse("2006-01-02", dueDateStr)
	if err != nil {
		return domain.TerminRawRow{}, fmt.Errorf("%w: invalid due_date, expected YYYY-MM-DD", domain.ErrUnprocessable)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.TerminRawRow{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	qtx := r.queries.WithTx(tx)

	if seqNo != nil {
		existingID, err := qtx.GetTerminByProjectAndSequence(ctx, sqlc.GetTerminByProjectAndSequenceParams{
			ProjectID:  projectID,
			SequenceNo: sql.NullInt32{Int32: *seqNo, Valid: true},
		})
		if err == nil && existingID != id {
			return domain.TerminRawRow{}, fmt.Errorf("%w: sequence_no %d already exists in project", domain.ErrConflict, *seqNo)
		} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return domain.TerminRawRow{}, fmt.Errorf("check sequence_no: %w", err)
		}
	}

	_, err = qtx.UpdateTermin(ctx, sqlc.UpdateTerminParams{
		TerminID:    id,
		SequenceNo:  int32PtrToNullInt32(seqNo),
		Label:       stringPtrToNullString(label),
		Amount:      amount,
		DueDate:     dueDate,
		IsCancelled: sql.NullBool{Bool: isCancelled, Valid: true},
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.TerminRawRow{}, domain.ErrNotFound
		}
		return domain.TerminRawRow{}, fmt.Errorf("update termin: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return domain.TerminRawRow{}, fmt.Errorf("commit update termin: %w", err)
	}

	return r.GetByID(ctx, id)
}

func (r *terminRepository) CountNonVoidTransactions(ctx context.Context, terminID uuid.UUID) (int64, error) {
	count, err := r.queries.CountNonVoidTransactionsByTermin(ctx, terminID)
	if err != nil {
		return 0, fmt.Errorf("count non-void transactions by termin: %w", err)
	}
	return count, nil
}

func nullInt32ToPtr(v sql.NullInt32) *int32 {
	if !v.Valid {
		return nil
	}
	val := v.Int32
	return &val
}

func int32PtrToNullInt32(v *int32) sql.NullInt32 {
	if v == nil {
		return sql.NullInt32{}
	}
	return sql.NullInt32{Int32: *v, Valid: true}
}
