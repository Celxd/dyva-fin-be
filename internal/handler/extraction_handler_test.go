package handler

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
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
	startFn   func(ctx context.Context, kind domain.ExtractionKind, projectID, userID uuid.UUID, filename string, fileBytes []byte) (domain.ExtractionDraft, error)
	getFn     func(ctx context.Context, extractionID, userID uuid.UUID) (domain.ExtractionDraft, error)
	confirmFn func(ctx context.Context, extractionID, userID uuid.UUID, lines []domain.BudgetLineInput) (domain.ProjectUsage, error)
	deleteFn  func(ctx context.Context, extractionID, userID uuid.UUID) error
}

func (m *mockExtractionService) StartExtraction(ctx context.Context, kind domain.ExtractionKind, projectID, userID uuid.UUID, filename string, fileBytes []byte) (domain.ExtractionDraft, error) {
	return m.startFn(ctx, kind, projectID, userID, filename, fileBytes)
}
func (m *mockExtractionService) GetExtraction(ctx context.Context, extractionID, userID uuid.UUID) (domain.ExtractionDraft, error) {
	return m.getFn(ctx, extractionID, userID)
}
func (m *mockExtractionService) ConfirmExtraction(ctx context.Context, extractionID, userID uuid.UUID, lines []domain.BudgetLineInput) (domain.ProjectUsage, error) {
	return m.confirmFn(ctx, extractionID, userID, lines)
}
func (m *mockExtractionService) DeleteExtraction(ctx context.Context, extractionID, userID uuid.UUID) error {
	return m.deleteFn(ctx, extractionID, userID)
}

func setupExtractionRouter(svc domain.ExtractionService, maxFileMB int) (*gin.Engine, string) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	jwtMgr := auth.NewJWTManager(config.JWTConfig{
		Secret:         "test-secret",
		Issuer:         "test",
		AccessTokenTTL: time.Hour,
	})
	token, _, _ := jwtMgr.GenerateToken(domain.User{
		ID:    uuid.New(),
		Email: "user@example.com",
		Role:  "user",
	})
	h := NewExtractionHandler(svc, maxFileMB, discardLogger())
	h.RegisterRoutes(r.Group("/api/v1"), middleware.JWTAuth(jwtMgr))
	return r, token
}

func makeMultipartUpload(t *testing.T, field, filename string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("CreateFormFile failed: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func TestExtractionHandler_Endpoints(t *testing.T) {
	projID := uuid.New()
	extID := uuid.New()
	catID := uuid.New()

	svc := &mockExtractionService{
		startFn: func(ctx context.Context, kind domain.ExtractionKind, pID, uID uuid.UUID, filename string, fileBytes []byte) (domain.ExtractionDraft, error) {
			if filename == "bad.exe" {
				return domain.ExtractionDraft{}, domain.ErrUnsupportedMediaType
			}
			if filename == "struk.jpg" && kind != domain.ExtractionKindExpense {
				return domain.ExtractionDraft{}, fmt.Errorf("expected expense kind, got %q", kind)
			}
			return domain.ExtractionDraft{ExtractionID: extID, ProjectID: pID, Kind: kind, Status: domain.ExtractionStatusProcessing}, nil
		},
		getFn: func(ctx context.Context, id, uID uuid.UUID) (domain.ExtractionDraft, error) {
			return domain.ExtractionDraft{ExtractionID: id, Status: domain.ExtractionStatusDone}, nil
		},
		confirmFn: func(ctx context.Context, id, uID uuid.UUID, lines []domain.BudgetLineInput) (domain.ProjectUsage, error) {
			return domain.ProjectUsage{Totals: domain.UsageTotals{Budget: 15000000}}, nil
		},
		deleteFn: func(ctx context.Context, id, uID uuid.UUID) error {
			return nil
		},
	}

	r, token := setupExtractionRouter(svc, 1)

	// Unauthenticated -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/v1/budget-extractions/"+extID.String(), nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}

	// Upload valid -> 202
	body, ctype := makeMultipartUpload(t, "file", "budget.csv", []byte("a,b\n1,2\n"))
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projID.String()+"/budget-extractions", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", ctype)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rr.Code, rr.Body.String())
	}

	// Expense upload -> 202 with kind "expense"
	body, ctype = makeMultipartUpload(t, "file", "struk.jpg", []byte{0xFF, 0xD8, 0xFF})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projID.String()+"/expense-extractions", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", ctype)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted || !bytes.Contains(rr.Body.Bytes(), []byte(`"kind":"expense"`)) {
		t.Fatalf("expected 202 with kind expense, got %d: %s", rr.Code, rr.Body.String())
	}

	// Generic /extractions/:id route -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/extractions/"+extID.String(), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /extractions/:id, got %d", rr.Code)
	}

	// Upload wrong media type -> 415
	body, ctype = makeMultipartUpload(t, "file", "bad.exe", []byte("MZ"))
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projID.String()+"/budget-extractions", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", ctype)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d", rr.Code)
	}

	// Upload oversize (>1MB) -> 413
	bigBytes := bytes.Repeat([]byte("a"), 1*1024*1024+100)
	body, ctype = makeMultipartUpload(t, "file", "big.csv", bigBytes)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projID.String()+"/budget-extractions", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", ctype)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", rr.Code)
	}

	// Confirm -> 200
	confirmBody := fmt.Sprintf(`{"lines":[{"category_id":%q,"budget_amount":15000000}]}`, catID.String())
	req = httptest.NewRequest(http.MethodPost, "/api/v1/budget-extractions/"+extID.String()+"/confirm", bytes.NewBufferString(confirmBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on confirm, got %d: %s", rr.Code, rr.Body.String())
	}

	// Delete -> 204
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/budget-extractions/"+extID.String(), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on delete, got %d", rr.Code)
	}
}
