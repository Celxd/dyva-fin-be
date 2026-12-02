package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ExtractionStatus represents the lifecycle state of a budget document extraction.
type ExtractionStatus string

const (
	ExtractionStatusProcessing ExtractionStatus = "processing"
	ExtractionStatusDone       ExtractionStatus = "done"
	ExtractionStatusFailed     ExtractionStatus = "failed"
	ExtractionStatusConfirmed  ExtractionStatus = "confirmed"
)

// ExtractionErrorCode represents machine-readable extraction failure codes.
type ExtractionErrorCode string

const (
	ExtractionErrNoTextExtracted    ExtractionErrorCode = "no_text_extracted"
	ExtractionErrUnsupportedContent ExtractionErrorCode = "unsupported_content"
	ExtractionErrAIUnavailable      ExtractionErrorCode = "ai_unavailable"
	ExtractionErrAIInvalidOutput    ExtractionErrorCode = "ai_invalid_output"
	ExtractionErrTimeout            ExtractionErrorCode = "timeout"
)

// ErrUnsupportedMediaType indicates an unsupported uploaded file format (HTTP 415).
var ErrUnsupportedMediaType = errors.New("unsupported media type")

// ErrPayloadTooLarge indicates an uploaded file exceeds the size limit (HTTP 413).
var ErrPayloadTooLarge = errors.New("payload too large")

// ExtractionLine represents a single extracted budget item in a draft.
type ExtractionLine struct {
	LineNo                int        `json:"line_no"`
	SourceText            string     `json:"source_text"`
	SuggestedCategoryName string     `json:"suggested_category_name"`
	CategoryID            *uuid.UUID `json:"category_id"`
	BudgetAmount          int64      `json:"budget_amount"`
}

// ExtractionDraft represents an in-memory budget extraction job and its result.
type ExtractionDraft struct {
	ExtractionID  uuid.UUID            `json:"extraction_id"`
	ProjectID     uuid.UUID            `json:"project_id"`
	UserID        uuid.UUID            `json:"-"`
	Status        ExtractionStatus     `json:"status"`
	Lines         []ExtractionLine     `json:"lines,omitempty"`
	SumOfLines    int64                `json:"sum_of_lines,omitempty"`
	DocumentTotal *int64               `json:"document_total,omitempty"`
	TotalMismatch bool                 `json:"total_mismatch,omitempty"`
	ErrorCode     *ExtractionErrorCode `json:"error_code,omitempty"`
	Message       *string              `json:"message,omitempty"`
	CreatedAt     time.Time            `json:"-"`
	ExpiresAt     time.Time            `json:"-"`
}

// OpenAIExtractedLine is a single budget item returned by OpenAI structured output.
type OpenAIExtractedLine struct {
	SourceText            string `json:"source_text"`
	SuggestedCategoryName string `json:"suggested_category_name"`
	BudgetAmount          int64  `json:"budget_amount"`
}

// OpenAIExtractionResult is the structured JSON output returned by OpenAI.
type OpenAIExtractionResult struct {
	Lines         []OpenAIExtractedLine `json:"lines"`
	DocumentTotal *int64                `json:"document_total"`
}

// DraftStore defines storage operations for in-memory extraction drafts.
type DraftStore interface {
	Save(draft ExtractionDraft)
	Get(id uuid.UUID) (ExtractionDraft, bool)
	Delete(id uuid.UUID)
}

// OpenAIExtractionClient extracts structured budget items from document text.
type OpenAIExtractionClient interface {
	ExtractBudget(ctx context.Context, documentText string) (OpenAIExtractionResult, error)
}

// ExtractionService defines operations for uploading, reviewing, confirming, and discarding extractions.
type ExtractionService interface {
	StartExtraction(ctx context.Context, projectID, userID uuid.UUID, filename string, fileBytes []byte) (ExtractionDraft, error)
	GetExtraction(ctx context.Context, extractionID, userID uuid.UUID) (ExtractionDraft, error)
	ConfirmExtraction(ctx context.Context, extractionID, userID uuid.UUID, lines []BudgetLineInput) (ProjectUsage, error)
	DeleteExtraction(ctx context.Context, extractionID, userID uuid.UUID) error
}
