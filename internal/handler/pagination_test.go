package handler

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"dyva-fin-be/internal/apierror"

	"github.com/gin-gonic/gin"
)

func TestParsePagination(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("uses defaults", func(t *testing.T) {
		params, ok, _ := parsePaginationForTest(t, "")
		if !ok {
			t.Fatal("expected default pagination to be valid")
		}
		if params != (PaginationParams{Page: 1, Limit: 20, Offset: 0}) {
			t.Fatalf("unexpected pagination params: %+v", params)
		}
	})

	t.Run("accepts the largest page with a representable offset", func(t *testing.T) {
		limit := 100
		maxInt := int(^uint(0) >> 1)
		page := maxInt/limit + 1
		params, ok, _ := parsePaginationForTest(t, fmt.Sprintf("page=%d&limit=%d", page, limit))
		if !ok {
			t.Fatal("expected the largest representable offset to be valid")
		}
		if params.Page != page || params.Limit != limit || params.Offset != (page-1)*limit {
			t.Fatalf("unexpected pagination params: %+v", params)
		}
	})

	t.Run("rejects a page whose offset overflows", func(t *testing.T) {
		limit := 100
		maxInt := int(^uint(0) >> 1)
		page := maxInt/limit + 2
		params, ok, recorder := parsePaginationForTest(t, fmt.Sprintf("page=%d&limit=%d", page, limit))
		if ok {
			t.Fatalf("expected overflowing page to be rejected, got %+v", params)
		}

		var response apierror.ErrorResponse
		if recorder.Code != 400 {
			t.Fatalf("expected status 400, got %d", recorder.Code)
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("failed to decode error response: %v", err)
		}
		if response.Error.Code != 400 || len(response.Error.Details) == 0 ||
			len(response.Error.Details[0].FieldViolations) != 1 ||
			response.Error.Details[0].FieldViolations[0].Field != "page" {
			t.Fatalf("unexpected pagination error response: %+v", response.Error)
		}
	})
}

func parsePaginationForTest(t *testing.T, query string) (PaginationParams, bool, *httptest.ResponseRecorder) {
	t.Helper()
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest("GET", "/?"+query, nil)
	params, ok := ParsePagination(context)
	return params, ok, recorder
}
