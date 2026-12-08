package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type extractionService struct {
	projectRepo domain.ProjectRepository
	masterRepo  domain.MasterDataRepository
	budgetSvc   domain.BudgetService
	draftStore  domain.DraftStore
	aiClient    domain.OpenAIExtractionClient
	cfg         config.ExtractionConfig
	sem         chan struct{}
	logger      *slog.Logger
	wg          sync.WaitGroup
}

// NewExtractionService creates an ExtractionService with bounded concurrency.
func NewExtractionService(
	projectRepo domain.ProjectRepository,
	masterRepo domain.MasterDataRepository,
	budgetSvc domain.BudgetService,
	draftStore domain.DraftStore,
	aiClient domain.OpenAIExtractionClient,
	cfg config.ExtractionConfig,
	logger *slog.Logger,
) domain.ExtractionService {
	if logger == nil {
		logger = slog.Default()
	}
	maxConc := cfg.MaxConcurrent
	if maxConc <= 0 {
		maxConc = 2
	}
	return &extractionService{
		projectRepo: projectRepo,
		masterRepo:  masterRepo,
		budgetSvc:   budgetSvc,
		draftStore:  draftStore,
		aiClient:    aiClient,
		cfg:         cfg,
		sem:         make(chan struct{}, maxConc),
		logger:      logger,
	}
}

func (s *extractionService) StartExtraction(ctx context.Context, kind domain.ExtractionKind, projectID, userID uuid.UUID, filename string, fileBytes []byte) (domain.ExtractionDraft, error) {
	if kind != domain.ExtractionKindBudget && kind != domain.ExtractionKindExpense {
		return domain.ExtractionDraft{}, fmt.Errorf("%w: unknown extraction kind %q", domain.ErrUnprocessable, kind)
	}
	if _, err := s.projectRepo.GetByID(ctx, projectID); err != nil {
		return domain.ExtractionDraft{}, err
	}

	maxBytes := int64(s.cfg.MaxFileMB) * 1024 * 1024
	if maxBytes > 0 && int64(len(fileBytes)) > maxBytes {
		return domain.ExtractionDraft{}, fmt.Errorf("%w: file exceeds %d MB limit", domain.ErrPayloadTooLarge, s.cfg.MaxFileMB)
	}

	fileType, err := DetectFileType(filename, fileBytes)
	if err != nil {
		return domain.ExtractionDraft{}, err
	}

	if fileType == fileTypePDF && s.cfg.MaxPDFPages > 0 {
		if pages := CountPDFPages(fileBytes); pages > s.cfg.MaxPDFPages {
			return domain.ExtractionDraft{}, fmt.Errorf("%w: PDF has %d pages; the maximum is %d", domain.ErrUnprocessable, pages, s.cfg.MaxPDFPages)
		}
	}

	draft := domain.ExtractionDraft{
		ExtractionID: uuid.New(),
		ProjectID:    projectID,
		UserID:       userID,
		Kind:         kind,
		Status:       domain.ExtractionStatusProcessing,
	}
	s.draftStore.Save(draft)

	// Copy bytes so caller buffers can be freed safely.
	dataCopy := make([]byte, len(fileBytes))
	copy(dataCopy, fileBytes)

	s.wg.Add(1)
	go s.processInBackground(draft.ExtractionID, filename, fileType, dataCopy)

	return draft, nil
}

