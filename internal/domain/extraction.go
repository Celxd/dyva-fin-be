package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ExtractionKind identifies what a document is being read for.
type ExtractionKind string

const (
	// ExtractionKindBudget reads planned costs (RAB, rencana anggaran) from any document.
	ExtractionKindBudget ExtractionKind = "budget"
	// ExtractionKindExpense reads actual spending (struk, nota, kwitansi, invoice, realisasi) from any document.
	ExtractionKindExpense ExtractionKind = "expense"
)

// ExtractionStatus represents the lifecycle state of a document extraction.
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

// Line types returned by the AI. Discounts carry a negative amount.
const (
	ExtractionLineTypeItem     = "item"
	ExtractionLineTypeDiscount = "discount"
	ExtractionLineTypeTax      = "tax"
	ExtractionLineTypeFee      = "fee"
)

// ErrUnsupportedMediaType indicates an unsupported uploaded file format (HTTP 415).
var ErrUnsupportedMediaType = errors.New("unsupported media type")

// ErrPayloadTooLarge indicates an uploaded file exceeds the size limit (HTTP 413).
var ErrPayloadTooLarge = errors.New("payload too large")

// ExtractionLine represents a single extracted money line in a draft.
// BudgetAmount holds the line total in rupiah for both kinds (planned cost for budget,
// actual spend for expense); discounts are negative.
type ExtractionLine struct {
	LineNo                int        `json:"line_no"`
	SourceText            string     `json:"source_text"`
	Description           string     `json:"description"`
	Section               *string    `json:"section"`
	LineType              string     `json:"line_type"`
	Qty                   *float64   `json:"qty"`
	Unit                  *string    `json:"unit"`
	UnitPrice             *int64     `json:"unit_price"`
	SuggestedCategoryName string     `json:"suggested_category_name"`
	CategoryID            *uuid.UUID `json:"category_id"`
	BudgetAmount          int64      `json:"budget_amount"`
}

// ExtractionDraft represents an in-memory extraction job and its result.
type ExtractionDraft struct {
	ExtractionID    uuid.UUID            `json:"extraction_id"`
	ProjectID       uuid.UUID            `json:"project_id"`
	UserID          uuid.UUID            `json:"-"`
	Kind            ExtractionKind       `json:"kind"`
	Status          ExtractionStatus     `json:"status"`
	Lines           []ExtractionLine     `json:"lines,omitempty"`
	SumOfLines      int64                `json:"sum_of_lines,omitempty"`
	DocumentTotal   *int64               `json:"document_total,omitempty"`
	TotalMismatch   bool                 `json:"total_mismatch,omitempty"`
	SourceSections  []string             `json:"source_sections,omitempty"`
	UnreadableLines []string             `json:"unreadable_lines,omitempty"`
	Problems        []string             `json:"problems,omitempty"`
	ErrorCode       *ExtractionErrorCode `json:"error_code,omitempty"`
	Message         *string              `json:"message,omitempty"`
	CreatedAt       time.Time            `json:"-"`
	ExpiresAt       time.Time            `json:"-"`
}

// OpenAIExtractedLine is a single money line returned by OpenAI structured output.
type OpenAIExtractedLine struct {
	SourceText            string   `json:"source_text"`
	Description           string   `json:"description"`
	Section               *string  `json:"section"`
	LineType              string   `json:"line_type"`
	Qty                   *float64 `json:"qty"`
	Unit                  *string  `json:"unit"`
	UnitPrice             *int64   `json:"unit_price"`
	LineTotal             int64    `json:"line_total"`
	SuggestedCategoryName *string  `json:"suggested_category_name"`
}

// OpenAIExtractionResult is the structured JSON output returned by OpenAI.
type OpenAIExtractionResult struct {
	Found           bool                  `json:"found"`
	SourceSections  []string              `json:"source_sections"`
	Lines           []OpenAIExtractedLine `json:"lines"`
	DocumentTotal   *int64                `json:"document_total"`
	UnreadableLines []string              `json:"unreadable_lines"`
}

// OpenAIExtractionInput is what gets sent to the AI for one document.
// Exactly one of File or Text is used: File for PDFs and images (sent as-is so scans
// and photos can be read), Text for formats that are converted to text first (DOCX, XLSX, CSV).
type OpenAIExtractionInput struct {
	Kind       ExtractionKind
	Filename   string
	MimeType   string
	File       []byte
	Text       string
	Categories []string
}

// DraftStore defines storage operations for in-memory extraction drafts.
type DraftStore interface {
	Save(draft ExtractionDraft)
	Get(id uuid.UUID) (ExtractionDraft, bool)
	Delete(id uuid.UUID)
}

// OpenAIExtractionClient extracts structured money lines from a document.
type OpenAIExtractionClient interface {
	Extract(ctx context.Context, input OpenAIExtractionInput) (OpenAIExtractionResult, error)
}

// ExtractionService defines operations for uploading, reviewing, confirming, and discarding extractions.
type ExtractionService interface {
	StartExtraction(ctx context.Context, kind ExtractionKind, projectID, userID uuid.UUID, filename string, fileBytes []byte) (ExtractionDraft, error)
	GetExtraction(ctx context.Context, extractionID, userID uuid.UUID) (ExtractionDraft, error)
	ConfirmExtraction(ctx context.Context, extractionID, userID uuid.UUID, lines []BudgetLineInput) (ProjectUsage, error)
	DeleteExtraction(ctx context.Context, extractionID, userID uuid.UUID) error
}
