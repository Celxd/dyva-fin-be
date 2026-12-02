package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/repository"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
)

// ReportFormat represents supported report export formats.
type ReportFormat string

const (
	ReportFormatPDF  ReportFormat = "pdf"
	ReportFormatDOCX ReportFormat = "docx"
)

// ProjectReportTransactionGroup groups transactions by category for the appendix.
type ProjectReportTransactionGroup struct {
	CategoryName string
	Items        []repository.ReportTransactionRow
}

// ProjectReportData is the single data model rendered to both PDF and DOCX.
type ProjectReportData struct {
	Project             domain.Project
	Usage               domain.ProjectUsage
	GeneratedAt         time.Time
	IncludeTransactions bool
	TransactionGroups   []ProjectReportTransactionGroup
}

// GeneratedReport holds the rendered file bytes and HTTP metadata.
type GeneratedReport struct {
	Filename    string
	ContentType string
	Data        []byte
}

// ReportService builds and renders project budget & expense reports.
type ReportService interface {
	BuildReportData(ctx context.Context, projectID uuid.UUID, includeTransactions bool) (ProjectReportData, error)
	GenerateProjectReport(ctx context.Context, projectID uuid.UUID, format ReportFormat, includeTransactions bool) (GeneratedReport, error)
}

type reportService struct {
	projectRepo domain.ProjectRepository
	usageSvc    domain.UsageService
	reportRepo  repository.ReportRepository
	nowFn       func() time.Time
}

// NewReportService creates a ReportService.
func NewReportService(
	projectRepo domain.ProjectRepository,
	usageSvc domain.UsageService,
	reportRepo repository.ReportRepository,
) ReportService {
	return &reportService{
		projectRepo: projectRepo,
		usageSvc:    usageSvc,
		reportRepo:  reportRepo,
		nowFn:       time.Now,
	}
}

func (s *reportService) BuildReportData(ctx context.Context, projectID uuid.UUID, includeTransactions bool) (ProjectReportData, error) {
	proj, err := s.projectRepo.GetByID(ctx, projectID)
	if err != nil {
		return ProjectReportData{}, err
	}
	usage, err := s.usageSvc.GetProjectUsage(ctx, projectID)
	if err != nil {
		return ProjectReportData{}, err
	}

	var groups []ProjectReportTransactionGroup
	if includeTransactions && s.reportRepo != nil {
		rows, err := s.reportRepo.GetProjectTransactions(ctx, projectID)
		if err != nil {
			return ProjectReportData{}, err
		}
		groupIdx := make(map[string]int)
		for _, r := range rows {
			idx, exists := groupIdx[r.CategoryName]
			if !exists {
				idx = len(groups)
				groupIdx[r.CategoryName] = idx
				groups = append(groups, ProjectReportTransactionGroup{
					CategoryName: r.CategoryName,
				})
			}
			groups[idx].Items = append(groups[idx].Items, r)
		}
	}

	return ProjectReportData{
		Project:             proj,
		Usage:               usage,
		GeneratedAt:         s.nowFn().In(jakartaLoc),
		IncludeTransactions: includeTransactions,
		TransactionGroups:   groups,
	}, nil
}

func (s *reportService) GenerateProjectReport(ctx context.Context, projectID uuid.UUID, format ReportFormat, includeTransactions bool) (GeneratedReport, error) {
	data, err := s.BuildReportData(ctx, projectID, includeTransactions)
	if err != nil {
		return GeneratedReport{}, err
	}

	idOrCode := data.Project.ProjectID.String()
	if data.Project.Code != nil && strings.TrimSpace(*data.Project.Code) != "" {
		idOrCode = *data.Project.Code
	}
	dateStr := data.GeneratedAt.Format("20060102")
	baseName := fmt.Sprintf("laporan-%s-%s", sanitizeFilenamePart(idOrCode), dateStr)

	switch format {
	case ReportFormatPDF:
		bytesOut, err := renderPDF(data)
		if err != nil {
			return GeneratedReport{}, err
		}
		return GeneratedReport{
			Filename:    baseName + ".pdf",
			ContentType: "application/pdf",
			Data:        bytesOut,
		}, nil
	case ReportFormatDOCX:
		bytesOut, err := renderDOCX(data)
		if err != nil {
			return GeneratedReport{}, err
		}
		return GeneratedReport{
			Filename:    baseName + ".docx",
			ContentType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
			Data:        bytesOut,
		}, nil
	default:
		return GeneratedReport{}, fmt.Errorf("%w: unsupported format %q", domain.ErrUnprocessable, format)
	}
}

var nonFilenameSafeRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func sanitizeFilenamePart(s string) string {
	cleaned := nonFilenameSafeRe.ReplaceAllString(strings.TrimSpace(s), "-")
	cleaned = strings.Trim(cleaned, "-")
	if cleaned == "" {
		return "project"
	}
	return cleaned
}

// FormatRupiah formats an integer amount as "Rp 1.500.000" or "-Rp 500.000".
func FormatRupiah(amount int64) string {
	neg := amount < 0
	if neg {
		amount = -amount
	}
	digits := strconv.FormatInt(amount, 10)
	var parts []string
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	parts = append([]string{digits}, parts...)
	formatted := "Rp " + strings.Join(parts, ".")
	if neg {
		return "-" + formatted
	}
	return formatted
}

func formatPercentageID(pct *float64) string {
	if pct == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f%%", *pct)
}

func statusLabelID(st domain.BudgetStatus) string {
	switch st {
	case domain.BudgetStatusAman:
		return "Aman"
	case domain.BudgetStatusWaspada:
		return "Waspada"
	case domain.BudgetStatusKritis:
		return "Kritis"
	case domain.BudgetStatusMelebihi:
		return "Melebihi budget"
	case domain.BudgetStatusNoBudget:
		return "Tanpa budget"
	default:
		return string(st)
	}
}

func statusShadeRGB(st domain.BudgetStatus) (int, int, int) {
	switch st {
	case domain.BudgetStatusAman:
		return 232, 245, 233
	case domain.BudgetStatusWaspada:
		return 255, 248, 225
	case domain.BudgetStatusKritis:
		return 255, 235, 214
	case domain.BudgetStatusMelebihi:
		return 255, 224, 224
	default:
		return 240, 240, 240
	}
}

