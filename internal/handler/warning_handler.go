package handler

import (
	"log/slog"
	"net/http"
	"strings"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/service"

	"github.com/gin-gonic/gin"
)

// WarningHandler handles HTTP endpoints for budget threshold warnings.
type WarningHandler struct {
	service service.WarningService
	logger  *slog.Logger
}

// NewWarningHandler creates a WarningHandler.
func NewWarningHandler(svc service.WarningService, logger *slog.Logger) *WarningHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &WarningHandler{
		service: svc,
		logger:  logger,
	}
}

// RegisterRoutes registers warning endpoints on the given router group.
func (h *WarningHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	warnings := rg.Group("/warnings", authMiddleware)
	{
		warnings.GET("", h.ListWarnings)
		warnings.GET("/summary", h.GetSummary)
		warnings.GET("/thresholds", h.GetThresholds)
	}
}

func (h *WarningHandler) ListWarnings(c *gin.Context) {
	pag, ok := ParsePagination(c)
	if !ok {
		return
	}
	filter, ok := parseWarningFilter(c)
	if !ok {
		return
	}
	filter.Limit = pag.Limit
	filter.Offset = pag.Offset

	items, total, err := h.service.ListWarnings(c.Request.Context(), filter)
	if err != nil {
		h.logger.ErrorContext(c.Request.Context(), "failed to list warnings", slog.Any("error", err))
		apierror.Internal(c, "Failed to retrieve warnings.")
		return
	}

	c.JSON(http.StatusOK, PaginatedResponse[domain.BudgetLineUsage]{
		Items: items,
		Page:  pag.Page,
		Limit: pag.Limit,
		Total: total,
	})
}

func (h *WarningHandler) GetSummary(c *gin.Context) {
	filter, ok := parseWarningFilter(c)
	if !ok {
		return
	}
	summary, err := h.service.GetSummary(c.Request.Context(), filter)
	if err != nil {
		h.logger.ErrorContext(c.Request.Context(), "failed to get warnings summary", slog.Any("error", err))
		apierror.Internal(c, "Failed to retrieve warnings summary.")
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *WarningHandler) GetThresholds(c *gin.Context) {
	c.JSON(http.StatusOK, h.service.GetThresholds())
}

func parseWarningFilter(c *gin.Context) (service.WarningFilter, bool) {
	projectIDPtr, ok := parseOptionalUUIDQuery(c, "project_id")
	if !ok {
		return service.WarningFilter{}, false
	}
	categoryIDPtr, ok := parseOptionalUUIDQuery(c, "category_id")
	if !ok {
		return service.WarningFilter{}, false
	}
	projectStatusPtr := parseOptionalStringQuery(c, "project_status")

	var levels []domain.BudgetStatus
	for _, raw := range c.QueryArray("level") {
		for _, part := range strings.Split(raw, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				continue
			}
			lvl := domain.BudgetStatus(trimmed)
			switch lvl {
			case domain.BudgetStatusWaspada, domain.BudgetStatusKritis, domain.BudgetStatusMelebihi, domain.BudgetStatusNoBudget:
				levels = append(levels, lvl)
			default:
				apierror.BadRequest(c, "Invalid query parameter.", apierror.FieldViolation{
					Field:       "level",
					Description: "Allowed values are waspada, kritis, melebihi, no_budget.",
				})
				return service.WarningFilter{}, false
			}
		}
	}

	return service.WarningFilter{
		ProjectID:     projectIDPtr,
		CategoryID:    categoryIDPtr,
		Levels:        levels,
		ProjectStatus: projectStatusPtr,
	}, true
}
