package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockReportService struct {
	generateFn func(ctx context.Context, projectID uuid.UUID, format service.ReportFormat, includeTransactions bool) (service.GeneratedReport, error)
}

func (m *mockReportService) BuildReportData(ctx context.Context, projectID uuid.UUID, includeTransactions bool) (service.ProjectReportData, error) {
	return service.ProjectReportData{}, nil
}
func (m *mockReportService) GenerateProjectReport(ctx context.Context, projectID uuid.UUID, format service.ReportFormat, includeTransactions bool) (service.GeneratedReport, error) {
	return m.generateFn(ctx, projectID, format, includeTransactions)
}

func setupReportRouter(svc service.ReportService, authenticated bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authMw := func(c *gin.Context) {
		if !authenticated {
			apierror.Unauthorized(c, "Unauthorized.")
			return
		}
		c.Next()
	}
	h := NewReportHandler(svc, discardLogger())
	h.RegisterRoutes(r.Group("/api/v1"), authMw)
	return r
}

func TestReportHandler_Endpoints(t *testing.T) {
	projID := uuid.New()
	missingID := uuid.New()

	svc := &mockReportService{
		generateFn: func(ctx context.Context, id uuid.UUID, format service.ReportFormat, includeTx bool) (service.GeneratedReport, error) {
			if id == missingID {
				return service.GeneratedReport{}, domain.ErrNotFound
			}
			return service.GeneratedReport{
				Filename:    "laporan-PRJ-001-20261202.pdf",
				ContentType: "application/pdf",
				Data:        []byte("%PDF-1.4"),
			}, nil
		},
	}

	unauth := setupReportRouter(svc, false)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projID.String()+"/report", nil)
	rr := httptest.NewRecorder()
	unauth.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}

	r := setupReportRouter(svc, true)

	// Valid PDF -> 200 with Content-Disposition & Content-Type
	req = httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projID.String()+"/report?format=pdf&include_transactions=true", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if !strings.Contains(rr.Header().Get("Content-Disposition"), "laporan-PRJ-001-20261202.pdf") {
		t.Fatalf("unexpected Content-Disposition: %q", rr.Header().Get("Content-Disposition"))
	}

	// Bad format -> 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projID.String()+"/report?format=xlsx", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}

	// Missing project -> 404
	req = httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+missingID.String()+"/report?format=docx", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}
