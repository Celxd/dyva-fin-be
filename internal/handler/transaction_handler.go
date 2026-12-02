package handler

import (
	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type TransactionHandler struct {
	transactionService domain.TransactionService
	logger             *slog.Logger
}

func NewTransactionHandler(transactionService domain.TransactionService, logger *slog.Logger) *TransactionHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &TransactionHandler{
		transactionService: transactionService,
		logger:             logger,
	}
}

func (h *TransactionHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	transactions := rg.Group("/transaction", authMiddleware)
	{
		transactions.GET("/:id", h.GetTransactionDetail)
	}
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
