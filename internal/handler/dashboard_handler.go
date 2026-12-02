package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// DashboardHandler handles HTTP endpoints for the budget dashboard.
type DashboardHandler struct {
	service service.DashboardService
	logger  *slog.Logger
}

// NewDashboardHandler creates a DashboardHandler.
func NewDashboardHandler(svc service.DashboardService, logger *slog.Logger) *DashboardHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &DashboardHandler{
		service: svc,
		logger:  logger,
	}
}

// RegisterRoutes registers dashboard endpoints on the given router group.
func (h *DashboardHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	dash := rg.Group("/dashboard", authMiddleware)
	{
		dash.GET("/summary", h.GetSummary)
		dash.GET("/projects", h.ListProjects)
	}

	rg.GET("/projects/:id/budget-summary", authMiddleware, h.GetProjectBudgetSummary)
}

func (h *DashboardHandler) GetSummary(c *gin.Context) {
	clientIDPtr, ok := parseOptionalUUIDQuery(c, "client_id")
	if !ok {
		return
	}
	projectStatusPtr := parseOptionalStringQuery(c, "project_status")

	res, err := h.service.GetSummary(c.Request.Context(), clientIDPtr, projectStatusPtr)
	if err != nil {
		h.logger.ErrorContext(c.Request.Context(), "failed to get dashboard summary", slog.Any("error", err))
		apierror.Internal(c, "Failed to retrieve dashboard summary.")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *DashboardHandler) ListProjects(c *gin.Context) {
	pag, ok := ParsePagination(c)
	if !ok {
		return
	}
	clientIDPtr, ok := parseOptionalUUIDQuery(c, "client_id")
	if !ok {
		return
	}
	projectStatusPtr := parseOptionalStringQuery(c, "project_status")

	var budgetStatusPtr *domain.BudgetStatus
	if raw := c.Query("budget_status"); raw != "" {
		st := domain.BudgetStatus(raw)
		switch st {
		case domain.BudgetStatusAman, domain.BudgetStatusWaspada, domain.BudgetStatusKritis, domain.BudgetStatusMelebihi, domain.BudgetStatusNoBudget:
			budgetStatusPtr = &st
		default:
			apierror.BadRequest(c, "Invalid query parameter.", apierror.FieldViolation{
				Field:       "budget_status",
				Description: "Must be one of aman, waspada, kritis, melebihi, no_budget.",
			})
			return
		}
	}

	sortBy := c.DefaultQuery("sort", "percentage_desc")
	switch sortBy {
	case "percentage_desc", "percentage_asc", "name", "budget_desc":
	default:
		apierror.BadRequest(c, "Invalid query parameter.", apierror.FieldViolation{
			Field:       "sort",
			Description: "Must be one of percentage_desc, percentage_asc, name, budget_desc.",
		})
		return
	}

	items, total, err := h.service.ListProjects(c.Request.Context(), service.DashboardProjectsFilter{
		ClientID:      clientIDPtr,
		ProjectStatus: projectStatusPtr,
		BudgetStatus:  budgetStatusPtr,
		Query:         c.Query("q"),
		Sort:          sortBy,
		Limit:         pag.Limit,
		Offset:        pag.Offset,
	})
	if err != nil {
		h.logger.ErrorContext(c.Request.Context(), "failed to list dashboard projects", slog.Any("error", err))
		apierror.Internal(c, "Failed to retrieve dashboard projects.")
		return
	}

	c.JSON(http.StatusOK, PaginatedResponse[domain.ProjectUsageSummary]{
		Items: items,
		Page:  pag.Page,
		Limit: pag.Limit,
		Total: total,
	})
}

func (h *DashboardHandler) GetProjectBudgetSummary(c *gin.Context) {
	projectID, ok := parseUUIDParam(c, "id", "project")
	if !ok {
		return
	}
	res, err := h.service.GetProjectBudgetSummary(c.Request.Context(), projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			apierror.NotFound(c, "Project not found.")
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "failed to get project budget summary", slog.Any("error", err))
		apierror.Internal(c, "Failed to retrieve project budget summary.")
		return
	}
	c.JSON(http.StatusOK, res)
}

func parseOptionalUUIDQuery(c *gin.Context, name string) (*uuid.UUID, bool) {
	raw := c.Query(name)
	if raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		apierror.BadRequest(c, "Invalid query parameter.", apierror.FieldViolation{
			Field:       name,
			Description: "Must be a valid UUID.",
		})
		return nil, false
	}
	return &id, true
}

func parseOptionalStringQuery(c *gin.Context, name string) *string {
	raw := c.Query(name)
	if raw == "" {
		return nil
	}
	return &raw
}
