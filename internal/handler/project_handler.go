package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type createProjectRequest struct {
	ClientID       *string `json:"client_id"`
	Code           *string `json:"code"`
	Name           string  `json:"name" binding:"required,min=1,max=255"`
	Description    *string `json:"description"`
	Status         *string `json:"status"`
	ContractAmount *int64  `json:"contract_amount" binding:"omitempty,gte=0"`
	ApprovedAt     *string `json:"approved_at"`
	StartDate      *string `json:"start_date"`
	EndDate        *string `json:"end_date"`
}

type updateProjectRequest struct {
	ClientID       *string `json:"client_id"`
	Code           *string `json:"code"`
	Name           *string `json:"name"`
	Description    *string `json:"description"`
	Status         *string `json:"status"`
	ContractAmount *int64  `json:"contract_amount"`
	ApprovedAt     *string `json:"approved_at"`
	StartDate      *string `json:"start_date"`
	EndDate        *string `json:"end_date"`
}

// ProjectHandler handles HTTP endpoints for projects.
type ProjectHandler struct {
	service domain.ProjectService
	logger  *slog.Logger
}

// NewProjectHandler creates a ProjectHandler.
func NewProjectHandler(service domain.ProjectService, logger *slog.Logger) *ProjectHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ProjectHandler{
		service: service,
		logger:  logger,
	}
}

// RegisterRoutes registers project CRUD routes on the given router group.
func (h *ProjectHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	projects := rg.Group("/projects", authMiddleware)
	{
		projects.GET("", h.ListProjects)
		projects.GET("/:id", h.GetProject)
		projects.POST("", h.CreateProject)
		projects.PATCH("/:id", h.UpdateProject)
		projects.DELETE("/:id", h.DeleteProject)
	}
}

func (h *ProjectHandler) ListProjects(c *gin.Context) {
	pag, ok := ParsePagination(c)
	if !ok {
		return
	}

	var clientIDPtr *uuid.UUID
	if raw := c.Query("client_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			apierror.BadRequest(c, "Invalid query parameter.", apierror.FieldViolation{
				Field:       "client_id",
				Description: "Must be a valid UUID.",
			})
			return
		}
		clientIDPtr = &parsed
	}

	var statusPtr *string
	if raw := c.Query("status"); raw != "" {
		statusPtr = &raw
	}

	items, total, err := h.service.ListProjects(c.Request.Context(), domain.ProjectFilter{
		ClientID: clientIDPtr,
		Status:   statusPtr,
		Query:    c.Query("q"),
		Limit:    pag.Limit,
		Offset:   pag.Offset,
	})
	if err != nil {
		h.handleError(c, err, "Project not found.", "failed to list projects")
		return
	}

	c.JSON(http.StatusOK, PaginatedResponse[domain.Project]{
		Items: items,
		Page:  pag.Page,
		Limit: pag.Limit,
		Total: total,
	})
}

func (h *ProjectHandler) GetProject(c *gin.Context) {
	id, ok := parseInt32Param(c, "id", "project")
	if !ok {
		return
	}
	project, err := h.service.GetProject(c.Request.Context(), id)
	if err != nil {
		h.handleError(c, err, "Project not found.", "failed to get project")
		return
	}
	c.JSON(http.StatusOK, project)
}

func (h *ProjectHandler) CreateProject(c *gin.Context) {
	var req createProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}
	var clientID *uuid.UUID
	if req.ClientID != nil {
		parsed, err := uuid.Parse(*req.ClientID)
		if err != nil {
			apierror.BadRequest(c, "Invalid client_id.", apierror.FieldViolation{
				Field:       "client_id",
				Description: "Must be a valid UUID.",
			})
			return
		}
		clientID = &parsed
	}

	project, err := h.service.CreateProject(c.Request.Context(), domain.CreateProjectInput{
		ClientID:       clientID,
		Code:           req.Code,
		Name:           req.Name,
		Description:    req.Description,
		Status:         req.Status,
		ContractAmount: req.ContractAmount,
		ApprovedAt:     req.ApprovedAt,
		StartDate:      req.StartDate,
		EndDate:        req.EndDate,
	})
	if err != nil {
		h.handleError(c, err, "Project not found.", "failed to create project")
		return
	}
	c.JSON(http.StatusCreated, project)
}

func (h *ProjectHandler) UpdateProject(c *gin.Context) {
	id, ok := parseInt32Param(c, "id", "project")
	if !ok {
		return
	}
	var req updateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}

	var clientIDPtr *uuid.UUID
	if req.ClientID != nil {
		parsed, err := uuid.Parse(*req.ClientID)
		if err != nil {
			apierror.BadRequest(c, "Invalid client_id.", apierror.FieldViolation{
				Field:       "client_id",
				Description: "Must be a valid UUID.",
			})
			return
		}
		clientIDPtr = &parsed
	}

	project, err := h.service.UpdateProject(c.Request.Context(), id, domain.UpdateProjectInput{
		ClientID:       clientIDPtr,
		Code:           req.Code,
		Name:           req.Name,
		Description:    req.Description,
		Status:         req.Status,
		ContractAmount: req.ContractAmount,
		ApprovedAt:     req.ApprovedAt,
		StartDate:      req.StartDate,
		EndDate:        req.EndDate,
	})
	if err != nil {
		h.handleError(c, err, "Project not found.", "failed to update project")
		return
	}
	c.JSON(http.StatusOK, project)
}

func (h *ProjectHandler) DeleteProject(c *gin.Context) {
	id, ok := parseInt32Param(c, "id", "project")
	if !ok {
		return
	}
	if err := h.service.DeleteProject(c.Request.Context(), id); err != nil {
		h.handleError(c, err, "Project not found.", "failed to delete project")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *ProjectHandler) handleError(c *gin.Context, err error, notFoundMsg, logMsg string) {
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

func parseUUIDParam(c *gin.Context, paramName, entityLabel string) (uuid.UUID, bool) {
	raw := c.Param(paramName)
	id, err := uuid.Parse(raw)
	if err != nil {
		apierror.BadRequest(c, "Invalid "+entityLabel+" ID format.", apierror.FieldViolation{
			Field:       paramName,
			Description: "Must be a valid UUID.",
		})
		return uuid.Nil, false
	}
	return id, true
}

func parseInt32Param(c *gin.Context, paramName, entityLabel string) (int32, bool) {
	raw := c.Param(paramName)
	id, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || id < 1 {
		apierror.BadRequest(c, "Invalid "+entityLabel+" ID format.", apierror.FieldViolation{
			Field:       paramName,
			Description: "Must be a positive integer.",
		})
		return 0, false
	}
	return int32(id), true
}
