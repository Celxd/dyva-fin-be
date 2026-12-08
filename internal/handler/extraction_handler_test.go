package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"dyva-fin-be/internal/auth"
	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockExtractionService struct {
	startFn   func(ctx context.Context, kind domain.ExtractionKind, projectID int32, userID uuid.UUID, filename string, fileBytes []byte) (domain.ExtractionDraft, error)
	getFn     func(ctx context.Context, extractionID, userID uuid.UUID) (domain.ExtractionDraft, error)
	confirmFn func(ctx context.Context, extractionID, userID uuid.UUID, input domain.ConfirmExtractionInput) ([]domain.Transaction, error)
	deleteFn  func(ctx context.Context, extractionID, userID uuid.UUID) error
}

func (m *mockExtractionService) StartExtraction(ctx context.Context, kind domain.ExtractionKind, projectID int32, userID uuid.UUID, filename string, fileBytes []byte) (domain.ExtractionDraft, error) {
	return m.startFn(ctx, kind, projectID, userID, filename, fileBytes)
}
func (m *mockExtractionService) GetExtraction(ctx context.Context, extractionID, userID uuid.UUID) (domain.ExtractionDraft, error) {
	return m.getFn(ctx, extractionID, userID)
}
func (m *mockExtractionService) ConfirmExtraction(ctx context.Context, extractionID, userID uuid.UUID, input domain.ConfirmExtractionInput) ([]domain.Transaction, error) {
	return m.confirmFn(ctx, extractionID, userID, input)
}
func (m *mockExtractionService) DeleteExtraction(ctx context.Context, extractionID, userID uuid.UUID) error {
	return m.deleteFn(ctx, extractionID, userID)
}

func setupExtractionTestRouter(t *testing.T, svc domain.ExtractionService, maxFileMB int) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	tokenManager := auth.NewJWTManager(config.JWTConfig{
		Secret:         "extraction-handler-test-secret",
		Issuer:         "dyva-fin-be",
		AccessTokenTTL: time.Hour,
	})
	token, _, err := tokenManager.GenerateToken(domain.User{ID: uuid.New(), Email: "extraction-test@example.com"})
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}
	h := NewExtractionHandler(svc, maxFileMB, discardLogger())
	apiV1 := router.Group("/api/v1")
	authMiddleware := middleware.JWTAuth(tokenManager)
	h.RegisterRoutes(apiV1, authMiddleware)
	h.RegisterProjectRoutes(apiV1.Group("/projects", authMiddleware))
	return router, token
}

func doRequest(t *testing.T, r *gin.Engine, method, path, token, contentType string, body *bytes.Buffer) *httptest.ResponseRecorder {
	t.Helper()
	if body == nil {
		body = &bytes.Buffer{}
	}
	req := httptest.NewRequest(method, path, body)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	return rr
}

func TestExtractionHandler_Upload(t *testing.T) {
	extID := uuid.New()
	var gotKind domain.ExtractionKind
	var gotProject int32
	svc := &mockExtractionService{
		startFn: func(ctx context.Context, kind domain.ExtractionKind, projectID int32, userID uuid.UUID, filename string, fileBytes []byte) (domain.ExtractionDraft, error) {
			gotKind, gotProject = kind, projectID
			switch filename {
			case "bad.exe":
				return domain.ExtractionDraft{}, domain.ErrUnsupportedMediaType
			case "missing.pdf":
				return domain.ExtractionDraft{}, domain.ErrNotFound
			case "long.pdf":
				return domain.ExtractionDraft{}, domain.ErrUnprocessable
			case "boom.pdf":
				return domain.ExtractionDraft{}, errors.New("boom")
			}
			return domain.ExtractionDraft{ExtractionID: extID, ProjectID: projectID, Kind: kind, Status: domain.ExtractionStatusProcessing}, nil
		},
	}
	r, token := setupExtractionTestRouter(t, svc, 1)

	body, ctype := multipartRequest(t, "file", "rab.pdf", []byte("%PDF-1.7"))
	if rr := doRequest(t, r, http.MethodPost, "/api/v1/projects/5/budget-extractions", "", ctype, body); rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rr.Code)
	}

	body, ctype = multipartRequest(t, "file", "rab.pdf", []byte("%PDF-1.7"))
	rr := doRequest(t, r, http.MethodPost, "/api/v1/projects/5/budget-extractions", token, ctype, body)
	if rr.Code != http.StatusAccepted || gotKind != domain.ExtractionKindBudget || gotProject != 5 {
		t.Fatalf("expected 202 budget for project 5, got %d kind=%s project=%d: %s", rr.Code, gotKind, gotProject, rr.Body.String())
	}

	body, ctype = multipartRequest(t, "file", "struk.jpg", []byte{0xFF, 0xD8, 0xFF})
	rr = doRequest(t, r, http.MethodPost, "/api/v1/projects/5/expense-extractions", token, ctype, body)
	if rr.Code != http.StatusAccepted || !bytes.Contains(rr.Body.Bytes(), []byte(`"kind":"expense"`)) {
		t.Fatalf("expected 202 with kind expense, got %d: %s", rr.Code, rr.Body.String())
	}

	statusFor := map[string]int{
		"bad.exe":     http.StatusUnsupportedMediaType,
		"missing.pdf": http.StatusNotFound,
		"long.pdf":    http.StatusUnprocessableEntity,
		"boom.pdf":    http.StatusInternalServerError,
	}
	for filename, want := range statusFor {
		body, ctype = multipartRequest(t, "file", filename, []byte("x"))
		if rr := doRequest(t, r, http.MethodPost, "/api/v1/projects/5/budget-extractions", token, ctype, body); rr.Code != want {
			t.Fatalf("%s: expected %d, got %d", filename, want, rr.Code)
		}
	}

	body, ctype = multipartRequest(t, "file", "big.pdf", bytes.Repeat([]byte("a"), 1*1024*1024+100))
	if rr := doRequest(t, r, http.MethodPost, "/api/v1/projects/5/budget-extractions", token, ctype, body); rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", rr.Code)
	}

	body, ctype = multipartRequest(t, "other", "rab.pdf", []byte("%PDF"))
	if rr := doRequest(t, r, http.MethodPost, "/api/v1/projects/5/budget-extractions", token, ctype, body); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing file field, got %d", rr.Code)
	}

	body, ctype = multipartRequest(t, "file", "rab.pdf", []byte("%PDF"))
	if rr := doRequest(t, r, http.MethodPost, "/api/v1/projects/abc/budget-extractions", token, ctype, body); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid project ID, got %d", rr.Code)
	}
}

