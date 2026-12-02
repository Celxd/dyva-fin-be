package handler

import (
	"strconv"

	"dyva-fin-be/internal/apierror"

	"github.com/gin-gonic/gin"
)

const (
	defaultPage  = 1
	defaultLimit = 20
	maxLimit     = 100
)

// PaginationParams holds parsed pagination query parameters.
type PaginationParams struct {
	Page   int
	Limit  int
	Offset int
}

// PaginatedResponse is the standard envelope for paginated list endpoints.
type PaginatedResponse[T any] struct {
	Items []T `json:"items"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// ParsePagination parses page and limit query parameters with defaults (page=1, limit=20, max=100).
func ParsePagination(c *gin.Context) (PaginationParams, bool) {
	page := defaultPage
	limit := defaultLimit

	if raw := c.Query("page"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			apierror.BadRequest(c, "Invalid pagination parameter.", apierror.FieldViolation{
				Field:       "page",
				Description: "Must be an integer >= 1.",
			})
			return PaginationParams{}, false
		}
		page = v
	}

	if raw := c.Query("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > maxLimit {
			apierror.BadRequest(c, "Invalid pagination parameter.", apierror.FieldViolation{
				Field:       "limit",
				Description: "Must be an integer between 1 and 100.",
			})
			return PaginationParams{}, false
		}
		limit = v
	}

	maxInt := int(^uint(0) >> 1)
	if page-1 > maxInt/limit {
		apierror.BadRequest(c, "Invalid pagination parameter.", apierror.FieldViolation{
			Field:       "page",
			Description: "Must be an integer >= 1 whose offset fits in an integer.",
		})
		return PaginationParams{}, false
	}

	return PaginationParams{
		Page:   page,
		Limit:  limit,
		Offset: (page - 1) * limit,
	}, true
}
