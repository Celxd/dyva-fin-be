package service

import (
	"context"
	"errors"
	"testing"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type mockBudgetRepo struct {
	getByIDFn        func(ctx context.Context, id uuid.UUID) (domain.BudgetLine, error)
	getByProjCatFn   func(ctx context.Context, projectID, categoryID uuid.UUID) (domain.BudgetLine, error)
	createLineFn     func(ctx context.Context, projectID, categoryID uuid.UUID, amount int64) (domain.BudgetLine, error)
	updateAmountFn   func(ctx context.Context, id uuid.UUID, amount int64) (domain.BudgetLine, error)
	deleteLineFn     func(ctx context.Context, projectID, budgetID uuid.UUID) error
	countNonVoidTxFn func(ctx context.Context, projectID, categoryID uuid.UUID) (int64, error)
	upsertLinesTxFn  func(ctx context.Context, projectID uuid.UUID, lines []domain.BudgetLineInput) error
}

func (m *mockBudgetRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.BudgetLine, error) {
	return m.getByIDFn(ctx, id)
}
func (m *mockBudgetRepo) GetByProjectAndCategory(ctx context.Context, projectID, categoryID uuid.UUID) (domain.BudgetLine, error) {
	return m.getByProjCatFn(ctx, projectID, categoryID)
}
func (m *mockBudgetRepo) CreateLine(ctx context.Context, projectID, categoryID uuid.UUID, amount int64) (domain.BudgetLine, error) {
	return m.createLineFn(ctx, projectID, categoryID, amount)
}
func (m *mockBudgetRepo) UpdateLineAmount(ctx context.Context, id uuid.UUID, amount int64) (domain.BudgetLine, error) {
	return m.updateAmountFn(ctx, id, amount)
}
func (m *mockBudgetRepo) DeleteLine(ctx context.Context, projectID, budgetID uuid.UUID) error {
	return m.deleteLineFn(ctx, projectID, budgetID)
}
func (m *mockBudgetRepo) CountNonVoidTransactions(ctx context.Context, projectID, categoryID uuid.UUID) (int64, error) {
	return m.countNonVoidTxFn(ctx, projectID, categoryID)
}
func (m *mockBudgetRepo) UpsertLinesTx(ctx context.Context, projectID uuid.UUID, lines []domain.BudgetLineInput) error {
	return m.upsertLinesTxFn(ctx, projectID, lines)
}

func TestBudgetService_UpsertBudgetLines_AllOrNothingAndInactiveCategory(t *testing.T) {
	projID := uuid.New()
	activeCat := uuid.New()
	inactiveCat := uuid.New()

	projRepo := &mockProjectRepoForTermin{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Project, error) {
			return domain.Project{ProjectID: id}, nil
		},
	}
	masterRepo := &mockMasterDataRepo{
		getCategoryByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Category, error) {
			if id == activeCat {
				return domain.Category{CategoryID: activeCat, Name: "Venue", IsActive: true}, nil
			}
			if id == inactiveCat {
				return domain.Category{CategoryID: inactiveCat, Name: "Old", IsActive: false}, nil
			}
			return domain.Category{}, domain.ErrNotFound
		},
	}

	upsertCalled := false
	budgetRepo := &mockBudgetRepo{
		upsertLinesTxFn: func(ctx context.Context, projectID uuid.UUID, lines []domain.BudgetLineInput) error {
			upsertCalled = true
			return nil
		},
	}
	usageSvc := NewUsageService(&mockUsageRepo{
		budgetLinesFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectBudgetLineRow, error) {
			return []domain.ProjectBudgetLineRow{{ID: uuid.New(), ProjectID: projID, CategoryID: activeCat, CategoryName: "Venue", BudgetAmount: 5000}}, nil
		},
		expensesByCatFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectCategoryExpenseRow, error) {
			return nil, nil
		},
	}, config.BudgetThresholdConfig{Waspada: 70, Kritis: 90, Melebihi: 100})

	svc := NewBudgetService(budgetRepo, projRepo, masterRepo, usageSvc)

	// One invalid (inactive) line prevents UpsertLinesTx from running
	_, err := svc.UpsertBudgetLines(context.Background(), projID, []domain.BudgetLineInput{
		{CategoryID: activeCat, BudgetAmount: 5000},
		{CategoryID: inactiveCat, BudgetAmount: 1000},
	})
	if !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable for inactive category, got %v", err)
	}
	if upsertCalled {
		t.Fatal("expected UpsertLinesTx not to be called when validation fails")
	}

	// Valid upsert succeeds
	usage, err := svc.UpsertBudgetLines(context.Background(), projID, []domain.BudgetLineInput{
		{CategoryID: activeCat, BudgetAmount: 5000},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !upsertCalled || usage.Totals.Budget != 5000 {
		t.Fatalf("unexpected upsert result: called=%v totals=%+v", upsertCalled, usage.Totals)
	}
}

func TestBudgetService_DeleteBlockedByTransactions(t *testing.T) {
	projID := uuid.New()
	budgetID := uuid.New()
	catID := uuid.New()

	svc := NewBudgetService(
		&mockBudgetRepo{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.BudgetLine, error) {
				return domain.BudgetLine{ID: budgetID, ProjectID: projID, CategoryID: catID}, nil
			},
			countNonVoidTxFn: func(ctx context.Context, pID, cID uuid.UUID) (int64, error) {
				return 3, nil
			},
		},
		&mockProjectRepoForTermin{
			getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Project, error) {
				return domain.Project{ProjectID: id}, nil
			},
		},
		&mockMasterDataRepo{},
		nil,
	)

	if err := svc.DeleteBudgetLine(context.Background(), projID, budgetID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict when deleting budget with transactions, got %v", err)
	}
}
