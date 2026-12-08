package handler

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/middleware"

	"cloud.google.com/go/civil"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type confirmExtractionLineRequest struct {
	Description string  `json:"description" binding:"required"`
	Amount      *int64  `json:"amount" binding:"required,gt=0"`
	Date        *string `json:"date"`
}

type confirmExtractionRequest struct {
	Date  *string                        `json:"date"`
	Lines []confirmExtractionLineRequest `json:"lines" binding:"required,min=1,dive"`
}

// ExtractionHandler handles HTTP endpoints for AI document extraction.
type ExtractionHandler struct {
	service   domain.ExtractionService
	maxFileMB int
	logger    *slog.Logger
}

// NewExtractionHandler creates an ExtractionHandler.
func NewExtractionHandler(service domain.ExtractionService, maxFileMB int, logger *slog.Logger) *ExtractionHandler {
	if logger == nil {
		logger = slog.Default()
	}
	if maxFileMB <= 0 {
		maxFileMB = 20
	}
	return &ExtractionHandler{
		service:   service,
		maxFileMB: maxFileMB,
		logger:    logger,
	}
}

// RegisterRoutes registers the extraction review endpoints:
//
//	GET    /extractions/:id          poll status and result
//	POST   /extractions/:id/confirm  save the reviewed lines as transactions
//	DELETE /extractions/:id          discard a draft
func (h *ExtractionHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	extractions := rg.Group("/extractions", authMiddleware)
	{
		extractions.GET("/:id", h.Get)
		extractions.POST("/:id/confirm", h.Confirm)
		extractions.DELETE("/:id", h.Delete)
	}
}

// RegisterProjectRoutes registers the upload endpoints on the authenticated project route group:
//
//	POST /projects/:id/budget-extractions   read planned costs (RAB) from any document
//	POST /projects/:id/expense-extractions  read actual spending (struk, nota, ...) from any document
func (h *ExtractionHandler) RegisterProjectRoutes(projects *gin.RouterGroup) {
	projects.POST("/:id/budget-extractions", h.UploadBudget)
	projects.POST("/:id/expense-extractions", h.UploadExpense)
}

// UploadBudget starts a budget (planned cost) extraction.
func (h *ExtractionHandler) UploadBudget(c *gin.Context) {
	h.upload(c, domain.ExtractionKindBudget)
}

// UploadExpense starts an expense (actual spending) extraction.
func (h *ExtractionHandler) UploadExpense(c *gin.Context) {
	h.upload(c, domain.ExtractionKindExpense)
}

func (h *ExtractionHandler) upload(c *gin.Context, kind domain.ExtractionKind) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		apierror.Unauthorized(c, "Invalid access token.")
		return
	}
	projectID, ok := parseInt32Param(c, "id", "project")
	if !ok {
		return
	}

	maxBytes := int64(h.maxFileMB) * 1024 * 1024
	// Allow slight multipart overhead above maxFileMB before enforcing exact file size.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes+1024*1024)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			apierror.PayloadTooLarge(c, "Uploaded file exceeds maximum allowed size.")
			return
		}
		apierror.BadRequest(c, "Missing or invalid 'file' multipart field.")
		return
	}
	if fileHeader.Size > maxBytes {
		apierror.PayloadTooLarge(c, "Uploaded file exceeds maximum allowed size.")
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		apierror.BadRequest(c, "Failed to open uploaded file.")
		return
	}
	defer func() { _ = f.Close() }()

	fileBytes, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		apierror.BadRequest(c, "Failed to read uploaded file.")
		return
	}
	if int64(len(fileBytes)) > maxBytes {
		apierror.PayloadTooLarge(c, "Uploaded file exceeds maximum allowed size.")
		return
	}

	draft, err := h.service.StartExtraction(c.Request.Context(), kind, projectID, userID, fileHeader.Filename, fileBytes)
	if err != nil {
		h.handleError(c, err, "Project not found.", "failed to start extraction")
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"extraction_id": draft.ExtractionID,
		"kind":          draft.Kind,
		"status":        draft.Status,
	})
}

func (h *ExtractionHandler) Get(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		apierror.Unauthorized(c, "Invalid access token.")
		return
	}
	id, ok := parseExtractionID(c)
	if !ok {
		return
	}

	draft, err := h.service.GetExtraction(c.Request.Context(), id, userID)
	if err != nil {
		h.handleError(c, err, "Extraction not found.", "failed to get extraction")
		return
	}
	c.JSON(http.StatusOK, draft)
}

func (h *ExtractionHandler) Confirm(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		apierror.Unauthorized(c, "Invalid access token.")
		return
	}
	id, ok := parseExtractionID(c)
	if !ok {
		return
	}

	var req confirmExtractionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}

	input := domain.ConfirmExtractionInput{Lines: make([]domain.ConfirmExtractionLine, 0, len(req.Lines))}
	if req.Date != nil {
		d, ok := parseConfirmDate(c, *req.Date, "date")
		if !ok {
			return
		}
		input.Date = &d
	}
	for _, l := range req.Lines {
		line := domain.ConfirmExtractionLine{Description: l.Description, Amount: *l.Amount}
		if l.Date != nil {
			d, ok := parseConfirmDate(c, *l.Date, "lines.date")
			if !ok {
				return
			}
			line.Date = &d
		}
		input.Lines = append(input.Lines, line)
	}

	transactions, err := h.service.ConfirmExtraction(c.Request.Context(), id, userID, input)
	if err != nil {
		h.handleError(c, err, "Extraction not found.", "failed to confirm extraction")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"transactions": transactions})
}

func (h *ExtractionHandler) Delete(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		apierror.Unauthorized(c, "Invalid access token.")
		return
	}
	id, ok := parseExtractionID(c)
	if !ok {
		return
	}

	if err := h.service.DeleteExtraction(c.Request.Context(), id, userID); err != nil {
		h.handleError(c, err, "Extraction not found.", "failed to delete extraction")
		return
	}
	c.Status(http.StatusNoContent)
}

func parseExtractionID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		apierror.BadRequest(c, "Invalid extraction ID format.", apierror.FieldViolation{
			Field:       "id",
			Description: "Must be a valid UUID.",
		})
		return uuid.Nil, false
	}
	return id, true
}

func parseConfirmDate(c *gin.Context, raw, field string) (civil.Date, bool) {
	d, err := civil.ParseDate(raw)
	if err != nil {
		apierror.BadRequest(c, "Invalid date.", apierror.FieldViolation{
			Field:       field,
			Description: "Must be a valid date in YYYY-MM-DD format.",
		})
		return civil.Date{}, false
	}
	return d, true
}

func (h *ExtractionHandler) handleError(c *gin.Context, err error, notFoundMsg, logMsg string) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		apierror.NotFound(c, notFoundMsg)
	case errors.Is(err, domain.ErrConflict):
		apierror.Conflict(c, err.Error())
	case errors.Is(err, domain.ErrUnprocessable):
		apierror.UnprocessableEntity(c, err.Error())
	case errors.Is(err, domain.ErrUnsupportedMediaType):
		apierror.UnsupportedMediaType(c, err.Error())
	case errors.Is(err, domain.ErrPayloadTooLarge):
		apierror.PayloadTooLarge(c, err.Error())
	default:
		h.logger.ErrorContext(c.Request.Context(), logMsg, slog.Any("error", err))
		apierror.Internal(c, "An internal error occurred.")
	}
}
