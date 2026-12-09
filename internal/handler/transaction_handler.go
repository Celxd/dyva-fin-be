package handler

import (
	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/middleware"
	"errors"
	"log/slog"
	"net/http"

	"cloud.google.com/go/civil"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type createTransactionRequest struct {
	ProjectID   int32  `json:"project_id" binding:"required,gt=0"`
	Direction   string `json:"direction" binding:"required,oneof=in out"`
	Stage       string `json:"stage" binding:"required,oneof=realized planned"`
	Date        string `json:"date" binding:"required"`
	Description string `json:"description" binding:"required"`
	Amount      *int64 `json:"amount" binding:"required"`
}

type updateTransactionRequest struct {
	Direction   *string `json:"direction" binding:"omitempty,oneof=in out"`
	Stage       *string `json:"stage" binding:"omitempty,oneof=realized planned"`
	Date        *string `json:"date"`
	Description *string `json:"description"`
	Amount      *int64  `json:"amount"`
}

type TransactionHandler struct {
	transactionService           domain.TransactionService
	transactionAttachmentService domain.TransactionAttachmentService
	logger                       *slog.Logger
}

func NewTransactionHandler(transactionService domain.TransactionService, logger *slog.Logger, attachmentServices ...domain.TransactionAttachmentService) *TransactionHandler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &TransactionHandler{
		transactionService: transactionService,
		logger:             logger,
	}
	if len(attachmentServices) > 0 {
		handler.transactionAttachmentService = attachmentServices[0]
	}
	return handler
}

func (h *TransactionHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	transactions := rg.Group("/transaction", authMiddleware)
	{
		transactions.GET("/:id", h.GetTransactionDetail)
		transactions.POST("", h.CreateTransaction)
		transactions.PATCH("/:id", h.UpdateTransaction)
		transactions.DELETE("/:id", h.DeleteTransaction)
		if h.transactionAttachmentService != nil {
			transactions.PUT("/:id/file", h.UploadTransactionFile)
			transactions.GET("/:id/file", h.GetTransactionFile)
			transactions.DELETE("/:id/file", h.DeleteTransactionFile)
		}
	}
}

// RegisterProjectRoutes registers transaction subresources on the authenticated project route group.
func (h *TransactionHandler) RegisterProjectRoutes(projects *gin.RouterGroup) {
	projects.GET("/:id/transactions", h.GetTransactionByProject)
}

func (h *TransactionHandler) GetTransactionDetail(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		apierror.BadRequest(c, "Invalid transaction ID format.", apierror.FieldViolation{
			Field:       "id",
			Description: "Must be a valid UUID.",
		})
		return
	}

	transaction, err := h.transactionService.GetTransactionDetail(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			apierror.NotFound(c, "Transaction not found.")
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "failed to get transaction detail",
			slog.String("transaction_id", id.String()),
			slog.Any("error", err),
		)
		apierror.Internal(c, "Failed to retrieve transaction.")
		return
	}

	c.JSON(http.StatusOK, transaction)
}

func (h *TransactionHandler) GetTransactionByProject(c *gin.Context) {
	pag, ok := ParsePagination(c)
	if !ok {
		return
	}

	projectID, ok := parseInt32Param(c, "id", "project")
	if !ok {
		return
	}

	transactionList, total, err := h.transactionService.GetTransactionByProject(c.Request.Context(), projectID, pag.Limit, pag.Offset)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			apierror.NotFound(c, "This project doesn't have any transactions yet.")
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "failed to get transactions by project",
			slog.Int64("project_id", int64(projectID)),
			slog.Any("error", err),
		)
		apierror.Internal(c, "Failed to retrieve project transactions.")
		return
	}

	c.JSON(http.StatusOK, PaginatedResponse[domain.Transaction]{
		Items: transactionList,
		Page:  pag.Page,
		Limit: pag.Limit,
		Total: total,
	})
}

func (h *TransactionHandler) CreateTransaction(c *gin.Context) {
	var req createTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}

	transactionDate, err := civil.ParseDate(req.Date)
	if err != nil {
		apierror.BadRequest(c, "Invalid transaction date.", apierror.FieldViolation{
			Field:       "date",
			Description: "Must be a valid date in YYYY-MM-DD format.",
		})
		return
	}
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		apierror.Unauthorized(c, "Invalid access token.")
		return
	}

	transaction, err := h.transactionService.CreateTransaction(c.Request.Context(), domain.CreateTransactionInput{
		ProjectID:       req.ProjectID,
		Direction:       req.Direction,
		Stage:           req.Stage,
		TransactionDate: transactionDate,
		Description:     req.Description,
		Amount:          *req.Amount,
		CreatedBy:       userID,
	})
	if err != nil {
		h.logger.ErrorContext(c.Request.Context(), "failed to create transaction",
			slog.Any("error", err),
		)
		apierror.Internal(c, "Failed to create transaction.")
		return
	}

	c.JSON(http.StatusCreated, transaction)
}

func (h *TransactionHandler) UpdateTransaction(c *gin.Context) {
	id, ok := parseTransactionID(c)
	if !ok {
		return
	}

	var req updateTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}
	if req.Direction == nil && req.Stage == nil && req.Date == nil &&
		req.Description == nil && req.Amount == nil {
		apierror.BadRequest(c, "At least one transaction field must be provided.")
		return
	}

	var transactionDate *civil.Date
	if req.Date != nil {
		parsed, err := civil.ParseDate(*req.Date)
		if err != nil {
			apierror.BadRequest(c, "Invalid transaction date.", apierror.FieldViolation{
				Field:       "date",
				Description: "Must be a valid date in YYYY-MM-DD format.",
			})
			return
		}
		transactionDate = &parsed
	}

	transaction, err := h.transactionService.UpdateTransaction(c.Request.Context(), id, domain.UpdateTransactionInput{
		Direction:       req.Direction,
		Stage:           req.Stage,
		TransactionDate: transactionDate,
		Description:     req.Description,
		Amount:          req.Amount,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			apierror.NotFound(c, "Transaction not found.")
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "failed to update transaction",
			slog.String("transaction_id", id.String()),
			slog.Any("error", err),
		)
		apierror.Internal(c, "Failed to update transaction.")
		return
	}

	c.JSON(http.StatusOK, transaction)
}

func (h *TransactionHandler) DeleteTransaction(c *gin.Context) {
	id, ok := parseTransactionID(c)
	if !ok {
		return
	}

	var err error
	if h.transactionAttachmentService != nil {
		err = h.transactionAttachmentService.DeleteTransaction(c.Request.Context(), id)
	} else {
		err = h.transactionService.DeleteTransaction(c.Request.Context(), id)
	}
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			apierror.NotFound(c, "Transaction not found.")
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "failed to delete transaction",
			slog.String("transaction_id", id.String()),
			slog.Any("error", err),
		)
		apierror.Internal(c, "Failed to delete transaction.")
		return
	}

	c.Status(http.StatusNoContent)
}

func parseTransactionID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		apierror.BadRequest(c, "Invalid transaction ID format.", apierror.FieldViolation{
			Field:       "id",
			Description: "Must be a valid UUID.",
		})
		return uuid.Nil, false
	}
	return id, true
}
