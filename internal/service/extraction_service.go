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
	"time"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type extractionService struct {
	projectRepo    domain.ProjectRepository
	transactionSvc domain.TransactionService
	draftStore     domain.DraftStore
	aiClient       domain.OpenAIExtractionClient
	cfg            config.ExtractionConfig
	sem            chan struct{}
	logger         *slog.Logger
	wg             sync.WaitGroup
	nowFn          func() time.Time
}

// NewExtractionService creates an ExtractionService with bounded concurrency.
// Confirmed lines are saved through the TransactionService: budget lines as "planned"
// transactions, expense lines as "realized" transactions.
func NewExtractionService(
	projectRepo domain.ProjectRepository,
	transactionSvc domain.TransactionService,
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
		projectRepo:    projectRepo,
		transactionSvc: transactionSvc,
		draftStore:     draftStore,
		aiClient:       aiClient,
		cfg:            cfg,
		sem:            make(chan struct{}, maxConc),
		logger:         logger,
		nowFn:          time.Now,
	}
}

func (s *extractionService) StartExtraction(ctx context.Context, kind domain.ExtractionKind, projectID int32, userID uuid.UUID, filename string, fileBytes []byte) (domain.ExtractionDraft, error) {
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

	input := domain.OpenAIExtractionInput{
		Kind:     draft.Kind,
		Filename: filename,
		MimeType: fileType.mimeType(),
	}
	if fileType.sentAsFile() {
		input.File = data
	} else {
		text, err := ExtractPlainText(data, s.cfg.MaxInputChars)
		if err != nil {
			s.markFailed(draft, err)
			return
		}
		input.Text = text
	}

	aiResult, err := s.aiClient.Extract(context.Background(), input)
	if err != nil {
		s.markFailed(draft, err)
		return
	}

	lines := make([]domain.ExtractionLine, 0, len(aiResult.Lines))
	var sumOfLines int64
	for i, l := range aiResult.Lines {
		lineType := l.LineType
		if lineType == "" {
			lineType = domain.ExtractionLineTypeItem
		}
		sumOfLines += l.LineTotal
		lines = append(lines, domain.ExtractionLine{
			LineNo:      i + 1,
			SourceText:  l.SourceText,
			Description: l.Description,
			Section:     l.Section,
			LineType:    lineType,
			Qty:         l.Qty,
			Unit:        l.Unit,
			UnitPrice:   l.UnitPrice,
			Amount:      l.LineTotal,
		})
	}

	draft.Status = domain.ExtractionStatusDone
	draft.DocumentDate = validDate(aiResult.DocumentDate)
	draft.Lines = lines
	draft.SumOfLines = sumOfLines
	draft.DocumentTotal = aiResult.DocumentTotal
	draft.TotalMismatch = aiResult.DocumentTotal != nil && *aiResult.DocumentTotal != sumOfLines
	draft.SourceSections = aiResult.SourceSections
	draft.UnreadableLines = aiResult.UnreadableLines
	draft.Problems = checkExtraction(draft.Kind, aiResult.Found, lines, sumOfLines, aiResult.DocumentTotal, aiResult.UnreadableLines)
	s.draftStore.Save(draft)
}

