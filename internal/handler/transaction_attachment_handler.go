package handler

import (
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	maxTransactionAttachmentRequestBytes = domain.MaxTransactionAttachmentBytes + 1_000_000
	maxTransactionAttachmentMemory       = 1 << 20
)

func (h *TransactionHandler) UploadTransactionFile(c *gin.Context) {
	id, ok := parseTransactionID(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxTransactionAttachmentRequestBytes)
	parseErr := c.Request.ParseMultipartForm(maxTransactionAttachmentMemory)
	if c.Request.MultipartForm != nil {
		defer func() {
			if err := c.Request.MultipartForm.RemoveAll(); err != nil {
				h.logger.ErrorContext(c.Request.Context(), "failed to clean up multipart upload",
					slog.Any("error", err),
				)
			}
		}()
	}
	if parseErr != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(parseErr, &maxBytesErr) {
			apierror.PayloadTooLarge(c, "Request body exceeds the allowed size.")
			return
		}
		apierror.BadRequest(c, "Expected one multipart file field named 'file'.")
		return
	}
	if c.Request.MultipartForm != nil {
		if len(c.Request.MultipartForm.Value) != 0 ||
			len(c.Request.MultipartForm.File) != 1 ||
			len(c.Request.MultipartForm.File["file"]) != 1 {
			apierror.BadRequest(c, "Expected exactly one multipart file field named 'file'.")
			return
		}
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		apierror.BadRequest(c, "Expected exactly one multipart file field named 'file'.")
		return
	}
	defer file.Close()

	if header.Size > domain.MaxTransactionAttachmentBytes {
		apierror.PayloadTooLarge(c, "Attachment must not exceed 10,000,000 bytes.")
		return
	}
	if err := h.transactionAttachmentService.Upload(c.Request.Context(), id, file); err != nil {
		h.writeAttachmentError(c, id, "upload", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TransactionHandler) GetTransactionFile(c *gin.Context) {
	id, ok := parseTransactionID(c)
	if !ok {
		return
	}

	attachment, err := h.transactionAttachmentService.Open(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			apierror.NotFound(c, "Transaction attachment not found.")
			return
		}
		h.writeAttachmentError(c, id, "open", err)
		return
	}
	defer attachment.File.Close()

	disposition := "attachment"
	if attachment.ContentType == "application/pdf" ||
		attachment.ContentType == "image/jpeg" ||
		attachment.ContentType == "image/png" {
		disposition = "inline"
	}
	c.Writer.Header().Set("Content-Type", attachment.ContentType)
	c.Writer.Header().Set("X-Content-Type-Options", "nosniff")
	c.Writer.Header().Set("Content-Security-Policy", "sandbox")
	c.Writer.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{
		"filename": attachment.Filename,
	}))
	http.ServeContent(c.Writer, c.Request, attachment.Filename, time.Time{}, attachment.File)
}

func (h *TransactionHandler) DeleteTransactionFile(c *gin.Context) {
	id, ok := parseTransactionID(c)
	if !ok {
		return
	}
	if err := h.transactionAttachmentService.Delete(c.Request.Context(), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			apierror.NotFound(c, "Transaction not found.")
			return
		}
		h.writeAttachmentError(c, id, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TransactionHandler) writeAttachmentError(c *gin.Context, transactionID uuid.UUID, operation string, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		apierror.NotFound(c, "Transaction not found.")
	case errors.Is(err, domain.ErrAttachmentTooLarge):
		apierror.PayloadTooLarge(c, "Attachment must not exceed 10,000,000 bytes.")
	case errors.Is(err, domain.ErrUnsupportedAttachment):
		apierror.UnsupportedMediaType(c, "Supported attachment types are PDF, JPG, PNG, DOCX, and XLSX.")
	case errors.Is(err, domain.ErrInvalidAttachment):
		apierror.BadRequest(c, "The uploaded attachment is invalid.")
	default:
		h.logger.ErrorContext(c.Request.Context(), "transaction attachment operation failed",
			slog.String("operation", operation),
			slog.String("transaction_id", transactionID.String()),
			slog.Any("error", err),
		)
		apierror.Internal(c, "Failed to process transaction attachment.")
	}
}
