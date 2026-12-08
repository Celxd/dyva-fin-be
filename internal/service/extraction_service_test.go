package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository"

	"github.com/google/uuid"
)

type mockOpenAIClient struct {
	fn func(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error)
}

func (m *mockOpenAIClient) Extract(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error) {
	return m.fn(ctx, input)
}

func strPtr(s string) *string { return &s }

func TestExtractionService_CleanAndConfirmAndOwnership(t *testing.T) {
	projID := uuid.New()
	ownerID := uuid.New()
	otherUserID := uuid.New()
	venueCatID := uuid.New()
	docTotal := int64(20000000)

	projRepo := &mockProjectRepoForTermin{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Project, error) {
			return domain.Project{ProjectID: id}, nil
		},
	}
	masterRepo := &mockMasterDataRepo{
		listAllActiveCategoriesFn: func(ctx context.Context) ([]domain.Category, error) {
			return []domain.Category{{CategoryID: venueCatID, Name: "Venue", IsActive: true}}, nil
		},
		getCategoryByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Category, error) {
			if id == venueCatID {
				return domain.Category{CategoryID: venueCatID, Name: "Venue", IsActive: true}, nil
			}
			return domain.Category{}, domain.ErrNotFound
		},
	}
	budgetSvc := NewBudgetService(
		&mockBudgetRepo{
			upsertLinesTxFn: func(ctx context.Context, projectID uuid.UUID, lines []domain.BudgetLineInput) error {
				return nil
			},
		},
		projRepo,
		masterRepo,
		NewUsageService(&mockUsageRepo{
			budgetLinesFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectBudgetLineRow, error) {
				return []domain.ProjectBudgetLineRow{{ID: uuid.New(), ProjectID: projID, CategoryID: venueCatID, CategoryName: "Venue", BudgetAmount: 15000000}}, nil
			},
			expensesByCatFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectCategoryExpenseRow, error) {
				return nil, nil
			},
		}, config.BudgetThresholdConfig{Waspada: 70, Kritis: 90, Melebihi: 100}),
	)

	store := repository.NewInMemoryDraftStore(time.Hour)
	svc := NewExtractionService(
		projRepo,
		masterRepo,
		budgetSvc,
		store,
		&mockOpenAIClient{
			fn: func(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error) {
				// CSV is converted to text first; categories are passed to the AI.
				if input.Text == "" || len(input.File) != 0 || input.Kind != domain.ExtractionKindBudget {
					return domain.OpenAIExtractionResult{}, errors.New("unexpected input: CSV should be sent as text with kind budget")
				}
				if len(input.Categories) != 1 || input.Categories[0] != "Venue" {
					return domain.OpenAIExtractionResult{}, errors.New("unexpected categories")
				}
				return domain.OpenAIExtractionResult{
					Found: true,
					Lines: []domain.OpenAIExtractedLine{
						{SourceText: "Sewa venue 3 hari", Description: "Sewa venue", LineType: "item", SuggestedCategoryName: strPtr(" venue "), LineTotal: 15000000},
						{SourceText: "Dekorasi", Description: "Dekorasi", LineType: "item", SuggestedCategoryName: strPtr("Unknown"), LineTotal: 3000000},
					},
					DocumentTotal: &docTotal,
				}, nil
			},
		},
		config.ExtractionConfig{MaxFileMB: 10, MaxConcurrent: 2, MaxInputChars: 10000, DraftTTL: time.Hour},
		nil,
	).(*extractionService)

	csvContent := []byte("Item,Amount\nSewa venue 3 hari,15000000\nDekorasi,3000000\n")
	started, err := svc.StartExtraction(context.Background(), domain.ExtractionKindBudget, projID, ownerID, "budget.csv", csvContent)
	if err != nil {
		t.Fatalf("StartExtraction failed: %v", err)
	}
	svc.wg.Wait()

	// Non-owner gets ErrNotFound
	if _, err := svc.GetExtraction(context.Background(), started.ExtractionID, otherUserID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for non-owner, got %v", err)
	}

	draft, err := svc.GetExtraction(context.Background(), started.ExtractionID, ownerID)
	if err != nil {
		t.Fatalf("GetExtraction failed: %v", err)
	}
	if draft.Status != domain.ExtractionStatusDone || draft.SumOfLines != 18000000 || !draft.TotalMismatch {
		t.Fatalf("unexpected draft result: %+v", draft)
	}
	if draft.Lines[0].CategoryID == nil || *draft.Lines[0].CategoryID != venueCatID {
		t.Fatalf("expected matched venue category ID, got %+v", draft.Lines[0].CategoryID)
	}
	if draft.Lines[1].CategoryID != nil {
		t.Fatalf("expected nil category ID for unknown category, got %+v", draft.Lines[1].CategoryID)
	}
	if len(draft.Problems) != 2 {
		t.Fatalf("expected total-mismatch and uncategorized problems, got %v", draft.Problems)
	}

	// Confirm once succeeds
	usage, err := svc.ConfirmExtraction(context.Background(), started.ExtractionID, ownerID, []domain.BudgetLineInput{
		{CategoryID: venueCatID, BudgetAmount: 15000000},
	})
	if err != nil || usage.Totals.Budget != 15000000 {
		t.Fatalf("ConfirmExtraction failed: err=%v usage=%+v", err, usage)
	}

	// Second confirm returns ErrConflict
	if _, err := svc.ConfirmExtraction(context.Background(), started.ExtractionID, ownerID, []domain.BudgetLineInput{
		{CategoryID: venueCatID, BudgetAmount: 15000000},
	}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on double confirm, got %v", err)
	}
}