func (s *extractionService) processInBackground(extractionID uuid.UUID, filename string, fileType detectedFileType, data []byte) {
	defer s.wg.Done()

	s.sem <- struct{}{}
	defer func() { <-s.sem }()

	draft, ok := s.draftStore.Get(extractionID)
	if !ok {
		return
	}
	kind := draft.Kind
	if kind == "" {
		kind = domain.ExtractionKindBudget
	}

	bgCtx := context.Background()

	categories, err := s.masterRepo.ListAllActiveCategories(bgCtx)
	if err != nil {
		s.markFailed(draft, &OpenAIClientError{
			Code:    domain.ExtractionErrAIUnavailable,
			Message: "Failed to load active categories.",
		})
		return
	}
	catByName := make(map[string]uuid.UUID, len(categories))
	categoryNames := make([]string, 0, len(categories))
	for _, c := range categories {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		catByName[strings.ToLower(name)] = c.CategoryID
		categoryNames = append(categoryNames, name)
	}

	input := domain.OpenAIExtractionInput{
		Kind:       kind,
		Filename:   filename,
		MimeType:   fileType.mimeType(),
		Categories: categoryNames,
	}
	if fileType.sentAsFile() {
		// PDFs (including scans) and photos go to the AI as-is.
		input.File = data
	} else {
		text, err := ExtractTextFromDocument(fileType, data, s.cfg.MaxInputChars)
		if err != nil {
			s.markFailed(draft, err)
			return
		}
		input.Text = text
	}

	aiResult, err := s.aiClient.Extract(bgCtx, input)
	if err != nil {
		s.markFailed(draft, err)
		return
	}

	lines := make([]domain.ExtractionLine, 0, len(aiResult.Lines))
	var sumOfLines int64
	for i, l := range aiResult.Lines {
		var catIDPtr *uuid.UUID
		suggested := ""
		if l.SuggestedCategoryName != nil {
			suggested = strings.TrimSpace(*l.SuggestedCategoryName)
			if matchedID, found := catByName[strings.ToLower(suggested)]; found {
				idCopy := matchedID
				catIDPtr = &idCopy
			}
		}
		lineType := l.LineType
		if lineType == "" {
			lineType = domain.ExtractionLineTypeItem
		}
		sumOfLines += l.LineTotal
		lines = append(lines, domain.ExtractionLine{
			LineNo:                i + 1,
			SourceText:            l.SourceText,
			Description:           l.Description,
			Section:               l.Section,
			LineType:              lineType,
			Qty:                   l.Qty,
			Unit:                  l.Unit,
			UnitPrice:             l.UnitPrice,
			SuggestedCategoryName: suggested,
			CategoryID:            catIDPtr,
			BudgetAmount:          l.LineTotal,
		})
	}

	totalMismatch := aiResult.DocumentTotal != nil && *aiResult.DocumentTotal != sumOfLines

	draft.Status = domain.ExtractionStatusDone
	draft.Kind = kind
	draft.Lines = lines
	draft.SumOfLines = sumOfLines
	draft.DocumentTotal = aiResult.DocumentTotal
	draft.TotalMismatch = totalMismatch
	draft.SourceSections = aiResult.SourceSections
	draft.UnreadableLines = aiResult.UnreadableLines
	draft.Problems = checkExtraction(kind, aiResult.Found, lines, sumOfLines, aiResult.DocumentTotal, aiResult.UnreadableLines)
	s.draftStore.Save(draft)
}

// checkExtraction runs the arithmetic and completeness checks in code (not by the AI)
// and returns human-readable problems for the reviewer. Messages are in Indonesian
// because they are shown to end users.
func checkExtraction(kind domain.ExtractionKind, found bool, lines []domain.ExtractionLine, sum int64, documentTotal *int64, unreadable []string) []string {
	var problems []string

	if !found || len(lines) == 0 {
		if kind == domain.ExtractionKindExpense {
			problems = append(problems, "Tidak ditemukan rincian pengeluaran di dokumen ini.")
		} else {
			problems = append(problems, "Tidak ditemukan rincian anggaran di dokumen ini.")
		}
		return problems
	}

	if documentTotal != nil && *documentTotal != sum {
		problems = append(problems, fmt.Sprintf(
			"Jumlah semua baris = %s, tapi total di dokumen = %s (selisih %s).",
			formatRupiah(sum), formatRupiah(*documentTotal), formatRupiah(*documentTotal-sum),
		))
	}

	uncategorized := 0
	for _, l := range lines {
		label := l.Description
		if label == "" {
			label = l.SourceText
		}
		if l.LineType == domain.ExtractionLineTypeItem && l.Qty != nil && l.UnitPrice != nil {
			expected := int64(math.Round(*l.Qty * float64(*l.UnitPrice)))
			if expected != l.BudgetAmount {
				problems = append(problems, fmt.Sprintf(
					"Baris %d (%s): %s x %s = %s, tapi tertulis %s.",
					l.LineNo, label, formatQty(*l.Qty), formatRupiah(*l.UnitPrice), formatRupiah(expected), formatRupiah(l.BudgetAmount),
				))
			}
		}
		if l.BudgetAmount < 0 && l.LineType != domain.ExtractionLineTypeDiscount {
			problems = append(problems, fmt.Sprintf("Baris %d (%s) bernilai negatif tapi bukan diskon.", l.LineNo, label))
		}
		if l.CategoryID == nil && l.LineType == domain.ExtractionLineTypeItem {
			uncategorized++
		}
	}

	if len(unreadable) > 0 {
		problems = append(problems, fmt.Sprintf("%d baris tidak terbaca dengan jelas: %s", len(unreadable), strings.Join(unreadable, " | ")))
	}
	if uncategorized > 0 {
		problems = append(problems, fmt.Sprintf("%d baris belum punya kategori; pilih kategorinya sebelum menyimpan.", uncategorized))
	}

	return problems
}

