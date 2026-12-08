package handler

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type confirmExtractionLineRequest struct {
	CategoryID   string `json:"category_id" binding:"required,uuid"`
	BudgetAmount *int64 `json:"budget_amount" binding:"required,gt=0"`
}

type confirmExtractionRequest struct {
	Lines []confirmExtractionLineRequest `json:"lines" binding:"required,min=1,dive"`
}

// ExtractionHandler handles HTTP endpoints for AI document extraction (budget and expense).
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
		maxFileMB = 10
	}
	return &ExtractionHandler{
		service:   service,
		maxFileMB: maxFileMB,
		logger:    logger,
	}
}

// RegisterRoutes registers extraction endpoints on the given router group.
//
//	POST   /projects/:id/budget-extractions   read planned costs (RAB) from any document
//	POST   /projects/:id/expense-extractions  read actual spending (struk, nota, ...) from any document
//	GET    /extractions/:id                   poll status and result (both kinds)
//	POST   /extractions/:id/confirm           save a budget extraction
//	DELETE /extractions/:id                   discard a draft
//
// /budget-extractions/:id is kept as an alias of /extractions/:id for backward compatibility.
func (h *ExtractionHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	projects := rg.Group("/projects", authMiddleware)
	{
		projects.POST("/:id/budget-extractions", h.Upload)
		projects.POST("/:id/expense-extractions", h.UploadExpense)
	}

	for _, prefix := range []string{"/extractions", "/budget-extractions"} {
		extractions := rg.Group(prefix, authMiddleware)
		extractions.GET("/:id", h.Get)
		extractions.POST("/:id/confirm", h.Confirm)
		extractions.DELETE("/:id", h.Delete)
	}
}

// Upload starts a budget (planned cost) extraction.
func (h *ExtractionHandler) Upload(c *gin.Context) {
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
	projectID, ok := parseUUIDParam(c, "id", "project")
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
	id, ok := parseUUIDParam(c, "id", "extraction")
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
	id, ok := parseUUIDParam(c, "id", "extraction")
	if !ok {
		return
	}

	var req confirmExtractionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}

	lines := make([]domain.BudgetLineInput, 0, len(req.Lines))
	for _, l := range req.Lines {
		catID, err := uuid.Parse(l.CategoryID)
		if err != nil {
			apierror.BadRequest(c, "Invalid category_id.", apierror.FieldViolation{
				Field:       "category_id",
				Description: "Must be a valid UUID.",
			})
			return
		}
		lines = append(lines, domain.BudgetLineInput{
			CategoryID:   catID,
			BudgetAmount: *l.BudgetAmount,
		})
	}

	usage, err := h.service.ConfirmExtraction(c.Request.Context(), id, userID, lines)
	if err != nil {
		h.handleError(c, err, "Extraction not found.", "failed to confirm extraction")
		return
	}
	c.JSON(http.StatusOK, usage)
}

func (h *ExtractionHandler) Delete(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		apierror.Unauthorized(c, "Invalid access token.")
		return
	}
	id, ok := parseUUIDParam(c, "id", "extraction")
	if !ok {
		return
	}

	if err := h.service.DeleteExtraction(c.Request.Context(), id, userID); err != nil {
		h.handleError(c, err, "Extraction not found.", "failed to delete extraction")
		return
	}
	c.Status(http.StatusNoContent)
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
