package apierror

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func newAPIErrorTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	return context, recorder
}

func TestWrite(t *testing.T) {
	context, recorder := newAPIErrorTestContext()
	detail := ErrorDetail{Type: "example.Detail"}

	Write(context, http.StatusTeapot, "TEAPOT", "custom error", detail)

	if !context.IsAborted() {
		t.Fatal("expected the Gin context to be aborted")
	}
	if recorder.Code != http.StatusTeapot {
		t.Fatalf("expected status %d, got %d", http.StatusTeapot, recorder.Code)
	}
	assertErrorBody(t, recorder, ErrorBody{
		Code: http.StatusTeapot, Message: "custom error", Status: "TEAPOT",
		Details: []ErrorDetail{detail},
	})
}

func TestBadRequest(t *testing.T) {
	t.Run("without field violations", func(t *testing.T) {
		context, recorder := newAPIErrorTestContext()
		BadRequest(context, "invalid request")
		assertErrorBody(t, recorder, ErrorBody{
			Code: http.StatusBadRequest, Message: "invalid request", Status: StatusInvalidArgument,
		})
	})

	t.Run("with field violations", func(t *testing.T) {
		context, recorder := newAPIErrorTestContext()
		violation := FieldViolation{Field: "email", Description: "must be valid"}
		BadRequest(context, "invalid request", violation)
		assertErrorBody(t, recorder, ErrorBody{
			Code: http.StatusBadRequest, Message: "invalid request", Status: StatusInvalidArgument,
			Details: []ErrorDetail{{
				Type:            "type.googleapis.com/google.rpc.BadRequest",
				FieldViolations: []FieldViolation{violation},
			}},
		})
	})
}

func TestStandardErrors(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		status     string
		message    string
		write      func(*gin.Context, string)
	}{
		{"not found", http.StatusNotFound, StatusNotFound, "missing", NotFound},
		{"unauthorized", http.StatusUnauthorized, StatusUnauthenticated, "login required", Unauthorized},
		{"conflict", http.StatusConflict, StatusAlreadyExists, "already exists", Conflict},
		{"internal", http.StatusInternalServerError, StatusInternal, "failed", Internal},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			context, recorder := newAPIErrorTestContext()
			test.write(context, test.message)
			assertErrorBody(t, recorder, ErrorBody{
				Code: test.statusCode, Message: test.message, Status: test.status,
			})
		})
	}
}

func TestInternalUsesDefaultMessageWhenEmpty(t *testing.T) {
	context, recorder := newAPIErrorTestContext()
	Internal(context, "")
	assertErrorBody(t, recorder, ErrorBody{
		Code:    http.StatusInternalServerError,
		Message: "An internal error occurred.",
		Status:  StatusInternal,
	})
}

func assertErrorBody(t *testing.T, recorder *httptest.ResponseRecorder, expected ErrorBody) {
	t.Helper()
	if recorder.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Errorf("unexpected content type: %q", recorder.Header().Get("Content-Type"))
	}

	var response ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	if response.Error.Code != expected.Code ||
		response.Error.Message != expected.Message ||
		response.Error.Status != expected.Status {
		t.Fatalf("unexpected error body: %+v", response.Error)
	}
	if len(response.Error.Details) != len(expected.Details) {
		t.Fatalf("expected %d details, got %d", len(expected.Details), len(response.Error.Details))
	}
	if len(expected.Details) > 0 {
		actual, _ := json.Marshal(response.Error.Details)
		want, _ := json.Marshal(expected.Details)
		if string(actual) != string(want) {
			t.Fatalf("expected details %s, got %s", want, actual)
		}
	}
}
