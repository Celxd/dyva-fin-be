package apierror

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Standard Google API (AIP-193) status codes.
const (
	StatusInvalidArgument    = "INVALID_ARGUMENT"
	StatusFailedPrecondition = "FAILED_PRECONDITION"
	StatusOutOfRange         = "OUT_OF_RANGE"
	StatusUnauthenticated    = "UNAUTHENTICATED"
	StatusNotFound           = "NOT_FOUND"
	StatusAlreadyExists      = "ALREADY_EXISTS"
	StatusMethodNotAllowed   = "METHOD_NOT_ALLOWED"
	StatusInternal           = "INTERNAL"
	StatusUnavailable        = "UNAVAILABLE"
)

// FieldViolation describes a single invalid request field.
type FieldViolation struct {
	Field       string `json:"field"`
	Description string `json:"description"`
}

// ErrorDetail provides structured error context (e.g. BadRequest field violations).
type ErrorDetail struct {
	Type            string           `json:"@type"`
	FieldViolations []FieldViolation `json:"fieldViolations,omitempty"`
}

// ErrorBody represents the AIP-193 error payload.
type ErrorBody struct {
	Code    int           `json:"code"`
	Message string        `json:"message"`
	Status  string        `json:"status"`
	Details []ErrorDetail `json:"details,omitempty"`
}

// ErrorResponse is the top-level JSON wrapper returned for all API errors.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

// Write sends a standardized AIP-193 JSON error response and aborts the Gin context.
func Write(c *gin.Context, httpCode int, status, message string, details ...ErrorDetail) {
	c.AbortWithStatusJSON(httpCode, ErrorResponse{
		Error: ErrorBody{
			Code:    httpCode,
			Message: message,
			Status:  status,
			Details: details,
		},
	})
}

// BadRequest writes a 400 INVALID_ARGUMENT response with optional field violations.
func BadRequest(c *gin.Context, message string, violations ...FieldViolation) {
	var details []ErrorDetail
	if len(violations) > 0 {
		details = []ErrorDetail{
			{
				Type:            "type.googleapis.com/google.rpc.BadRequest",
				FieldViolations: violations,
			},
		}
	}
	Write(c, http.StatusBadRequest, StatusInvalidArgument, message, details...)
}

// NotFound writes a 404 NOT_FOUND response.
func NotFound(c *gin.Context, message string) {
	Write(c, http.StatusNotFound, StatusNotFound, message)
}

// Unauthorized writes a 401 UNAUTHENTICATED response.
func Unauthorized(c *gin.Context, message string) {
	Write(c, http.StatusUnauthorized, StatusUnauthenticated, message)
}

// Conflict writes a 409 ALREADY_EXISTS response.
func Conflict(c *gin.Context, message string) {
	Write(c, http.StatusConflict, StatusAlreadyExists, message)
}

// UnprocessableEntity writes a 422 FAILED_PRECONDITION response with optional field violations.
func UnprocessableEntity(c *gin.Context, message string, violations ...FieldViolation) {
	var details []ErrorDetail
	if len(violations) > 0 {
		details = []ErrorDetail{
			{
				Type:            "type.googleapis.com/google.rpc.BadRequest",
				FieldViolations: violations,
			},
		}
	}
	Write(c, http.StatusUnprocessableEntity, StatusFailedPrecondition, message, details...)
}

// UnsupportedMediaType writes a 415 INVALID_ARGUMENT response.
func UnsupportedMediaType(c *gin.Context, message string) {
	Write(c, http.StatusUnsupportedMediaType, StatusInvalidArgument, message)
}

// PayloadTooLarge writes a 413 OUT_OF_RANGE response.
func PayloadTooLarge(c *gin.Context, message string) {
	Write(c, http.StatusRequestEntityTooLarge, StatusOutOfRange, message)
}

// Internal writes a 500 INTERNAL response without leaking internal error details.
func Internal(c *gin.Context, message string) {
	if message == "" {
		message = "An internal error occurred."
	}
	Write(c, http.StatusInternalServerError, StatusInternal, message)
}