// validDate keeps the AI's document date only if it is a real YYYY-MM-DD date.
func validDate(raw *string) *string {
	if raw == nil {
		return nil
	}
	d, err := civil.ParseDate(strings.TrimSpace(*raw))
	if err != nil || !d.IsValid() {
		return nil
	}
	out := d.String()
	return &out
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

	for _, l := range lines {
		label := l.Description
		if label == "" {
			label = l.SourceText
		}
		if l.LineType == domain.ExtractionLineTypeItem && l.Qty != nil && l.UnitPrice != nil {
			expected := int64(math.Round(*l.Qty * float64(*l.UnitPrice)))
			if expected != l.Amount {
				problems = append(problems, fmt.Sprintf(
					"Baris %d (%s): %s x %s = %s, tapi tertulis %s.",
					l.LineNo, label, formatQty(*l.Qty), formatRupiah(*l.UnitPrice), formatRupiah(expected), formatRupiah(l.Amount),
				))
			}
		}
		if l.Amount < 0 && l.LineType != domain.ExtractionLineTypeDiscount {
			problems = append(problems, fmt.Sprintf("Baris %d (%s) bernilai negatif tapi bukan diskon.", l.LineNo, label))
		}
	}

	if len(unreadable) > 0 {
		problems = append(problems, fmt.Sprintf("%d baris tidak terbaca dengan jelas: %s", len(unreadable), strings.Join(unreadable, " | ")))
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

// ConfirmExtraction saves the reviewed lines as transactions of the draft's project.
// If any line fails to save, the transactions already created for this confirmation are
// deleted again so the project is not left with half a document.
func (s *extractionService) ConfirmExtraction(ctx context.Context, extractionID, userID uuid.UUID, input domain.ConfirmExtractionInput) ([]domain.Transaction, error) {
	draft, ok := s.draftStore.Get(extractionID)
	if !ok || draft.UserID != userID {
		return nil, domain.ErrNotFound
	}
	if draft.Status != domain.ExtractionStatusDone {
		return nil, fmt.Errorf("%w: extraction cannot be confirmed in status %q", domain.ErrConflict, draft.Status)
	}
	if len(input.Lines) == 0 {
		return nil, fmt.Errorf("%w: at least one line is required", domain.ErrUnprocessable)
	}

	defaultDate := civil.DateOf(s.nowFn())
	if draft.DocumentDate != nil {
		if d, err := civil.ParseDate(*draft.DocumentDate); err == nil {
			defaultDate = d
		}
	}
	if input.Date != nil {
		defaultDate = *input.Date
	}

	for i, l := range input.Lines {
		if strings.TrimSpace(l.Description) == "" {
			return nil, fmt.Errorf("%w: line %d has an empty description", domain.ErrUnprocessable, i+1)
		}
		if l.Amount <= 0 {
			return nil, fmt.Errorf("%w: line %d must have a positive amount", domain.ErrUnprocessable, i+1)
		}
	}

	created := make([]domain.Transaction, 0, len(input.Lines))
	for _, l := range input.Lines {
		date := defaultDate
		if l.Date != nil {
			date = *l.Date
		}
		tx, err := s.transactionSvc.CreateTransaction(ctx, domain.CreateTransactionInput{
			ProjectID:       draft.ProjectID,
			Direction:       "out",
			Stage:           draft.Kind.TransactionStage(),
			TransactionDate: date,
			Description:     strings.TrimSpace(l.Description),
			Amount:          l.Amount,
			CreatedBy:       userID,
		})
		if err != nil {
			s.rollback(created)
			return nil, fmt.Errorf("save extracted line as transaction: %w", err)
		}
		created = append(created, tx)
	}

	draft.Status = domain.ExtractionStatusConfirmed
	draft.TransactionIDs = make([]uuid.UUID, 0, len(created))
	for _, tx := range created {
		draft.TransactionIDs = append(draft.TransactionIDs, tx.TransactionID)
	}
	s.draftStore.Save(draft)

	return created, nil
}

func (s *extractionService) rollback(created []domain.Transaction) {
	for _, tx := range created {
		if err := s.transactionSvc.DeleteTransaction(context.Background(), tx.TransactionID); err != nil {
			s.logger.Error("failed to roll back transaction from extraction",
				slog.String("transaction_id", tx.TransactionID.String()),
				slog.Any("error", err),
			)
		}
	}
}

func (s *extractionService) DeleteExtraction(ctx context.Context, extractionID, userID uuid.UUID) error {
	draft, ok := s.draftStore.Get(extractionID)
	if !ok || draft.UserID != userID {
		return domain.ErrNotFound
	}
	s.draftStore.Delete(extractionID)
	return nil
}
