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

type createCategoryRequest struct {
	Name     string `json:"name" binding:"required,min=1,max=255"`
	IsActive *bool  `json:"is_active"`
}

type updateCategoryRequest struct {
	Name     *string `json:"name"`
	IsActive *bool   `json:"is_active"`
}

type createVendorRequest struct {
	Name        string  `json:"name" binding:"required,min=1,max=255"`
	Contact     *string `json:"contact"`
	BankAccount *string `json:"bank_account"`
	Notes       *string `json:"notes"`
}

type updateVendorRequest struct {
	Name        *string `json:"name"`
	Contact     *string `json:"contact"`
	BankAccount *string `json:"bank_account"`
	Notes       *string `json:"notes"`
}

type createClientRequest struct {
	Name    string  `json:"name" binding:"required,min=1,max=255"`
	Contact *string `json:"contact"`
}

type updateClientRequest struct {
	Name    *string `json:"name"`
	Contact *string `json:"contact"`
}

// MasterDataHandler handles HTTP endpoints for categories, vendors, and clients.
type MasterDataHandler struct {
	service domain.MasterDataService
	logger  *slog.Logger
}

// NewMasterDataHandler creates a MasterDataHandler.
func NewMasterDataHandler(service domain.MasterDataService, logger *slog.Logger) *MasterDataHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &MasterDataHandler{
		service: service,
		logger:  logger,
	}
}

// RegisterRoutes registers master data endpoints on the given router group.
func (h *MasterDataHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	categories := rg.Group("/categories", authMiddleware)
	{
		categories.GET("", h.ListCategories)
		categories.GET("/:id", h.GetCategory)
		categories.POST("", h.CreateCategory)
		categories.PATCH("/:id", h.UpdateCategory)
	}

	vendors := rg.Group("/vendors", authMiddleware)
	{
		vendors.GET("", h.ListVendors)
		vendors.GET("/:id", h.GetVendor)
		vendors.POST("", h.CreateVendor)
		vendors.PATCH("/:id", h.UpdateVendor)
		vendors.DELETE("/:id", h.DeleteVendor)
	}

	clients := rg.Group("/clients", authMiddleware)
	{
		clients.GET("", h.ListClients)
		clients.GET("/:id", h.GetClient)
		clients.POST("", h.CreateClient)
		clients.PATCH("/:id", h.UpdateClient)
		clients.DELETE("/:id", h.DeleteClient)
	}
}

func (h *MasterDataHandler) ListCategories(c *gin.Context) {
	pag, ok := ParsePagination(c)
	if !ok {
		return
	}

	var activePtr *bool
	if raw := c.Query("active"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			apierror.BadRequest(c, "Invalid query parameter.", apierror.FieldViolation{
				Field:       "active",
				Description: "Must be 'true' or 'false'.",
			})
			return
		}
		activePtr = &parsed
	}

	items, total, err := h.service.ListCategories(c.Request.Context(), domain.CategoryFilter{
		Active: activePtr,
		Query:  c.Query("q"),
		Limit:  pag.Limit,
		Offset: pag.Offset,
	})
	if err != nil {
		h.logger.ErrorContext(c.Request.Context(), "failed to list categories", slog.Any("error", err))
		apierror.Internal(c, "Failed to list categories.")
		return
	}

	c.JSON(http.StatusOK, PaginatedResponse[domain.Category]{
		Items: items,
		Page:  pag.Page,
		Limit: pag.Limit,
		Total: total,
	})
}

func (h *MasterDataHandler) GetCategory(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "category")
	if !ok {
		return
	}
	item, err := h.service.GetCategory(c.Request.Context(), id)
	if err != nil {
		h.handleServiceError(c, err, "Category not found.", "failed to get category")
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *MasterDataHandler) CreateCategory(c *gin.Context) {
	var req createCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}
	item, err := h.service.CreateCategory(c.Request.Context(), domain.CreateCategoryInput{
		Name:     req.Name,
		IsActive: req.IsActive,
	})
	if err != nil {
		h.handleServiceError(c, err, "Category not found.", "failed to create category")
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (h *MasterDataHandler) UpdateCategory(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "category")
	if !ok {
		return
	}
	var req updateCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}
	item, err := h.service.UpdateCategory(c.Request.Context(), id, domain.UpdateCategoryInput{
		Name:     req.Name,
		IsActive: req.IsActive,
	})
	if err != nil {
		h.handleServiceError(c, err, "Category not found.", "failed to update category")
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *MasterDataHandler) ListVendors(c *gin.Context) {
	pag, ok := ParsePagination(c)
	if !ok {
		return
	}
	items, total, err := h.service.ListVendors(c.Request.Context(), domain.VendorFilter{
		Query:  c.Query("q"),
		Limit:  pag.Limit,
		Offset: pag.Offset,
	})
	if err != nil {
		h.logger.ErrorContext(c.Request.Context(), "failed to list vendors", slog.Any("error", err))
		apierror.Internal(c, "Failed to list vendors.")
		return
	}
	c.JSON(http.StatusOK, PaginatedResponse[domain.Vendor]{
		Items: items,
		Page:  pag.Page,
		Limit: pag.Limit,
		Total: total,
	})
}