func renderPDF(data ProjectReportData) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(12, 14, 12)
	pdf.SetAutoPageBreak(true, 14)
	pdf.AddPage()

	// Title
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(0, 9, "Laporan Budget & Expense", "", 1, "L", false, 0, "")
	pdf.Ln(2)

	// Project Header
	code := "-"
	if data.Project.Code != nil && *data.Project.Code != "" {
		code = *data.Project.Code
	}
	projStatus := "-"
	if data.Project.Status != nil && *data.Project.Status != "" {
		projStatus = *data.Project.Status
	}

	pdf.SetFont("Arial", "", 10)
	headerRows := [][2]string{
		{"Kode Proyek", code},
		{"Nama Proyek", data.Project.Name},
		{"Klien", data.Project.ClientName},
		{"Status Proyek", projStatus},
		{"Nilai Kontrak", FormatRupiah(data.Project.ContractAmount)},
		{"Dibuat pada (WIB)", data.GeneratedAt.Format("02 Jan 2006 15:04:05 WIB")},
	}
	for _, hr := range headerRows {
		pdf.SetFont("Arial", "B", 9)
		pdf.CellFormat(42, 6, hr[0], "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9)
		pdf.CellFormat(0, 6, ": "+hr[1], "", 1, "L", false, 0, "")
	}
	pdf.Ln(4)

	// Summary
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(0, 7, "Ringkasan", "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	summaryLine := fmt.Sprintf(
		"Total Budget: %s  |  Total Expense: %s  |  Sisa: %s  |  Terpakai: %s  |  Status: %s",
		FormatRupiah(data.Usage.Totals.Budget),
		FormatRupiah(data.Usage.Totals.Expense),
		FormatRupiah(data.Usage.Totals.Remaining),
		formatPercentageID(data.Usage.Totals.Percentage),
		statusLabelID(data.Usage.Totals.BudgetStatus),
	)
	pdf.MultiCell(0, 6, summaryLine, "1", "L", false)
	pdf.Ln(4)

	// Per-Category Table
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(0, 7, "Rincian per Kategori", "", 1, "L", false, 0, "")

	colWidths := []float64{46, 30, 30, 30, 20, 30}
	headers := []string{"Kategori", "Budget", "Expense", "Sisa", "%", "Status"}
	drawCatHeader := func() {
		pdf.SetFont("Arial", "B", 9)
		pdf.SetFillColor(220, 225, 232)
		for i, h := range headers {
			align := "R"
			if i == 0 || i == 5 {
				align = "L"
			}
			pdf.CellFormat(colWidths[i], 7, h, "1", 0, align, true, 0, "")
		}
		pdf.Ln(-1)
	}

	drawCatHeader()
	pdf.SetFont("Arial", "", 8.5)
	if len(data.Usage.Categories) == 0 {
		pdf.CellFormat(186, 7, "Belum ada baris budget untuk proyek ini.", "1", 1, "C", false, 0, "")
	} else {
		for _, cat := range data.Usage.Categories {
			if pdf.GetY() > 268 {
				pdf.AddPage()
				drawCatHeader()
				pdf.SetFont("Arial", "", 8.5)
			}
			r, g, b := statusShadeRGB(cat.BudgetStatus)
			pdf.CellFormat(colWidths[0], 6.5, truncateForCell(cat.CategoryName, 26), "1", 0, "L", false, 0, "")
			pdf.CellFormat(colWidths[1], 6.5, FormatRupiah(cat.BudgetAmount), "1", 0, "R", false, 0, "")
			pdf.CellFormat(colWidths[2], 6.5, FormatRupiah(cat.Expense), "1", 0, "R", false, 0, "")
			pdf.CellFormat(colWidths[3], 6.5, FormatRupiah(cat.Remaining), "1", 0, "R", false, 0, "")
			pdf.CellFormat(colWidths[4], 6.5, formatPercentageID(cat.Percentage), "1", 0, "R", false, 0, "")
			pdf.SetFillColor(r, g, b)
			pdf.CellFormat(colWidths[5], 6.5, statusLabelID(cat.BudgetStatus), "1", 0, "L", true, 0, "")
			pdf.Ln(-1)
		}
	}

	// Unbudgeted section
	if len(data.Usage.Unbudgeted) > 0 {
		pdf.Ln(5)
		pdf.SetFont("Arial", "B", 12)
		pdf.CellFormat(0, 7, "Pengeluaran Tanpa Budget", "", 1, "L", false, 0, "")
		pdf.SetFont("Arial", "B", 9)
		pdf.SetFillColor(240, 240, 240)
		pdf.CellFormat(110, 7, "Kategori", "1", 0, "L", true, 0, "")
		pdf.CellFormat(76, 7, "Expense", "1", 1, "R", true, 0, "")
		pdf.SetFont("Arial", "", 8.5)
		for _, ub := range data.Usage.Unbudgeted {
			pdf.CellFormat(110, 6.5, ub.CategoryName, "1", 0, "L", false, 0, "")
			pdf.CellFormat(76, 6.5, FormatRupiah(ub.Expense), "1", 1, "R", false, 0, "")
		}
	}

	// Transaction appendix
	if data.IncludeTransactions {
		pdf.Ln(5)
		pdf.SetFont("Arial", "B", 12)
		pdf.CellFormat(0, 7, "Lampiran Transaksi", "", 1, "L", false, 0, "")
		if len(data.TransactionGroups) == 0 {
			pdf.SetFont("Arial", "", 9)
			pdf.CellFormat(0, 6, "Tidak ada transaksi aktif.", "", 1, "L", false, 0, "")
		} else {
			txCols := []float64{24, 58, 42, 30, 32}
			txHeaders := []string{"Tanggal", "Deskripsi", "Vendor", "Referensi", "Jumlah"}
			drawTxHeader := func() {
				pdf.SetFont("Arial", "B", 8.5)
				pdf.SetFillColor(220, 225, 232)
				for i, h := range txHeaders {
					align := "L"
					if i == 4 {
						align = "R"
					}
					pdf.CellFormat(txCols[i], 6.5, h, "1", 0, align, true, 0, "")
				}
				pdf.Ln(-1)
			}
			for _, grp := range data.TransactionGroups {
				pdf.Ln(2)
				pdf.SetFont("Arial", "B", 10)
				pdf.CellFormat(0, 6, grp.CategoryName, "", 1, "L", false, 0, "")
				drawTxHeader()
				pdf.SetFont("Arial", "", 8)
				for _, tx := range grp.Items {
					if pdf.GetY() > 268 {
						pdf.AddPage()
						drawTxHeader()
						pdf.SetFont("Arial", "", 8)
					}
					pdf.CellFormat(txCols[0], 6, tx.TransactionDate, "1", 0, "L", false, 0, "")
					pdf.CellFormat(txCols[1], 6, truncateForCell(tx.Description, 34), "1", 0, "L", false, 0, "")
					pdf.CellFormat(txCols[2], 6, truncateForCell(tx.VendorName, 24), "1", 0, "L", false, 0, "")
					pdf.CellFormat(txCols[3], 6, truncateForCell(tx.Reference, 18), "1", 0, "L", false, 0, "")
					pdf.CellFormat(txCols[4], 6, FormatRupiah(tx.Amount), "1", 1, "R", false, 0, "")
				}
			}
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("render pdf: %w", err)
	}
	return buf.Bytes(), nil
}

func truncateForCell(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}

func renderDOCX(data ProjectReportData) ([]byte, error) {
	var body strings.Builder

	writePara := func(text string, bold bool) {
		var escaped bytes.Buffer
		_ = xml.EscapeText(&escaped, []byte(text))
		rPr := ""
		if bold {
			rPr = "<w:rPr><w:b/></w:rPr>"
		}
		body.WriteString("<w:p><w:r>" + rPr + "<w:t xml:space=\"preserve\">" + escaped.String() + "</w:t></w:r></w:p>")
	}

	writeTableRow := func(cells []string, header bool, shadeHex string) {
		body.WriteString("<w:tr>")
		for _, cell := range cells {
			var escaped bytes.Buffer
			_ = xml.EscapeText(&escaped, []byte(cell))
			tcPr := ""
			if shadeHex != "" {
				tcPr = `<w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="` + shadeHex + `"/></w:tcPr>`
			}
			rPr := ""
			if header {
				rPr = "<w:rPr><w:b/></w:rPr>"
			}
			body.WriteString(`<w:tc>` + tcPr + `<w:p><w:r>` + rPr + `<w:t xml:space="preserve">` + escaped.String() + `</w:t></w:r></w:p></w:tc>`)
		}
		body.WriteString("</w:tr>")
	}

	code := "-"
	if data.Project.Code != nil && *data.Project.Code != "" {
		code = *data.Project.Code
	}
	projStatus := "-"
	if data.Project.Status != nil && *data.Project.Status != "" {
		projStatus = *data.Project.Status
	}

	writePara("Laporan Budget & Expense", true)
	writePara("Kode Proyek: "+code, false)
	writePara("Nama Proyek: "+data.Project.Name, false)
	writePara("Klien: "+data.Project.ClientName, false)
	writePara("Status Proyek: "+projStatus, false)
	writePara("Nilai Kontrak: "+FormatRupiah(data.Project.ContractAmount), false)
	writePara("Dibuat pada: "+data.GeneratedAt.Format("02 Jan 2006 15:04:05 WIB"), false)
	writePara("", false)

	writePara("Ringkasan", true)
	writePara(fmt.Sprintf(
		"Total Budget: %s | Total Expense: %s | Sisa: %s | Terpakai: %s | Status: %s",
		FormatRupiah(data.Usage.Totals.Budget),
		FormatRupiah(data.Usage.Totals.Expense),
		FormatRupiah(data.Usage.Totals.Remaining),
		formatPercentageID(data.Usage.Totals.Percentage),
		statusLabelID(data.Usage.Totals.BudgetStatus),
	), false)
	writePara("", false)

	writePara("Rincian per Kategori", true)
	body.WriteString(`<w:tbl><w:tblPr><w:tblBorders><w:top w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:bottom w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:left w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:right w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:insideH w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:insideV w:val="single" w:sz="4" w:space="0" w:color="auto"/></w:tblBorders></w:tblPr>`)
	writeTableRow([]string{"Kategori", "Budget", "Expense", "Sisa", "%", "Status"}, true, "DCE1E8")
	if len(data.Usage.Categories) == 0 {
		writeTableRow([]string{"Belum ada baris budget", "-", "-", "-", "-", "-"}, false, "")
	} else {
		for _, cat := range data.Usage.Categories {
			r, g, b := statusShadeRGB(cat.BudgetStatus)
			hex := fmt.Sprintf("%02X%02X%02X", r, g, b)
			writeTableRow([]string{
				cat.CategoryName,
				FormatRupiah(cat.BudgetAmount),
				FormatRupiah(cat.Expense),
				FormatRupiah(cat.Remaining),
				formatPercentageID(cat.Percentage),
				statusLabelID(cat.BudgetStatus),
			}, false, hex)
		}
	}
	body.WriteString("</w:tbl>")

	if len(data.Usage.Unbudgeted) > 0 {
		writePara("", false)
		writePara("Pengeluaran Tanpa Budget", true)
		body.WriteString(`<w:tbl>`)
		writeTableRow([]string{"Kategori", "Expense"}, true, "F0F0F0")
		for _, ub := range data.Usage.Unbudgeted {
			writeTableRow([]string{ub.CategoryName, FormatRupiah(ub.Expense)}, false, "")
		}
		body.WriteString("</w:tbl>")
	}

	if data.IncludeTransactions {
		writePara("", false)
		writePara("Lampiran Transaksi", true)
		if len(data.TransactionGroups) == 0 {
			writePara("Tidak ada transaksi aktif.", false)
		} else {
			for _, grp := range data.TransactionGroups {
				writePara(grp.CategoryName, true)
				body.WriteString(`<w:tbl>`)
				writeTableRow([]string{"Tanggal", "Deskripsi", "Vendor", "Referensi", "Jumlah"}, true, "DCE1E8")
				for _, tx := range grp.Items {
					writeTableRow([]string{
						tx.TransactionDate,
						tx.Description,
						tx.VendorName,
						tx.Reference,
						FormatRupiah(tx.Amount),
					}, false, "")
				}
				body.WriteString("</w:tbl>")
			}
		}
	}

	documentXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		body.String() +
		`<w:sectPr/></w:body></w:document>`

	contentTypesXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`</Types>`

	relsXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`</Relationships>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"[Content_Types].xml": contentTypesXML,
		"_rels/.rels":         relsXML,
		"word/document.xml":   documentXML,
	}
	for name, content := range files {
		fw, err := zw.Create(name)
		if err != nil {
			return nil, fmt.Errorf("create docx entry %s: %w", name, err)
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			return nil, fmt.Errorf("write docx entry %s: %w", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close docx zip: %w", err)
	}
	return buf.Bytes(), nil
}
