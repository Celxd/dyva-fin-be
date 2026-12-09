package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/auth"
	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockTransactionService struct {
	getTransactionDetailFunc    func(ctx context.Context, id uuid.UUID) (domain.Transaction, error)
	getTransactionByProjectFunc func(ctx context.Context, projectID int32, limit, offset int) ([]domain.Transaction, int, error)
	createTransactionFunc       func(ctx context.Context, input domain.CreateTransactionInput) (domain.Transaction, error)
	updateTransactionFunc       func(ctx context.Context, id uuid.UUID, input domain.UpdateTransactionInput) (domain.Transaction, error)
	deleteTransactionFunc       func(ctx context.Context, id uuid.UUID) error
}

func (m *mockTransactionService) GetTransactionDetail(ctx context.Context, id uuid.UUID) (domain.Transaction, error) {
	return m.getTransactionDetailFunc(ctx, id)
}

func (m *mockTransactionService) GetTransactionByProject(ctx context.Context, projectID int32, limit, offset int) ([]domain.Transaction, int, error) {
	return m.getTransactionByProjectFunc(ctx, projectID, limit, offset)
}

func (m *mockTransactionService) CreateTransaction(ctx context.Context, input domain.CreateTransactionInput) (domain.Transaction, error) {
	return m.createTransactionFunc(ctx, input)
}

func (m *mockTransactionService) UpdateTransaction(ctx context.Context, id uuid.UUID, input domain.UpdateTransactionInput) (domain.Transaction, error) {
	return m.updateTransactionFunc(ctx, id, input)
}

func (m *mockTransactionService) DeleteTransaction(ctx context.Context, id uuid.UUID) error {
	return m.deleteTransactionFunc(ctx, id)
}

func setupTransactionTestRouter(t *testing.T, svc domain.TransactionService, attachmentServices ...domain.TransactionAttachmentService) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	tokenManager := auth.NewJWTManager(config.JWTConfig{
		Secret:         "transaction-handler-test-secret",
		Issuer:         "dyva-fin-be",
		AccessTokenTTL: time.Hour,
	})
	token, _, err := tokenManager.GenerateToken(domain.User{
		ID:    uuid.New(),
		Email: "transaction-handler-test@example.com",
	})
	if err != nil {
		t.Fatalf("failed to generate test access token: %v", err)
	}

	handler := NewTransactionHandler(svc, discardLogger(), attachmentServices...)
	apiV1 := router.Group("/api/v1")
	authMiddleware := middleware.JWTAuth(tokenManager)
	handler.RegisterRoutes(apiV1, authMiddleware)
	projects := apiV1.Group("/projects", authMiddleware)
	projects.GET("/:id", func(c *gin.Context) {})
	handler.RegisterProjectRoutes(projects)
	return router, token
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

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/"+transactionID.String(), nil)
	req.Header.Set("Authorization", "Bearer "+token)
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
	router, token := setupTransactionTestRouter(t, &mockTransactionService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/not-a-uuid", nil)
	req.Header.Set("Authorization", "Bearer "+token)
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

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/"+uuid.New().String(), nil)
	req.Header.Set("Authorization", "Bearer "+token)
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

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/"+uuid.New().String(), nil)
	req.Header.Set("Authorization", "Bearer "+token)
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

func TestTransactionHandler_GetTransactionDetail_Unauthorized(t *testing.T) {
	router, _ := setupTransactionTestRouter(t, &mockTransactionService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/"+uuid.New().String(), nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d: %s", rr.Code, rr.Body.String())
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Status != apierror.StatusUnauthenticated {
		t.Fatalf("unexpected error envelope: %+v", errResp)
	}
}

func TestTransactionHandler_GetTransactionByProject_Success(t *testing.T) {
	projectID := int32(23)
	transactionDate := civil.DateOf(time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC))
	expected := []domain.Transaction{
		{TransactionID: uuid.New(), ProjectID: projectID, TransactionDate: transactionDate, Amount: 2500},
		{TransactionID: uuid.New(), ProjectID: projectID, TransactionDate: transactionDate, Amount: 1200},
	}
	total := 8
	svc := &mockTransactionService{
		getTransactionByProjectFunc: func(ctx context.Context, id int32, limit, offset int) ([]domain.Transaction, int, error) {
			if id != projectID || limit != 1 || offset != 1 {
				t.Fatalf("unexpected project pagination arguments: id=%d limit=%d offset=%d", id, limit, offset)
			}
			return expected[1:], total, nil
		},
	}

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/23/transactions?page=2&limit=1", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var actual PaginatedResponse[domain.Transaction]
	if err := json.Unmarshal(rr.Body.Bytes(), &actual); err != nil {
		t.Fatalf("failed to decode transactions: %v", err)
	}
	if actual.Page != 2 || actual.Limit != 1 || actual.Total != total || len(actual.Items) != 1 {
		t.Fatalf("unexpected paginated transaction response: %+v", actual)
	}
	if actual.Items[0].TransactionID != expected[1].TransactionID ||
		actual.Items[0].ProjectID != expected[1].ProjectID ||
		actual.Items[0].Amount != expected[1].Amount {
		t.Errorf("unexpected transaction item: %+v", actual.Items[0])
	}
}

