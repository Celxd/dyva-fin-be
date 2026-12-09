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

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

// ---------- test doubles ----------

type extProjectRepo struct {
	getByIDFn func(ctx context.Context, id int32) (domain.Project, error)
}

func (m *extProjectRepo) List(ctx context.Context, filter domain.ProjectFilter) ([]domain.Project, int, error) {
	return nil, 0, nil
}
func (m *extProjectRepo) GetByID(ctx context.Context, id int32) (domain.Project, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return domain.Project{ProjectID: id}, nil
}
func (m *extProjectRepo) Create(ctx context.Context, input domain.CreateProjectInput) (domain.Project, error) {
	return domain.Project{}, nil
}
func (m *extProjectRepo) Update(ctx context.Context, id int32, input domain.CreateProjectInput) (domain.Project, error) {
	return domain.Project{}, nil
}
func (m *extProjectRepo) Delete(ctx context.Context, id int32) error { return nil }

type extTransactionService struct {
	created  []domain.CreateTransactionInput
	deleted  []uuid.UUID
	failOnNo int // fail when creating the n-th transaction (1-based); 0 = never
}

func (m *extTransactionService) GetTransactionDetail(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
	return domain.Transaction{}, nil
}
func (m *extTransactionService) GetTransactionByProject(ctx context.Context, projectID int32, limit, offset int) ([]domain.Transaction, int, error) {
	return nil, 0, nil
}
func (m *extTransactionService) CreateTransaction(ctx context.Context, input domain.CreateTransactionInput) (domain.Transaction, error) {
	if m.failOnNo > 0 && len(m.created)+1 == m.failOnNo {
		return domain.Transaction{}, errors.New("database unavailable")
	}
	m.created = append(m.created, input)
	return domain.Transaction{
		TransactionID:   uuid.New(),
		ProjectID:       input.ProjectID,
		Direction:       input.Direction,
		Stage:           input.Stage,
		Amount:          input.Amount,
		Description:     input.Description,
		TransactionDate: input.TransactionDate,
	}, nil
}
func (m *extTransactionService) UpdateTransaction(ctx context.Context, id uuid.UUID, input domain.UpdateTransactionInput) (domain.Transaction, error) {
	return domain.Transaction{}, nil
}
func (m *extTransactionService) DeleteTransaction(ctx context.Context, id uuid.UUID) error {
	m.deleted = append(m.deleted, id)
	return nil
}

type extAIClient struct {
	fn func(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error)
}

func (m *extAIClient) Extract(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error) {
	return m.fn(ctx, input)
}

func strPtr(s string) *string          { return &s }
func floatPtr(f float64) *float64      { return &f }
func int64Ptr(i int64) *int64          { return &i }
func datePtr(d civil.Date) *civil.Date { return &d }

var testExtractionConfig = config.ExtractionConfig{MaxFileMB: 10, MaxConcurrent: 1, MaxInputChars: 10000, MaxPDFPages: 3}

func newExtractionServiceForTest(t *testing.T, ai domain.OpenAIExtractionClient, txSvc domain.TransactionService) *extractionService {
	t.Helper()
	svc := NewExtractionService(&extProjectRepo{}, txSvc, repository.NewInMemoryDraftStore(time.Hour), ai, testExtractionConfig, nil).(*extractionService)
	svc.nowFn = func() time.Time { return time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC) }
	return svc
}

// ---------- tests ----------

