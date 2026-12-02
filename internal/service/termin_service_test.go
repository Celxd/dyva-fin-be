package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type mockTerminRepo struct {
	listByProjectFn  func(ctx context.Context, projectID uuid.UUID) ([]domain.TerminRawRow, error)
	getByIDFn        func(ctx context.Context, id uuid.UUID) (domain.TerminRawRow, error)
	createFn         func(ctx context.Context, input domain.CreateTerminInput) (domain.TerminRawRow, error)
	updateFn         func(ctx context.Context, id uuid.UUID, projectID uuid.UUID, seqNo *int32, label *string, amount int64, dueDate string, isCancelled bool) (domain.TerminRawRow, error)
	countNonVoidTxFn func(ctx context.Context, terminID uuid.UUID) (int64, error)
}

func (m *mockTerminRepo) ListByProject(ctx context.Context, projectID uuid.UUID) ([]domain.TerminRawRow, error) {
	return m.listByProjectFn(ctx, projectID)
}
func (m *mockTerminRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.TerminRawRow, error) {
	return m.getByIDFn(ctx, id)
}
func (m *mockTerminRepo) Create(ctx context.Context, input domain.CreateTerminInput) (domain.TerminRawRow, error) {
	return m.createFn(ctx, input)
}
func (m *mockTerminRepo) Update(ctx context.Context, id uuid.UUID, projectID uuid.UUID, seqNo *int32, label *string, amount int64, dueDate string, isCancelled bool) (domain.TerminRawRow, error) {
	return m.updateFn(ctx, id, projectID, seqNo, label, amount, dueDate, isCancelled)
}
func (m *mockTerminRepo) CountNonVoidTransactions(ctx context.Context, terminID uuid.UUID) (int64, error) {
	return m.countNonVoidTxFn(ctx, terminID)
}

type mockProjectRepoForTermin struct {
	getByIDFn func(ctx context.Context, id uuid.UUID) (domain.Project, error)
}

func (m *mockProjectRepoForTermin) List(ctx context.Context, f domain.ProjectFilter) ([]domain.Project, int, error) {
	return nil, 0, nil
}
func (m *mockProjectRepoForTermin) GetByID(ctx context.Context, id uuid.UUID) (domain.Project, error) {
	return m.getByIDFn(ctx, id)
}
func (m *mockProjectRepoForTermin) Create(ctx context.Context, in domain.CreateProjectInput) (domain.Project, error) {
	return domain.Project{}, nil
}
func (m *mockProjectRepoForTermin) Update(ctx context.Context, id uuid.UUID, in domain.CreateProjectInput) (domain.Project, error) {
	return domain.Project{}, nil
}
func (m *mockProjectRepoForTermin) Delete(ctx context.Context, id uuid.UUID) error {
	return nil
}
func (m *mockProjectRepoForTermin) CountDependencies(ctx context.Context, id uuid.UUID) (domain.ProjectDependencies, error) {
	return domain.ProjectDependencies{}, nil
}

func TestTerminService_ComputedFieldsAndOverdueBoundary(t *testing.T) {
	projID := uuid.New()
	svc := &terminService{
		projectRepo: &mockProjectRepoForTermin{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Project, error) {
				return domain.Project{ProjectID: id}, nil
			},
		},
		repo: &mockTerminRepo{
			listByProjectFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.TerminRawRow, error) {
				return []domain.TerminRawRow{
					{TerminID: uuid.New(), ProjectID: projID, Amount: 1000, PaidAmount: 0, DueDate: "2026-12-01"},
					{TerminID: uuid.New(), ProjectID: projID, Amount: 1000, PaidAmount: 400, DueDate: "2026-12-02"},
					{TerminID: uuid.New(), ProjectID: projID, Amount: 1000, PaidAmount: 1200, DueDate: "2026-12-01"},
					{TerminID: uuid.New(), ProjectID: projID, Amount: 1000, PaidAmount: 0, DueDate: "2026-12-01", IsCancelled: true},
				}, nil
			},
		},
		nowFn: func() time.Time {
			return time.Date(2026, 12, 2, 10, 0, 0, 0, jakartaLoc)
		},
	}

	list, err := svc.ListByProject(context.Background(), projID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(list) != 4 {
		t.Fatalf("expected 4 items, got %d", len(list))
	}

	// Unpaid and due yesterday -> overdue
	if list[0].PaymentStatus != domain.TerminStatusUnpaid || !list[0].IsOverdue || list[0].RemainingAmount != 1000 {
		t.Fatalf("unexpected item[0]: %+v", list[0])
	}
	// Partial and due today -> NOT overdue
	if list[1].PaymentStatus != domain.TerminStatusPartial || list[1].IsOverdue || list[1].RemainingAmount != 600 {
		t.Fatalf("unexpected item[1]: %+v", list[1])
	}
	// Overpayment -> paid, NOT overdue, negative remaining
	if list[2].PaymentStatus != domain.TerminStatusPaid || list[2].IsOverdue || list[2].RemainingAmount != -200 {
		t.Fatalf("unexpected item[2]: %+v", list[2])
	}
	// Cancelled -> cancelled, NOT overdue
	if list[3].PaymentStatus != domain.TerminStatusCancelled || list[3].IsOverdue {
		t.Fatalf("unexpected item[3]: %+v", list[3])
	}
}

func TestTerminService_UpdateRules(t *testing.T) {
	terminID := uuid.New()
	projID := uuid.New()
	svc := &terminService{
		repo: &mockTerminRepo{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.TerminRawRow, error) {
				return domain.TerminRawRow{
					TerminID:   terminID,
					ProjectID:  projID,
					Amount:     1000,
					PaidAmount: 500,
					DueDate:    "2026-12-10",
				}, nil
			},
			countNonVoidTxFn: func(ctx context.Context, id uuid.UUID) (int64, error) {
				return 1, nil
			},
		},
		nowFn: time.Now,
	}

	lowAmt := int64(400)
	if _, err := svc.Update(context.Background(), terminID, domain.UpdateTerminInput{Amount: &lowAmt}); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable when amount < paid_amount, got %v", err)
	}

	cancel := true
	if _, err := svc.Update(context.Background(), terminID, domain.UpdateTerminInput{IsCancelled: &cancel}); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable when cancelling with non-void tx, got %v", err)
	}
}