func TestTransactionHandler_GetTransactionByProject_Empty(t *testing.T) {
	svc := &mockTransactionService{
		getTransactionByProjectFunc: func(ctx context.Context, projectID int32, limit, offset int) ([]domain.Transaction, int, error) {
			if limit != 20 || offset != 0 {
				t.Fatalf("expected default pagination, got limit=%d offset=%d", limit, offset)
			}
			return []domain.Transaction{}, 0, nil
		},
	}

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/23/transactions", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var actual PaginatedResponse[domain.Transaction]
	if err := json.Unmarshal(rr.Body.Bytes(), &actual); err != nil {
		t.Fatalf("failed to decode transactions: %v", err)
	}
	if actual.Items == nil || len(actual.Items) != 0 || actual.Total != 0 ||
		actual.Page != 1 || actual.Limit != 20 {
		t.Fatalf("expected an empty first page, got %+v", actual)
	}
}

func TestTransactionHandler_GetTransactionByProject_InvalidPagination(t *testing.T) {
	for _, query := range []string{"page=0", "limit=101"} {
		t.Run(query, func(t *testing.T) {
			router, token := setupTransactionTestRouter(t, &mockTransactionService{})
			req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/23/transactions?"+query, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
			}
		})
	}
}

func TestTransactionHandler_GetTransactionByProject_InvalidProjectID(t *testing.T) {
	router, token := setupTransactionTestRouter(t, &mockTransactionService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/0/transactions", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Status != apierror.StatusInvalidArgument {
		t.Fatalf("unexpected error envelope: %+v", errResp)
	}
}

func TestTransactionHandler_GetTransactionByProject_NotFound(t *testing.T) {
	svc := &mockTransactionService{
		getTransactionByProjectFunc: func(ctx context.Context, projectID int32, limit, offset int) ([]domain.Transaction, int, error) {
			return nil, 0, domain.ErrNotFound
		},
	}

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/23/transactions", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", rr.Code, rr.Body.String())
	}
	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Status != apierror.StatusNotFound {
		t.Fatalf("unexpected error envelope: %+v", errResp)
	}
}

func TestTransactionHandler_GetTransactionByProject_InternalError(t *testing.T) {
	svc := &mockTransactionService{
		getTransactionByProjectFunc: func(ctx context.Context, projectID int32, limit, offset int) ([]domain.Transaction, int, error) {
			return nil, 0, errors.New("database unavailable")
		},
	}

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/23/transactions", nil)
	req.Header.Set("Authorization", "Bearer "+token)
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

func TestTransactionHandler_CreateTransaction_Success(t *testing.T) {
	expectedDate := civil.Date{Year: 2026, Month: time.January, Day: 2}
	svc := &mockTransactionService{
		createTransactionFunc: func(_ context.Context, input domain.CreateTransactionInput) (domain.Transaction, error) {
			if input.ProjectID != 23 || input.Direction != "in" || input.Stage != "realized" ||
				input.TransactionDate != expectedDate || input.Description != "Deposit" ||
				input.Amount != 2500 || input.CreatedBy == uuid.Nil {
				t.Fatalf("unexpected create input: %+v", input)
			}
			return domain.Transaction{
				TransactionID: uuid.New(),
				ProjectID:     input.ProjectID,
				Direction:     input.Direction,
				Stage:         input.Stage,
				Amount:        input.Amount,
			}, nil
		},
	}

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/transaction", strings.NewReader(
		`{"project_id":23,"direction":"in","stage":"realized","date":"2026-01-02","description":"Deposit","amount":2500}`,
	))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestTransactionHandler_CreateTransaction_InvalidDate(t *testing.T) {
	router, token := setupTransactionTestRouter(t, &mockTransactionService{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/transaction", strings.NewReader(
		`{"project_id":23,"direction":"in","stage":"realized","date":"not-a-date","description":"Deposit","amount":2500}`,
	))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestTransactionHandler_UpdateTransaction_PartialSuccess(t *testing.T) {
	transactionID := uuid.New()
	expectedAmount := int64(900)
	svc := &mockTransactionService{
		updateTransactionFunc: func(_ context.Context, id uuid.UUID, input domain.UpdateTransactionInput) (domain.Transaction, error) {
			if id != transactionID || input.Amount == nil || *input.Amount != expectedAmount ||
				input.Direction != nil || input.Stage != nil || input.TransactionDate != nil || input.Description != nil {
				t.Fatalf("unexpected partial update: id=%s input=%+v", id, input)
			}
			return domain.Transaction{TransactionID: id, Amount: expectedAmount}, nil
		},
	}

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/transaction/"+transactionID.String(), strings.NewReader(`{"amount":900}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestTransactionHandler_UpdateTransaction_RejectsEmptyPatch(t *testing.T) {
	router, token := setupTransactionTestRouter(t, &mockTransactionService{})
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/transaction/"+uuid.NewString(), strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestTransactionHandler_DeleteTransaction_Success(t *testing.T) {
	transactionID := uuid.New()
	svc := &mockTransactionService{
		deleteTransactionFunc: func(_ context.Context, id uuid.UUID) error {
			if id != transactionID {
				t.Fatalf("expected transaction ID %s, got %s", transactionID, id)
			}
			return nil
		},
	}

	router, token := setupTransactionTestRouter(t, svc)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/transaction/"+transactionID.String(), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d: %s", rr.Code, rr.Body.String())
	}
}
