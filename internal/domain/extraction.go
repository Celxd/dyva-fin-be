package domain

import (
	"context"
	"errors"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

// ExtractionKind identifies what a document is being read for.
type ExtractionKind string

const (
	// ExtractionKindBudget reads planned costs (RAB, rencana anggaran) from any document.
	// Confirmed lines become transactions with stage "planned".
	ExtractionKindBudget ExtractionKind = "budget"
	// ExtractionKindExpense reads actual spending (struk, nota, kwitansi, invoice, realisasi) from any document.
	// Confirmed lines become transactions with stage "realized".
	ExtractionKindExpense ExtractionKind = "expense"
)

// TransactionStage returns the transaction stage that confirmed lines of this kind are saved with.
func (k ExtractionKind) TransactionStage() string {
	if k == ExtractionKindExpense {
		return "realized"
	}
	return "planned"
}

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

var (
	// ErrUnsupportedMediaType indicates an unsupported uploaded file format (HTTP 415).
	ErrUnsupportedMediaType = errors.New("unsupported media type")
	// ErrPayloadTooLarge indicates an uploaded file exceeds the size limit (HTTP 413).
	ErrPayloadTooLarge = errors.New("payload too large")
)

// ExtractionLine is a single money line found in a document. Amount is the line total in rupiah;
// discounts are negative.
type ExtractionLine struct {
	LineNo      int      `json:"line_no"`
	SourceText  string   `json:"source_text"`
	Description string   `json:"description"`
	Section     *string  `json:"section"`
	LineType    string   `json:"line_type"`
	Qty         *float64 `json:"qty"`
	Unit        *string  `json:"unit"`
	UnitPrice   *int64   `json:"unit_price"`
	Amount      int64    `json:"amount"`
}

// ExtractionDraft is an in-memory extraction job and its result, waiting for a person to review it.
type ExtractionDraft struct {
	ExtractionID    uuid.UUID            `json:"extraction_id"`
	ProjectID       int32                `json:"project_id"`
	UserID          uuid.UUID            `json:"-"`
	Kind            ExtractionKind       `json:"kind"`
	Status          ExtractionStatus     `json:"status"`
	DocumentDate    *string              `json:"document_date,omitempty"`
	Lines           []ExtractionLine     `json:"lines,omitempty"`
	SumOfLines      int64                `json:"sum_of_lines,omitempty"`
	DocumentTotal   *int64               `json:"document_total,omitempty"`
	TotalMismatch   bool                 `json:"total_mismatch,omitempty"`
	SourceSections  []string             `json:"source_sections,omitempty"`
	UnreadableLines []string             `json:"unreadable_lines,omitempty"`
	Problems        []string             `json:"problems,omitempty"`
	TransactionIDs  []uuid.UUID          `json:"transaction_ids,omitempty"`
	ErrorCode       *ExtractionErrorCode `json:"error_code,omitempty"`
	Message         *string              `json:"message,omitempty"`
	CreatedAt       time.Time            `json:"-"`
	ExpiresAt       time.Time            `json:"-"`
}

// OpenAIExtractedLine is a single money line returned by OpenAI structured output.
type OpenAIExtractedLine struct {
	SourceText  string   `json:"source_text"`
	Description string   `json:"description"`
	Section     *string  `json:"section"`
	LineType    string   `json:"line_type"`
	Qty         *float64 `json:"qty"`
	Unit        *string  `json:"unit"`
	UnitPrice   *int64   `json:"unit_price"`
	LineTotal   int64    `json:"line_total"`
}

// OpenAIExtractionResult is the structured JSON output returned by OpenAI.
type OpenAIExtractionResult struct {
	Found           bool                  `json:"found"`
	DocumentDate    *string               `json:"document_date"`
	SourceSections  []string              `json:"source_sections"`
	Lines           []OpenAIExtractedLine `json:"lines"`
	DocumentTotal   *int64                `json:"document_total"`
	UnreadableLines []string              `json:"unreadable_lines"`
}

// OpenAIExtractionInput is what gets sent to the AI for one document.
// File is sent as-is (PDF incl. scans, photos, DOCX, XLSX); Text is used for plain-text formats (CSV, TXT).
type OpenAIExtractionInput struct {
	Kind     ExtractionKind
	Filename string
	MimeType string
	File     []byte
	Text     string
}

// ConfirmExtractionLine is one reviewed line to save as a transaction.
type ConfirmExtractionLine struct {
	Description string
	Amount      int64
	Date        *civil.Date
}

// ConfirmExtractionInput holds the reviewed lines. Date applies to lines without their own date;
// if it is also empty, the document date found by the AI is used, then today.
type ConfirmExtractionInput struct {
	Lines []ConfirmExtractionLine
	Date  *civil.Date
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

// ExtractionService reads documents with AI, lets a person review the result, and saves it as transactions.
type ExtractionService interface {
	StartExtraction(ctx context.Context, kind ExtractionKind, projectID int32, userID uuid.UUID, filename string, fileBytes []byte) (ExtractionDraft, error)
	GetExtraction(ctx context.Context, extractionID, userID uuid.UUID) (ExtractionDraft, error)
	ConfirmExtraction(ctx context.Context, extractionID, userID uuid.UUID, input ConfirmExtractionInput) ([]Transaction, error)
	DeleteExtraction(ctx context.Context, extractionID, userID uuid.UUID) error
}