func TestExtractionHandler_GetConfirmDelete(t *testing.T) {
	extID := uuid.New()
	var gotInput domain.ConfirmExtractionInput
	svc := &mockExtractionService{
		getFn: func(ctx context.Context, id, userID uuid.UUID) (domain.ExtractionDraft, error) {
			if id != extID {
				return domain.ExtractionDraft{}, domain.ErrNotFound
			}
			return domain.ExtractionDraft{ExtractionID: id, Status: domain.ExtractionStatusDone}, nil
		},
		confirmFn: func(ctx context.Context, id, userID uuid.UUID, input domain.ConfirmExtractionInput) ([]domain.Transaction, error) {
			if id != extID {
				return nil, domain.ErrConflict
			}
			gotInput = input
			return []domain.Transaction{{TransactionID: uuid.New(), Stage: "planned", Amount: 15000000}}, nil
		},
		deleteFn: func(ctx context.Context, id, userID uuid.UUID) error { return nil },
	}
	r, token := setupExtractionTestRouter(t, svc, 1)
	base := "/api/v1/extractions/"

	if rr := doRequest(t, r, http.MethodGet, base+extID.String(), token, "", nil); rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if rr := doRequest(t, r, http.MethodGet, base+uuid.NewString(), token, "", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
	if rr := doRequest(t, r, http.MethodGet, base+"not-a-uuid", token, "", nil); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid ID, got %d", rr.Code)
	}

	confirm := `{"date":"2026-11-30","lines":[{"description":"Sewa venue","amount":15000000},{"description":"Dekorasi","amount":3000000,"date":"2026-12-01"}]}`
	rr := doRequest(t, r, http.MethodPost, base+extID.String()+"/confirm", token, "application/json", bytes.NewBufferString(confirm))
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 on confirm, got %d: %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		Transactions []domain.Transaction `json:"transactions"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil || len(resp.Transactions) != 1 {
		t.Fatalf("unexpected confirm response: %s", rr.Body.String())
	}
	if gotInput.Date == nil || gotInput.Date.String() != "2026-11-30" || len(gotInput.Lines) != 2 ||
		gotInput.Lines[1].Date == nil || gotInput.Lines[1].Date.String() != "2026-12-01" || gotInput.Lines[0].Amount != 15000000 {
		t.Fatalf("confirm input not mapped correctly: %+v", gotInput)
	}

	badBodies := []string{
		`{"lines":[]}`,
		`{"lines":[{"description":"A","amount":0}]}`,
		`{"lines":[{"amount":10}]}`,
		`{"date":"30-11-2026","lines":[{"description":"A","amount":10}]}`,
		`{"lines":[{"description":"A","amount":10,"date":"kemarin"}]}`,
	}
	for _, b := range badBodies {
		if rr := doRequest(t, r, http.MethodPost, base+extID.String()+"/confirm", token, "application/json", bytes.NewBufferString(b)); rr.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", b, rr.Code)
		}
	}
	if rr := doRequest(t, r, http.MethodPost, base+uuid.NewString()+"/confirm", token, "application/json", bytes.NewBufferString(`{"lines":[{"description":"A","amount":10}]}`)); rr.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rr.Code)
	}

	if rr := doRequest(t, r, http.MethodDelete, base+extID.String(), token, "", nil); rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
}