func (h *MasterDataHandler) GetVendor(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "vendor")
	if !ok {
		return
	}
	item, err := h.service.GetVendor(c.Request.Context(), id)
	if err != nil {
		h.handleServiceError(c, err, "Vendor not found.", "failed to get vendor")
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *MasterDataHandler) CreateVendor(c *gin.Context) {
	var req createVendorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}
	item, err := h.service.CreateVendor(c.Request.Context(), domain.CreateVendorInput{
		Name:        req.Name,
		Contact:     req.Contact,
		BankAccount: req.BankAccount,
		Notes:       req.Notes,
	})
	if err != nil {
		h.handleServiceError(c, err, "Vendor not found.", "failed to create vendor")
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (h *MasterDataHandler) UpdateVendor(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "vendor")
	if !ok {
		return
	}
	var req updateVendorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}
	item, err := h.service.UpdateVendor(c.Request.Context(), id, domain.UpdateVendorInput{
		Name:        req.Name,
		Contact:     req.Contact,
		BankAccount: req.BankAccount,
		Notes:       req.Notes,
	})
	if err != nil {
		h.handleServiceError(c, err, "Vendor not found.", "failed to update vendor")
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *MasterDataHandler) DeleteVendor(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "vendor")
	if !ok {
		return
	}
	if err := h.service.DeleteVendor(c.Request.Context(), id); err != nil {
		h.handleServiceError(c, err, "Vendor not found.", "failed to delete vendor")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *MasterDataHandler) ListClients(c *gin.Context) {
	pag, ok := ParsePagination(c)
	if !ok {
		return
	}
	items, total, err := h.service.ListClients(c.Request.Context(), domain.ClientFilter{
		Query:  c.Query("q"),
		Limit:  pag.Limit,
		Offset: pag.Offset,
	})
	if err != nil {
		h.logger.ErrorContext(c.Request.Context(), "failed to list clients", slog.Any("error", err))
		apierror.Internal(c, "Failed to list clients.")
		return
	}
	c.JSON(http.StatusOK, PaginatedResponse[domain.Client]{
		Items: items,
		Page:  pag.Page,
		Limit: pag.Limit,
		Total: total,
	})
}

func (h *MasterDataHandler) GetClient(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "client")
	if !ok {
		return
	}
	item, err := h.service.GetClient(c.Request.Context(), id)
	if err != nil {
		h.handleServiceError(c, err, "Client not found.", "failed to get client")
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *MasterDataHandler) CreateClient(c *gin.Context) {
	var req createClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}
	item, err := h.service.CreateClient(c.Request.Context(), domain.CreateClientInput{
		Name:    req.Name,
		Contact: req.Contact,
	})
	if err != nil {
		h.handleServiceError(c, err, "Client not found.", "failed to create client")
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (h *MasterDataHandler) UpdateClient(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "client")
	if !ok {
		return
	}
	var req updateClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}
	item, err := h.service.UpdateClient(c.Request.Context(), id, domain.UpdateClientInput{
		Name:    req.Name,
		Contact: req.Contact,
	})
	if err != nil {
		h.handleServiceError(c, err, "Client not found.", "failed to update client")
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *MasterDataHandler) DeleteClient(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id", "client")
	if !ok {
		return
	}
	if err := h.service.DeleteClient(c.Request.Context(), id); err != nil {
		h.handleServiceError(c, err, "Client not found.", "failed to delete client")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *MasterDataHandler) handleServiceError(c *gin.Context, err error, notFoundMsg, logMsg string) {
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
