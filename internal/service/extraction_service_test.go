package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository"

	"github.com/google/uuid"
)

type mockOpenAIClient struct {
	fn func(ctx context.Context, text string) (domain.OpenAIExtractionResult, error)
}

func (m *mockOpenAIClient) ExtractBudget(ctx context.Context, text string) (domain.OpenAIExtractionResult, error) {
	return m.fn(ctx, text)
}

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
			fn: func(ctx context.Context, text string) (domain.OpenAIExtractionResult, error) {
				return domain.OpenAIExtractionResult{
					Lines: []domain.OpenAIExtractedLine{
						{SourceText: "Sewa venue 3 hari", SuggestedCategoryName: " venue ", BudgetAmount: 15000000},
						{SourceText: "Dekorasi", SuggestedCategoryName: "Unknown", BudgetAmount: 3000000},
					},
					DocumentTotal: &docTotal,
				}, nil
			},
		},
		config.ExtractionConfig{MaxFileMB: 10, MaxConcurrent: 2, MaxInputChars: 10000, DraftTTL: time.Hour},
		nil,
	).(*extractionService)

	csvContent := []byte("Item,Amount\nSewa venue 3 hari,15000000\nDekorasi,3000000\n")
	started, err := svc.StartExtraction(context.Background(), projID, ownerID, "budget.csv", csvContent)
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestOpenAIClient_RetryOn429AndInvalidOutput(t *testing.T) {
	var calls int32
	client := &openAIHTTPClient{
		apiKey:   "test-key",
		model:    "gpt-4o-mini",
		endpoint: "http://mock.openai.local/v1/chat/completions",
		httpClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				n := atomic.AddInt32(&calls, 1)
				if n == 1 {
					return &http.Response{
						StatusCode: http.StatusTooManyRequests,
						Body:       io.NopCloser(bytes.NewBufferString(`{}`)),
						Header:     make(http.Header),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body: io.NopCloser(bytes.NewBufferString(`{
						"choices": [{"message": {"content": "{\"lines\":[{\"source_text\":\"Venue\",\"suggested_category_name\":\"Venue\",\"budget_amount\":1000}],\"document_total\":1000}"}}],
						"usage": {"prompt_tokens": 10, "completion_tokens": 20, "total_tokens": 30}
					}`)),
					Header: make(http.Header),
				}, nil
			}),
		},
		logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		retryDelay: 1 * time.Millisecond,
	}

	res, err := client.ExtractBudget(context.Background(), "Venue 1000")
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if calls != 2 || len(res.Lines) != 1 || res.Lines[0].BudgetAmount != 1000 {
		t.Fatalf("unexpected retry result: calls=%d res=%+v", calls, res)
	}

	// Malformed JSON output -> ai_invalid_output
	client.httpClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(`{"choices":[{"message":{"content":"not-json"}}]}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	_, err = client.ExtractBudget(context.Background(), "Venue 1000")
	var aiErr *OpenAIClientError
	if !errors.As(err, &aiErr) || aiErr.Code != domain.ExtractionErrAIInvalidOutput {
		t.Fatalf("expected ai_invalid_output, got %v", err)
	}
}
