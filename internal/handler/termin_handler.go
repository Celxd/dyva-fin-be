package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
)

type createTerminRequest struct {
	SequenceNo *int32  `json:"sequence_no"`
	Label      *string `json:"label"`
	Amount     *int64  `json:"amount" binding:"required,gt=0"`
	DueDate    string  `json:"due_date" binding:"required"`
}

type updateTerminRequest struct {
	SequenceNo  *int32  `json:"sequence_no"`
	Label       *string `json:"label"`
	Amount      *int64  `json:"amount"`
	DueDate     *string `json:"due_date"`
	IsCancelled *bool   `json:"is_cancelled"`
}

// TerminHandler handles HTTP endpoints for termins.
type TerminHandler struct {
	service domain.TerminService
	logger  *slog.Logger
}

// NewTerminHandler creates a TerminHandler.
func NewTerminHandler(service domain.TerminService, logger *slog.Logger) *TerminHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &TerminHandler{
		service: service,
		logger:  logger,
	}
}

// RegisterRoutes registers termin endpoints on the given router group.
func (h *TerminHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	projects := rg.Group("/projects", authMiddleware)
	{
		projects.GET("/:id/termins", h.ListByProject)
		projects.POST("/:id/termins", h.Create)
	}

	termins := rg.Group("/termins", authMiddleware)
	{
		termins.GET("/:id", h.GetByID)
		termins.PATCH("/:id", h.Update)
	}
}

func (h *TerminHandler) ListByProject(c *gin.Context) {
	projectID, ok := parseUUIDParam(c, "id", "project")
	if !ok {
		return
	}
	items, err := h.service.ListByProject(c.Request.Context(), projectID)
	if err != nil {
		h.handleError(c, err, "Project not found.", "failed to list termins")
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *TerminHandler) GetByID(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "termin")
	if !ok {
		return
	}
	item, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		h.handleError(c, err, "Termin not found.", "failed to get termin")
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *TerminHandler) Create(c *gin.Context) {
	projectID, ok := parseUUIDParam(c, "id", "project")
	if !ok {
		return
	}
	var req createTerminRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}

	item, err := h.service.Create(c.Request.Context(), domain.CreateTerminInput{
		ProjectID:  projectID,
		SequenceNo: req.SequenceNo,
		Label:      req.Label,
		Amount:     *req.Amount,
		DueDate:    req.DueDate,
	})
	if err != nil {
		h.handleError(c, err, "Project not found.", "failed to create termin")
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (h *TerminHandler) Update(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "termin")
	if !ok {
		return
	}
	var req updateTerminRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}

	item, err := h.service.Update(c.Request.Context(), id, domain.UpdateTerminInput{
		SequenceNo:  req.SequenceNo,
		Label:       req.Label,
		Amount:      req.Amount,
		DueDate:     req.DueDate,
		IsCancelled: req.IsCancelled,
	})
	if err != nil {
		h.handleError(c, err, "Termin not found.", "failed to update termin")
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *TerminHandler) handleError(c *gin.Context, err error, notFoundMsg, logMsg string) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		apierror.NotFound(c, notFoundMsg)
	case errors.Is(err, domain.ErrConflict):
		apierror.Conflict(c, err.Error())
	case errors.Is(err, domain.ErrUnprocessable):
		apierror.UnprocessableEntity(c, err.Error())
	default:
		h.logger.ErrorContext(c.Request.Context(), logMsg, slog.Any("error", err))
		apierror.Internal(c, "An internal error occurred.")
	}
}