func TestExtractionService_BudgetFlowSavesPlannedTransactions(t *testing.T) {
	var got domain.OpenAIExtractionInput
	ai := &extAIClient{fn: func(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error) {
		got = input
		total := int64(20000000)
		return domain.OpenAIExtractionResult{
			Found:          true,
			DocumentDate:   strPtr("2026-11-30"),
			SourceSections: []string{"Lampiran 2 - RAB"},
			Lines: []domain.OpenAIExtractedLine{
				{SourceText: "Sewa venue 3 hari", Description: "Sewa venue", LineType: "item", Qty: floatPtr(3), UnitPrice: int64Ptr(5000000), LineTotal: 15000000},
				{SourceText: "Dekorasi", Description: "Dekorasi", LineType: "item", LineTotal: 3000000},
			},
			DocumentTotal: &total,
		}, nil
	}}
	txSvc := &extTransactionService{}
	svc := newExtractionServiceForTest(t, ai, txSvc)

	ownerID := uuid.New()
	started, err := svc.StartExtraction(context.Background(), domain.ExtractionKindBudget, 7, ownerID, "rab.csv", []byte("Item,Amount\nSewa venue,15000000\n"))
	if err != nil {
		t.Fatalf("StartExtraction failed: %v", err)
	}
	svc.wg.Wait()

	if got.Text == "" || len(got.File) != 0 || got.Kind != domain.ExtractionKindBudget {
		t.Fatalf("CSV should be sent as text with kind budget, got %+v", got)
	}

	// Another user cannot see the draft.
	if _, err := svc.GetExtraction(context.Background(), started.ExtractionID, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for non-owner, got %v", err)
	}

	draft, err := svc.GetExtraction(context.Background(), started.ExtractionID, ownerID)
	if err != nil {
		t.Fatalf("GetExtraction failed: %v", err)
	}
	if draft.Status != domain.ExtractionStatusDone || draft.SumOfLines != 18000000 || !draft.TotalMismatch {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if draft.DocumentDate == nil || *draft.DocumentDate != "2026-11-30" || len(draft.Problems) != 1 {
		t.Fatalf("expected document date and one total-mismatch problem, got date=%v problems=%v", draft.DocumentDate, draft.Problems)
	}

	// Confirm: one line uses its own date, the other falls back to the document date.
	txs, err := svc.ConfirmExtraction(context.Background(), started.ExtractionID, ownerID, domain.ConfirmExtractionInput{
		Lines: []domain.ConfirmExtractionLine{
			{Description: " Sewa venue ", Amount: 15000000},
			{Description: "Dekorasi", Amount: 5000000, Date: datePtr(civil.Date{Year: 2026, Month: 12, Day: 1})},
		},
	})
	if err != nil || len(txs) != 2 {
		t.Fatalf("ConfirmExtraction failed: err=%v txs=%d", err, len(txs))
	}
	first, second := txSvc.created[0], txSvc.created[1]
	if first.Stage != "planned" || first.Direction != "out" || first.ProjectID != 7 || first.CreatedBy != ownerID ||
		first.Description != "Sewa venue" || first.TransactionDate.String() != "2026-11-30" {
		t.Fatalf("unexpected first transaction: %+v", first)
	}
	if second.Amount != 5000000 || second.TransactionDate.String() != "2026-12-01" {
		t.Fatalf("unexpected second transaction: %+v", second)
	}

	confirmed, _ := svc.GetExtraction(context.Background(), started.ExtractionID, ownerID)
	if confirmed.Status != domain.ExtractionStatusConfirmed || len(confirmed.TransactionIDs) != 2 {
		t.Fatalf("draft should be confirmed with 2 transaction IDs, got %+v", confirmed)
	}

	// Confirming twice is a conflict.
	if _, err := svc.ConfirmExtraction(context.Background(), started.ExtractionID, ownerID, domain.ConfirmExtractionInput{
		Lines: []domain.ConfirmExtractionLine{{Description: "x", Amount: 1}},
	}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on double confirm, got %v", err)
	}
}

func TestExtractionService_ExpensePhotoSavesRealizedAndRollsBackOnFailure(t *testing.T) {
	var got domain.OpenAIExtractionInput
	ai := &extAIClient{fn: func(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error) {
		got = input
		total := int64(45000)
		return domain.OpenAIExtractionResult{
			Found:        true,
			DocumentDate: strPtr("not-a-date"),
			Lines: []domain.OpenAIExtractedLine{
				{SourceText: "Nasi kotak 2 x 25.000", Description: "Nasi kotak", LineType: "item", Qty: floatPtr(2), UnitPrice: int64Ptr(25000), LineTotal: 50000},
				{SourceText: "Diskon", Description: "Diskon", LineType: "discount", LineTotal: -5000},
			},
			DocumentTotal: &total,
		}, nil
	}}
	txSvc := &extTransactionService{failOnNo: 2}
	svc := newExtractionServiceForTest(t, ai, txSvc)

	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	ownerID := uuid.New()
	started, err := svc.StartExtraction(context.Background(), domain.ExtractionKindExpense, 3, ownerID, "struk.png", png)
	if err != nil {
		t.Fatalf("StartExtraction failed: %v", err)
	}
	svc.wg.Wait()

	if got.MimeType != "image/png" || len(got.File) == 0 || got.Text != "" {
		t.Fatalf("photo should be sent as a file, got mime=%q fileLen=%d", got.MimeType, len(got.File))
	}
	draft, _ := svc.GetExtraction(context.Background(), started.ExtractionID, ownerID)
	if draft.Status != domain.ExtractionStatusDone || draft.SumOfLines != 45000 || draft.TotalMismatch || len(draft.Problems) != 0 {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if draft.DocumentDate != nil {
		t.Fatalf("invalid AI date should be dropped, got %v", *draft.DocumentDate)
	}

	// Second insert fails -> the first is deleted again and the draft stays reviewable.
	_, err = svc.ConfirmExtraction(context.Background(), started.ExtractionID, ownerID, domain.ConfirmExtractionInput{
		Lines: []domain.ConfirmExtractionLine{{Description: "Nasi kotak", Amount: 45000}, {Description: "Air mineral", Amount: 10000}},
	})
	if err == nil || len(txSvc.created) != 1 || len(txSvc.deleted) != 1 {
		t.Fatalf("expected failure with rollback, err=%v created=%d deleted=%d", err, len(txSvc.created), len(txSvc.deleted))
	}
	if txSvc.created[0].Stage != "realized" || txSvc.created[0].TransactionDate.String() != "2026-12-08" {
		t.Fatalf("expense should be realized and default to today, got %+v", txSvc.created[0])
	}
	if d, _ := svc.GetExtraction(context.Background(), started.ExtractionID, ownerID); d.Status != domain.ExtractionStatusDone {
		t.Fatalf("draft should still be confirmable after a failed save, status=%s", d.Status)
	}
}

func TestExtractionService_ValidationAndFailures(t *testing.T) {
	aiErr := &extAIClient{fn: func(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error) {
		return domain.OpenAIExtractionResult{}, &OpenAIClientError{Code: domain.ExtractionErrTimeout, Message: "OpenAI request timed out."}
	}}
	svc := newExtractionServiceForTest(t, aiErr, &extTransactionService{})
	ctx := context.Background()

	if _, err := svc.StartExtraction(ctx, "income", 1, uuid.New(), "a.csv", []byte("a,b\n")); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable for unknown kind, got %v", err)
	}
	if _, err := svc.StartExtraction(ctx, domain.ExtractionKindBudget, 1, uuid.New(), "a.exe", []byte{'M', 'Z', 0}); !errors.Is(err, domain.ErrUnsupportedMediaType) {
		t.Fatalf("expected ErrUnsupportedMediaType, got %v", err)
	}
	big := make([]byte, 10*1024*1024+1)
	if _, err := svc.StartExtraction(ctx, domain.ExtractionKindBudget, 1, uuid.New(), "a.csv", big); !errors.Is(err, domain.ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge, got %v", err)
	}
	manyPages := []byte("%PDF-1.7 /Type /Page /Type /Page /Type /Page /Type /Page /Type /Pages ")
	if _, err := svc.StartExtraction(ctx, domain.ExtractionKindBudget, 1, uuid.New(), "a.pdf", manyPages); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable for too many PDF pages, got %v", err)
	}

	notFoundProject := NewExtractionService(&extProjectRepo{getByIDFn: func(ctx context.Context, id int32) (domain.Project, error) {
		return domain.Project{}, domain.ErrNotFound
	}}, &extTransactionService{}, repository.NewInMemoryDraftStore(time.Hour), aiErr, testExtractionConfig, nil)
	if _, err := notFoundProject.StartExtraction(ctx, domain.ExtractionKindBudget, 99, uuid.New(), "a.csv", []byte("a")); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing project, got %v", err)
	}

	// AI failure -> draft is failed with the AI error code; it cannot be confirmed.
	ownerID := uuid.New()
	started, err := svc.StartExtraction(ctx, domain.ExtractionKindBudget, 1, ownerID, "a.csv", []byte("Venue,1000"))
	if err != nil {
		t.Fatalf("StartExtraction failed: %v", err)
	}
	svc.wg.Wait()
	draft, _ := svc.GetExtraction(ctx, started.ExtractionID, ownerID)
	if draft.Status != domain.ExtractionStatusFailed || draft.ErrorCode == nil || *draft.ErrorCode != domain.ExtractionErrTimeout {
		t.Fatalf("expected failed draft with timeout code, got %+v", draft)
	}
	if _, err := svc.ConfirmExtraction(ctx, started.ExtractionID, ownerID, domain.ConfirmExtractionInput{
		Lines: []domain.ConfirmExtractionLine{{Description: "x", Amount: 1}},
	}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict when confirming a failed draft, got %v", err)
	}

	// Delete removes the draft; deleting again is not found.
	if err := svc.DeleteExtraction(ctx, started.ExtractionID, ownerID); err != nil {
		t.Fatalf("DeleteExtraction failed: %v", err)
	}
	if err := svc.DeleteExtraction(ctx, started.ExtractionID, ownerID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestExtractionService_ConfirmValidatesLines(t *testing.T) {
	ai := &extAIClient{fn: func(ctx context.Context, input domain.OpenAIExtractionInput) (domain.OpenAIExtractionResult, error) {
		return domain.OpenAIExtractionResult{Found: true, Lines: []domain.OpenAIExtractedLine{{Description: "A", LineType: "item", LineTotal: 1}}}, nil
	}}
	txSvc := &extTransactionService{}
	svc := newExtractionServiceForTest(t, ai, txSvc)
	ownerID := uuid.New()
	started, _ := svc.StartExtraction(context.Background(), domain.ExtractionKindBudget, 1, ownerID, "a.csv", []byte("A,1"))
	svc.wg.Wait()

	cases := []domain.ConfirmExtractionInput{
		{},
		{Lines: []domain.ConfirmExtractionLine{{Description: "  ", Amount: 1}}},
		{Lines: []domain.ConfirmExtractionLine{{Description: "A", Amount: 0}}},
	}
	for i, c := range cases {
		if _, err := svc.ConfirmExtraction(context.Background(), started.ExtractionID, ownerID, c); !errors.Is(err, domain.ErrUnprocessable) {
			t.Fatalf("case %d: expected ErrUnprocessable, got %v", i, err)
		}
	}
	if len(txSvc.created) != 0 {
		t.Fatalf("no transactions should be created for invalid input")
	}

	// An explicit request date overrides the document date / today.
	_, err := svc.ConfirmExtraction(context.Background(), started.ExtractionID, ownerID, domain.ConfirmExtractionInput{
		Date:  datePtr(civil.Date{Year: 2026, Month: 10, Day: 5}),
		Lines: []domain.ConfirmExtractionLine{{Description: "A", Amount: 1}},
	})
	if err != nil || txSvc.created[0].TransactionDate.String() != "2026-10-05" {
		t.Fatalf("expected request date to be used, err=%v created=%+v", err, txSvc.created)
	}
}

func TestCheckExtraction(t *testing.T) {
	lines := []domain.ExtractionLine{
		{LineNo: 1, Description: "Semen", LineType: "item", Qty: floatPtr(10), UnitPrice: int64Ptr(65000), Amount: 600000},
		{LineNo: 2, Description: "Refund", LineType: "item", Amount: -1000},
		{LineNo: 3, Description: "Pasir", LineType: "item", Amount: 500000},
	}
	total := int64(1200000)
	problems := checkExtraction(domain.ExtractionKindBudget, true, lines, 1099000, &total, []string{"??? 12.5"})

	want := []string{"selisih Rp101.000", "10 x Rp65.000 = Rp650.000", "bernilai negatif", "tidak terbaca"}
	if len(problems) != len(want) {
		t.Fatalf("expected %d problems, got %d: %v", len(want), len(problems), problems)
	}
	for i, w := range want {
		if !strings.Contains(problems[i], w) {
			t.Errorf("problem %d = %q, want it to contain %q", i, problems[i], w)
		}
	}

	budgetNotFound := checkExtraction(domain.ExtractionKindBudget, false, nil, 0, nil, nil)
	expenseNotFound := checkExtraction(domain.ExtractionKindExpense, true, nil, 0, nil, nil)
	if len(budgetNotFound) != 1 || !strings.Contains(budgetNotFound[0], "anggaran") ||
		len(expenseNotFound) != 1 || !strings.Contains(expenseNotFound[0], "pengeluaran") {
		t.Fatalf("expected not-found problems, got %v / %v", budgetNotFound, expenseNotFound)
	}
}

func TestFormatRupiahAndStage(t *testing.T) {
	cases := map[int64]string{0: "Rp0", 999: "Rp999", 1000: "Rp1.000", 1500000: "Rp1.500.000", -25000: "-Rp25.000"}
	for in, want := range cases {
		if got := formatRupiah(in); got != want {
			t.Errorf("formatRupiah(%d) = %q, want %q", in, got, want)
		}
	}
	if domain.ExtractionKindBudget.TransactionStage() != "planned" || domain.ExtractionKindExpense.TransactionStage() != "realized" {
		t.Fatal("unexpected transaction stages")
	}
}
