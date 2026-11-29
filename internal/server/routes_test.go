package server

import (
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/config"

	"github.com/gin-gonic/gin"
)

type mockDBService struct {
	health map[string]string
}

func (m *mockDBService) Health() map[string]string { return m.health }
func (m *mockDBService) Close() error              { return nil }
func (m *mockDBService) DB() *sql.DB               { return nil }

func testServer(dbHealth map[string]string) http.Handler {
	gin.SetMode(gin.TestMode)
	s := &Server{
		cfg:    config.Config{AppEnv: "test"},
		db:     &mockDBService{health: dbHealth},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return s.RegisterRoutes()
}

func TestHealthHandler_Up(t *testing.T) {
	router := testServer(map[string]string{"status": "up", "message": "It's healthy"})

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHealthHandler_Down(t *testing.T) {
	router := testServer(map[string]string{"status": "down", "error": "db down"})

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rr.Code)
	}
}

func TestNoRoute_ReturnsAIP193NotFound(t *testing.T) {
	router := testServer(map[string]string{"status": "up"})

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/unknown", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Code != http.StatusNotFound || errResp.Error.Status != apierror.StatusNotFound {
		t.Errorf("unexpected error envelope: %+v", errResp)
	}
}

func TestNoMethod_ReturnsAIP193MethodNotAllowed(t *testing.T) {
	router := testServer(map[string]string{"status": "up"})

	req, _ := http.NewRequest(http.MethodPost, "/api/v1/health", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rr.Code)
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Code != http.StatusMethodNotAllowed || errResp.Error.Status != apierror.StatusMethodNotAllowed {
		t.Errorf("unexpected error envelope: %+v", errResp)
	}
}