// formatRupiah formats an amount with Indonesian thousand separators, e.g. 1500000 -> "Rp1.500.000".
func formatRupiah(n int64) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, ch := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	return sign + "Rp" + b.String()
}

func formatQty(q float64) string {
	return strconv.FormatFloat(q, 'f', -1, 64)
}

func (s *extractionService) markFailed(draft domain.ExtractionDraft, err error) {
	code := domain.ExtractionErrAIUnavailable
	msg := "Extraction failed."

	var parseErr *ExtractionParseError
	var aiErr *OpenAIClientError
	switch {
	case errors.As(err, &parseErr):
		code = parseErr.Code
		msg = parseErr.Message
	case errors.As(err, &aiErr):
		code = aiErr.Code
		msg = aiErr.Message
	}

	draft.Status = domain.ExtractionStatusFailed
	draft.ErrorCode = &code
	draft.Message = &msg
	s.draftStore.Save(draft)
}

func (s *extractionService) GetExtraction(ctx context.Context, extractionID, userID uuid.UUID) (domain.ExtractionDraft, error) {
	draft, ok := s.draftStore.Get(extractionID)
	if !ok || draft.UserID != userID {
		return domain.ExtractionDraft{}, domain.ErrNotFound
	}
	return draft, nil
}

func (s *extractionService) ConfirmExtraction(ctx context.Context, extractionID, userID uuid.UUID, lines []domain.BudgetLineInput) (domain.ProjectUsage, error) {
	draft, ok := s.draftStore.Get(extractionID)
	if !ok || draft.UserID != userID {
		return domain.ProjectUsage{}, domain.ErrNotFound
	}
	if draft.Kind == domain.ExtractionKindExpense {
		// Saving expenses needs a "create transaction" feature, which the backend does not have yet.
		return domain.ProjectUsage{}, fmt.Errorf("%w: expense extractions cannot be confirmed yet; save the lines as transactions instead", domain.ErrConflict)
	}
	if draft.Status != domain.ExtractionStatusDone {
		return domain.ProjectUsage{}, fmt.Errorf("%w: extraction cannot be confirmed in status %q", domain.ErrConflict, draft.Status)
	}

	usage, err := s.budgetSvc.UpsertBudgetLines(ctx, draft.ProjectID, lines)
	if err != nil {
		return domain.ProjectUsage{}, err
	}

	draft.Status = domain.ExtractionStatusConfirmed
	s.draftStore.Save(draft)

	return usage, nil
}

func (s *extractionService) DeleteExtraction(ctx context.Context, extractionID, userID uuid.UUID) error {
	draft, ok := s.draftStore.Get(extractionID)
	if !ok || draft.UserID != userID {
		return domain.ErrNotFound
	}
	s.draftStore.Delete(extractionID)
	return nil
}
