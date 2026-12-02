package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type createBudgetRequest struct {
	CategoryID   string `json:"category_id" binding:"required,uuid"`
	BudgetAmount *int64 `json:"budget_amount" binding:"required,gt=0"`
}

type updateBudgetRequest struct {
	BudgetAmount *int64 `json:"budget_amount" binding:"required,gt=0"`
}

// BudgetHandler handles HTTP endpoints for project budgets per category.
type BudgetHandler struct {
	service domain.BudgetService
	logger  *slog.Logger
}

// NewBudgetHandler creates a BudgetHandler.
func NewBudgetHandler(service domain.BudgetService, logger *slog.Logger) *BudgetHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &BudgetHandler{
		service: service,
		logger:  logger,
	}
}

// RegisterRoutes registers project budget routes on the given router group.
func (h *BudgetHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	projects := rg.Group("/projects", authMiddleware)
	{
		projects.GET("/:id/budgets", h.GetProjectBudgets)
		projects.POST("/:id/budgets", h.CreateBudgetLine)
		projects.PATCH("/:id/budgets/:budgetId", h.UpdateBudgetLine)
		projects.DELETE("/:id/budgets/:budgetId", h.DeleteBudgetLine)
	}
}

func (h *BudgetHandler) GetProjectBudgets(c *gin.Context) {
	projectID, ok := parseUUIDParam(c, "id", "project")
	if !ok {
		return
	}
	usage, err := h.service.GetProjectBudgets(c.Request.Context(), projectID)
	if err != nil {
		h.handleError(c, err, "Project not found.", "failed to get project budgets")
		return
	}
	c.JSON(http.StatusOK, usage)
}

func (h *BudgetHandler) CreateBudgetLine(c *gin.Context) {
	projectID, ok := parseUUIDParam(c, "id", "project")
	if !ok {
		return
	}
	var req createBudgetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}
	catID, err := uuid.Parse(req.CategoryID)
	if err != nil {
		apierror.BadRequest(c, "Invalid category_id.", apierror.FieldViolation{
			Field:       "category_id",
			Description: "Must be a valid UUID.",
		})
		return
	}

	line, err := h.service.CreateBudgetLine(c.Request.Context(), projectID, domain.BudgetLineInput{
		CategoryID:   catID,
		BudgetAmount: *req.BudgetAmount,
	})
	if err != nil {
		h.handleError(c, err, "Project not found.", "failed to create budget line")
		return
	}
	c.JSON(http.StatusCreated, line)
}

func (h *BudgetHandler) UpdateBudgetLine(c *gin.Context) {
	projectID, ok := parseUUIDParam(c, "id", "project")
	if !ok {
		return
	}
	budgetID, ok := parseUUIDParam(c, "budgetId", "budget")
	if !ok {
		return
	}
	var req updateBudgetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}

	line, err := h.service.UpdateBudgetLine(c.Request.Context(), projectID, budgetID, *req.BudgetAmount)
	if err != nil {
		h.handleError(c, err, "Budget line or project not found.", "failed to update budget line")
		return
	}
	c.JSON(http.StatusOK, line)
}

func (h *BudgetHandler) DeleteBudgetLine(c *gin.Context) {
	projectID, ok := parseUUIDParam(c, "id", "project")
	if !ok {
		return
	}
	budgetID, ok := parseUUIDParam(c, "budgetId", "budget")
	if !ok {
		return
	}

	if err := h.service.DeleteBudgetLine(c.Request.Context(), projectID, budgetID); err != nil {
		h.handleError(c, err, "Budget line or project not found.", "failed to delete budget line")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *BudgetHandler) handleError(c *gin.Context, err error, notFoundMsg, logMsg string) {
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
