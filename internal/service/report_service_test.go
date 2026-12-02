package service

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository"

	"github.com/google/uuid"
)

type mockReportRepo struct {
	txRows []repository.ReportTransactionRow
}

func (m *mockReportRepo) GetProjectTransactions(ctx context.Context, projectID uuid.UUID) ([]repository.ReportTransactionRow, error) {
	return m.txRows, nil
}

func TestReportService_PDFAndDOCXGenerationAndFormatting(t *testing.T) {
	if got := FormatRupiah(1500000); got != "Rp 1.500.000" {
		t.Fatalf("expected 'Rp 1.500.000', got %q", got)
	}
	if got := FormatRupiah(-500000); got != "-Rp 500.000" {
		t.Fatalf("expected '-Rp 500.000', got %q", got)
	}

	projID := uuid.New()
	catID := uuid.New()
	code := "PRJ-001"
	status := "active"

	projRepo := &mockProjectRepoForTermin{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Project, error) {
			return domain.Project{
				ProjectID:      projID,
				Code:           &code,
				Name:           "Annual Conference",
				ClientName:     "PT Klien",
				Status:         &status,
				ContractAmount: 50000000,
			}, nil
		},
	}
	usageSvc := NewUsageService(&mockUsageRepo{
		budgetLinesFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectBudgetLineRow, error) {
			return []domain.ProjectBudgetLineRow{
				{ID: uuid.New(), ProjectID: projID, CategoryID: catID, CategoryName: "Venue", BudgetAmount: 15000000},
			}, nil
		},
		expensesByCatFn: func(ctx context.Context, projectID uuid.UUID) ([]domain.ProjectCategoryExpenseRow, error) {
			return []domain.ProjectCategoryExpenseRow{
				{CategoryID: catID, CategoryName: "Venue", Expense: 13800000},
			}, nil
		},
	}, config.BudgetThresholdConfig{Waspada: 70, Kritis: 90, Melebihi: 100})

	svc := NewReportService(projRepo, usageSvc, &mockReportRepo{})

	// Verify PDF starts with %PDF-
	pdfRes, err := svc.GenerateProjectReport(context.Background(), projID, ReportFormatPDF, false)
	if err != nil {
		t.Fatalf("PDF generation failed: %v", err)
	}
	if !bytes.HasPrefix(pdfRes.Data, []byte("%PDF-")) {
		t.Fatalf("generated PDF does not start with %%PDF- header")
	}
	if pdfRes.ContentType != "application/pdf" || !strings.HasPrefix(pdfRes.Filename, "laporan-PRJ-001-") {
		t.Fatalf("unexpected PDF metadata: %+v", pdfRes.Filename)
	}

	// Verify DOCX opens as zip and contains expected text
	docxRes, err := svc.GenerateProjectReport(context.Background(), projID, ReportFormatDOCX, false)
	if err != nil {
		t.Fatalf("DOCX generation failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(docxRes.Data), int64(len(docxRes.Data)))
	if err != nil {
		t.Fatalf("DOCX is not a valid zip: %v", err)
	}
	var docXML string
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("failed to open word/document.xml: %v", err)
			}
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			docXML = string(b)
		}
	}
	if !strings.Contains(docXML, "Laporan Budget &amp; Expense") ||
		!strings.Contains(docXML, "Annual Conference") ||
		!strings.Contains(docXML, "Rp 15.000.000") ||
		!strings.Contains(docXML, "Kritis") {
		t.Fatalf("DOCX missing expected content: %s", docXML)
	}
}
