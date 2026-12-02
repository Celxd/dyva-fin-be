package service

import (
	"context"
	"fmt"
	"time"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

var jakartaLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*60*60)
	}
	return loc
}()

type terminService struct {
	repo        domain.TerminRepository
	projectRepo domain.ProjectRepository
	nowFn       func() time.Time
}

// NewTerminService creates a TerminService.
func NewTerminService(repo domain.TerminRepository, projectRepo domain.ProjectRepository) domain.TerminService {
	return &terminService{
		repo:        repo,
		projectRepo: projectRepo,
		nowFn:       time.Now,
	}
}

func (s *terminService) ListByProject(ctx context.Context, projectID uuid.UUID) ([]domain.Termin, error) {
	if _, err := s.projectRepo.GetByID(ctx, projectID); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Termin, 0, len(rows))
	for _, row := range rows {
		out = append(out, s.enrichTermin(row))
	}
	return out, nil
}

func (s *terminService) GetByID(ctx context.Context, id uuid.UUID) (domain.Termin, error) {
	row, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.Termin{}, err
	}
	return s.enrichTermin(row), nil
}

func (s *terminService) Create(ctx context.Context, input domain.CreateTerminInput) (domain.Termin, error) {
	if _, err := s.projectRepo.GetByID(ctx, input.ProjectID); err != nil {
		return domain.Termin{}, err
	}
	if input.Amount <= 0 {
		return domain.Termin{}, fmt.Errorf("%w: amount must be > 0", domain.ErrUnprocessable)
	}
	if _, err := time.Parse("2006-01-02", input.DueDate); err != nil {
		return domain.Termin{}, fmt.Errorf("%w: due_date must be a valid YYYY-MM-DD date", domain.ErrUnprocessable)
	}
	if input.SequenceNo != nil && *input.SequenceNo <= 0 {
		return domain.Termin{}, fmt.Errorf("%w: sequence_no must be > 0", domain.ErrUnprocessable)
	}

	row, err := s.repo.Create(ctx, domain.CreateTerminInput{
		ProjectID:  input.ProjectID,
		SequenceNo: input.SequenceNo,
		Label:      normalizeOptionalString(input.Label),
		Amount:     input.Amount,
		DueDate:    input.DueDate,
	})
	if err != nil {
		return domain.Termin{}, err
	}
	return s.enrichTermin(row), nil
}

func (s *terminService) Update(ctx context.Context, id uuid.UUID, input domain.UpdateTerminInput) (domain.Termin, error) {
	current, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.Termin{}, err
	}

	seqNo := current.SequenceNo
	if input.SequenceNo != nil {
		if *input.SequenceNo <= 0 {
			return domain.Termin{}, fmt.Errorf("%w: sequence_no must be > 0", domain.ErrUnprocessable)
		}
		seqNo = input.SequenceNo
	}

	label := current.Label
	if input.Label != nil {
		label = normalizeOptionalString(input.Label)
	}

	amount := current.Amount
	if input.Amount != nil {
		if *input.Amount <= 0 {
			return domain.Termin{}, fmt.Errorf("%w: amount must be > 0", domain.ErrUnprocessable)
		}
		if *input.Amount < current.PaidAmount {
			return domain.Termin{}, fmt.Errorf("%w: amount (%d) cannot be lower than paid_amount (%d)", domain.ErrUnprocessable, *input.Amount, current.PaidAmount)
		}
		amount = *input.Amount
	}

	dueDate := current.DueDate
	if input.DueDate != nil {
		if _, err := time.Parse("2006-01-02", *input.DueDate); err != nil {
			return domain.Termin{}, fmt.Errorf("%w: due_date must be a valid YYYY-MM-DD date", domain.ErrUnprocessable)
		}
		dueDate = *input.DueDate
	}

	isCancelled := current.IsCancelled
	if input.IsCancelled != nil {
		if *input.IsCancelled && !current.IsCancelled {
			count, err := s.repo.CountNonVoidTransactions(ctx, id)
			if err != nil {
				return domain.Termin{}, err
			}
			if count > 0 {
				return domain.Termin{}, fmt.Errorf("%w: cannot cancel termin with %d non-void transaction(s)", domain.ErrUnprocessable, count)
			}
		}
		isCancelled = *input.IsCancelled
	}

	updated, err := s.repo.Update(ctx, id, current.ProjectID, seqNo, label, amount, dueDate, isCancelled)
	if err != nil {
		return domain.Termin{}, err
	}
	return s.enrichTermin(updated), nil
}

func (s *terminService) enrichTermin(row domain.TerminRawRow) domain.Termin {
	remaining := row.Amount - row.PaidAmount

	var status domain.TerminPaymentStatus
	switch {
	case row.IsCancelled:
		status = domain.TerminStatusCancelled
	case row.PaidAmount >= row.Amount:
		status = domain.TerminStatusPaid
	case row.PaidAmount > 0:
		status = domain.TerminStatusPartial
	default:
		status = domain.TerminStatusUnpaid
	}

	todayJakarta := s.nowFn().In(jakartaLoc).Format("2006-01-02")
	isOverdue := !row.IsCancelled && status != domain.TerminStatusPaid && row.DueDate < todayJakarta

	return domain.Termin{
		TerminID:        row.TerminID,
		ProjectID:       row.ProjectID,
		SequenceNo:      row.SequenceNo,
		Label:           row.Label,
		Amount:          row.Amount,
		DueDate:         row.DueDate,
		IsCancelled:     row.IsCancelled,
		PaidAmount:      row.PaidAmount,
		RemainingAmount: remaining,
		PaymentStatus:   status,
		IsOverdue:       isOverdue,
	}
}
