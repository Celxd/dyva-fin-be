package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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

func (s *extractionService) StartExtraction(ctx context.Context, projectID, userID uuid.UUID, filename string, fileBytes []byte) (domain.ExtractionDraft, error) {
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

	draft := domain.ExtractionDraft{
		ExtractionID: uuid.New(),
		ProjectID:    projectID,
		UserID:       userID,
		Status:       domain.ExtractionStatusProcessing,
	}
	s.draftStore.Save(draft)

	// Copy bytes so caller buffers can be freed safely.
	dataCopy := make([]byte, len(fileBytes))
	copy(dataCopy, fileBytes)

	s.wg.Add(1)
	go s.processInBackground(draft.ExtractionID, fileType, dataCopy)

	return draft, nil
}

func (s *extractionService) processInBackground(extractionID uuid.UUID, fileType detectedFileType, data []byte) {
	defer s.wg.Done()

	s.sem <- struct{}{}
	defer func() { <-s.sem }()

	draft, ok := s.draftStore.Get(extractionID)
	if !ok {
		return
	}

	text, err := ExtractTextFromDocument(fileType, data, s.cfg.MaxInputChars)
	if err != nil {
		s.markFailed(draft, err)
		return
	}

	bgCtx := context.Background()
	aiResult, err := s.aiClient.ExtractBudget(bgCtx, text)
	if err != nil {
		s.markFailed(draft, err)
		return
	}

	categories, err := s.masterRepo.ListAllActiveCategories(bgCtx)
	if err != nil {
		s.markFailed(draft, &OpenAIClientError{
			Code:    domain.ExtractionErrAIUnavailable,
			Message: "Failed to load active categories.",
		})
		return
	}

	catByName := make(map[string]uuid.UUID, len(categories))
	for _, c := range categories {
		catByName[strings.ToLower(strings.TrimSpace(c.Name))] = c.CategoryID
	}

	lines := make([]domain.ExtractionLine, 0, len(aiResult.Lines))
	var sumOfLines int64
	for i, l := range aiResult.Lines {
		var catIDPtr *uuid.UUID
		key := strings.ToLower(strings.TrimSpace(l.SuggestedCategoryName))
		if matchedID, found := catByName[key]; found {
			idCopy := matchedID
			catIDPtr = &idCopy
		}
		sumOfLines += l.BudgetAmount
		lines = append(lines, domain.ExtractionLine{
			LineNo:                i + 1,
			SourceText:            l.SourceText,
			SuggestedCategoryName: l.SuggestedCategoryName,
			CategoryID:            catIDPtr,
			BudgetAmount:          l.BudgetAmount,
		})
	}

	totalMismatch := aiResult.DocumentTotal != nil && *aiResult.DocumentTotal != sumOfLines

	draft.Status = domain.ExtractionStatusDone
	draft.Lines = lines
	draft.SumOfLines = sumOfLines
	draft.DocumentTotal = aiResult.DocumentTotal
	draft.TotalMismatch = totalMismatch
	s.draftStore.Save(draft)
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
