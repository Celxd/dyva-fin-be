package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/service"

	"github.com/gin-gonic/gin"
)

// ReportHandler handles HTTP endpoints for exporting project reports.
type ReportHandler struct {
	service service.ReportService
	logger  *slog.Logger
}

// NewReportHandler creates a ReportHandler.
func NewReportHandler(svc service.ReportService, logger *slog.Logger) *ReportHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReportHandler{
		service: svc,
		logger:  logger,
	}
}

// RegisterRoutes registers report export endpoints on the given router group.
func (h *ReportHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	rg.GET("/projects/:id/report", authMiddleware, h.ExportProjectReport)
}

func (h *ReportHandler) ExportProjectReport(c *gin.Context) {
	projectID, ok := parseUUIDParam(c, "id", "project")
	if !ok {
		return
	}

	rawFormat := c.DefaultQuery("format", "pdf")
	var format service.ReportFormat
	switch rawFormat {
	case "pdf":
		format = service.ReportFormatPDF
	case "docx":
		format = service.ReportFormatDOCX
	default:
		apierror.BadRequest(c, "Invalid query parameter.", apierror.FieldViolation{
			Field:       "format",
			Description: "Must be 'pdf' or 'docx'.",
		})
		return
	}

	includeTx := false
	if rawInclude := c.Query("include_transactions"); rawInclude != "" {
		parsed, err := strconv.ParseBool(rawInclude)
		if err != nil {
			apierror.BadRequest(c, "Invalid query parameter.", apierror.FieldViolation{
				Field:       "include_transactions",
				Description: "Must be 'true' or 'false'.",
			})
			return
		}
		includeTx = parsed
	}

	report, err := h.service.GenerateProjectReport(c.Request.Context(), projectID, format, includeTx)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			apierror.NotFound(c, "Project not found.")
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "failed to generate project report", slog.Any("error", err))
		apierror.Internal(c, "Failed to generate project report.")
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, report.Filename))
	c.Data(http.StatusOK, report.ContentType, report.Data)
}
