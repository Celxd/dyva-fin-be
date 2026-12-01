package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockTransactionService struct {
	getTransactionDetailFunc func(ctx context.Context, id uuid.UUID) (domain.Transaction, error)
}

func (m *mockTransactionService) GetTransactionDetail(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
	return m.getTransactionDetailFunc(ctx, id)
}

func (m *mockTransactionService) GetTransactionByProject(ctx context.Context, projectID uuid.UUID) ([]domain.Transaction, error) {
	return nil, nil
}

func setupTransactionTestRouter(svc domain.TransactionService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewTransactionHandler(svc, discardLogger())
	handler.RegisterRoutes(router.Group("/api/v1"))
	return router
}

func TestTransactionHandler_GetTransactionDetail_Success(t *testing.T) {
	transactionID := uuid.New()
	svc := &mockTransactionService{
		getTransactionDetailFunc: func(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
			if id != transactionID {
				t.Fatalf("expected transaction ID %s, got %s", transactionID, id)
			}
			return domain.Transaction{
				TransactionID: transactionID,
				Direction:     "out",
				Amount:        2500,
			}, nil
		},
	}

	router := setupTransactionTestRouter(svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/"+transactionID.String(), nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var payload map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if payload["transaction_id"] != transactionID.String() || payload["amount"] != float64(2500) {
		t.Fatalf("unexpected transaction payload: %+v", payload)
	}
}

func TestTransactionHandler_GetTransactionDetail_InvalidUUID(t *testing.T) {
	router := setupTransactionTestRouter(&mockTransactionService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/not-a-uuid", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Status != apierror.StatusInvalidArgument || len(errResp.Error.Details) == 0 {
		t.Fatalf("unexpected error envelope: %+v", errResp)
	}
}

func TestTransactionHandler_GetTransactionDetail_NotFound(t *testing.T) {
	svc := &mockTransactionService{
		getTransactionDetailFunc: func(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
			return domain.Transaction{}, domain.ErrNotFound
		},
	}

	router := setupTransactionTestRouter(svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/"+uuid.New().String(), nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", rr.Code)
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Status != apierror.StatusNotFound {
		t.Fatalf("unexpected error envelope: %+v", errResp)
	}
}

func TestTransactionHandler_GetTransactionDetail_InternalError(t *testing.T) {
	svc := &mockTransactionService{
		getTransactionDetailFunc: func(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
			return domain.Transaction{}, errors.New("database unavailable")
		},
	}

	router := setupTransactionTestRouter(svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/"+uuid.New().String(), nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d: %s", rr.Code, rr.Body.String())
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Status != apierror.StatusInternal {
		t.Fatalf("unexpected error envelope: %+v", errResp)
	}
}