func newTestExtractionService(t *testing.T, ai domain.OpenAIExtractionClient, cfg config.ExtractionConfig) *extractionService {
	t.Helper()
	projRepo := &mockProjectRepoForTermin{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Project, error) {
			return domain.Project{ProjectID: id}, nil
		},
	}
	masterRepo := &mockMasterDataRepo{
		listAllActiveCategoriesFn: func(ctx context.Context) ([]domain.Category, error) {
			return []domain.Category{{CategoryID: uuid.New(), Name: "Konsumsi", IsActive: true}}, nil
		},
	}
	return NewExtractionService(projRepo, masterRepo, nil, repository.NewInMemoryDraftStore(time.Hour), ai, cfg, nil).(*extractionService)
}

func TestExtractionService_PhotoIsSentAsFileAndExpenseCannotBeConfirmed(t *testing.T) {
	var got domain.OpenAIExtractionInput
	svc := newTestExtractionService(t, &mockOpenAIClient{
		fn: func(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error) {
			got = input
			total := int64(45000)
			return domain.OpenAIExtractionResult{
				Found: true,
				Lines: []domain.OpenAIExtractedLine{
					{SourceText: "Nasi kotak 2 x 25.000", Description: "Nasi kotak", LineType: "item", Qty: floatPtr(2), UnitPrice: int64Ptr(25000), LineTotal: 50000, SuggestedCategoryName: strPtr("Konsumsi")},
					{SourceText: "Diskon", Description: "Diskon", LineType: "discount", LineTotal: -5000},
				},
				DocumentTotal: &total,
			}, nil
		},
	}, config.ExtractionConfig{MaxFileMB: 10, MaxConcurrent: 1, MaxInputChars: 10000, MaxPDFPages: 10})

	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	ownerID := uuid.New()
	started, err := svc.StartExtraction(context.Background(), domain.ExtractionKindExpense, uuid.New(), ownerID, "struk.png", png)
	if err != nil {
		t.Fatalf("StartExtraction failed: %v", err)
	}
	svc.wg.Wait()

	if got.MimeType != "image/png" || len(got.File) == 0 || got.Text != "" || got.Kind != domain.ExtractionKindExpense {
		t.Fatalf("photo should be sent as a file with kind expense, got mime=%q fileLen=%d text=%q kind=%q", got.MimeType, len(got.File), got.Text, got.Kind)
	}

	draft, err := svc.GetExtraction(context.Background(), started.ExtractionID, ownerID)
	if err != nil {
		t.Fatalf("GetExtraction failed: %v", err)
	}
	if draft.Status != domain.ExtractionStatusDone || draft.Kind != domain.ExtractionKindExpense || draft.SumOfLines != 45000 || draft.TotalMismatch {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if len(draft.Problems) != 0 {
		t.Fatalf("expected no problems, got %v", draft.Problems)
	}

	if _, err := svc.ConfirmExtraction(context.Background(), started.ExtractionID, ownerID, nil); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict when confirming an expense extraction, got %v", err)
	}
}

func TestExtractionService_RejectsUnknownKind(t *testing.T) {
	svc := newTestExtractionService(t, &mockOpenAIClient{}, config.ExtractionConfig{MaxFileMB: 10, MaxConcurrent: 1})
	_, err := svc.StartExtraction(context.Background(), "income", uuid.New(), uuid.New(), "a.csv", []byte("a,b\n"))
	if !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable, got %v", err)
	}
}

func TestCheckExtraction(t *testing.T) {
	catID := uuid.New()
	lines := []domain.ExtractionLine{
		{LineNo: 1, Description: "Semen", LineType: "item", Qty: floatPtr(10), UnitPrice: int64Ptr(65000), BudgetAmount: 600000, CategoryID: &catID},
		{LineNo: 2, Description: "Refund", LineType: "item", BudgetAmount: -1000, CategoryID: &catID},
		{LineNo: 3, Description: "Pasir", LineType: "item", BudgetAmount: 500000},
	}
	total := int64(1200000)
	problems := checkExtraction(domain.ExtractionKindBudget, true, lines, 1099000, &total, []string{"??? 12.5"})

	want := []string{"selisih Rp101.000", "10 x Rp65.000 = Rp650.000", "bernilai negatif", "tidak terbaca", "1 baris belum punya kategori"}
	if len(problems) != len(want) {
		t.Fatalf("expected %d problems, got %d: %v", len(want), len(problems), problems)
	}
	for i, w := range want {
		if !strings.Contains(problems[i], w) {
			t.Errorf("problem %d = %q, want it to contain %q", i, problems[i], w)
		}
	}

	notFound := checkExtraction(domain.ExtractionKindExpense, false, nil, 0, nil, nil)
	if len(notFound) != 1 || !strings.Contains(notFound[0], "pengeluaran") {
		t.Fatalf("expected a not-found problem, got %v", notFound)
	}
}

func TestFormatRupiah(t *testing.T) {
	cases := map[int64]string{0: "Rp0", 999: "Rp999", 1000: "Rp1.000", 1500000: "Rp1.500.000", -25000: "-Rp25.000"}
	for in, want := range cases {
		if got := formatRupiah(in); got != want {
			t.Errorf("formatRupiah(%d) = %q, want %q", in, got, want)
		}
	}
}

func floatPtr(f float64) *float64 { return &f }
func int64Ptr(i int64) *int64     { return &i }
