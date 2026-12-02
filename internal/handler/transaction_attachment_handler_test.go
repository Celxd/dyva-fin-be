package handler

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type mockTransactionAttachmentService struct {
	uploadFunc            func(context.Context, uuid.UUID, io.Reader) error
	openFunc              func(context.Context, uuid.UUID) (domain.TransactionAttachment, error)
	deleteFunc            func(context.Context, uuid.UUID) error
	deleteTransactionFunc func(context.Context, uuid.UUID) error
}

func (m *mockTransactionAttachmentService) Upload(ctx context.Context, id uuid.UUID, content io.Reader) error {
	return m.uploadFunc(ctx, id, content)
}

func (m *mockTransactionAttachmentService) Open(ctx context.Context, id uuid.UUID) (domain.TransactionAttachment, error) {
	return m.openFunc(ctx, id)
}

func (m *mockTransactionAttachmentService) Delete(ctx context.Context, id uuid.UUID) error {
	return m.deleteFunc(ctx, id)
}

func (m *mockTransactionAttachmentService) DeleteTransaction(ctx context.Context, id uuid.UUID) error {
	return m.deleteTransactionFunc(ctx, id)
}

func TestTransactionAttachmentHandler_UploadAndAuth(t *testing.T) {
	transactionID := uuid.New()
	var uploaded []byte
	attachments := &mockTransactionAttachmentService{
		uploadFunc: func(_ context.Context, id uuid.UUID, content io.Reader) error {
			if id != transactionID {
				t.Fatalf("unexpected transaction ID %s", id)
			}
			var err error
			uploaded, err = io.ReadAll(content)
			return err
		},
	}
	router, token := setupTransactionTestRouter(t, &mockTransactionService{}, attachments)
	body, contentType := multipartRequest(t, "file", "receipt.pdf", []byte("%PDF-1.7\nreceipt"))

	req := httptest.NewRequest(http.MethodPut, "/api/v1/transaction/"+transactionID.String()+"/file", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", response.Code, response.Body.String())
	}
	if string(uploaded) != "%PDF-1.7\nreceipt" {
		t.Fatalf("unexpected uploaded bytes %q", uploaded)
	}

	unauthenticated := httptest.NewRequest(http.MethodPut, "/api/v1/transaction/"+transactionID.String()+"/file", bytes.NewReader(nil))
	unauthenticatedResponse := httptest.NewRecorder()
	router.ServeHTTP(unauthenticatedResponse, unauthenticated)
	if unauthenticatedResponse.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthenticated request to return 401, got %d", unauthenticatedResponse.Code)
	}
}

func TestTransactionAttachmentHandler_MapsUploadErrors(t *testing.T) {
	tests := []struct {
		name       string
		serviceErr error
		wantStatus int
	}{
		{name: "too large", serviceErr: domain.ErrAttachmentTooLarge, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "unsupported", serviceErr: domain.ErrUnsupportedAttachment, wantStatus: http.StatusUnsupportedMediaType},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			attachments := &mockTransactionAttachmentService{
				uploadFunc: func(context.Context, uuid.UUID, io.Reader) error {
					return test.serviceErr
				},
			}
			router, token := setupTransactionTestRouter(t, &mockTransactionService{}, attachments)
			body, contentType := multipartRequest(t, "file", "upload.bin", []byte("content"))
			req := httptest.NewRequest(http.MethodPut, "/api/v1/transaction/"+uuid.NewString()+"/file", body)
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", contentType)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != test.wantStatus {
				t.Fatalf("expected %d, got %d: %s", test.wantStatus, response.Code, response.Body.String())
			}
		})
	}
}

func TestTransactionAttachmentHandler_RejectsMultipleFiles(t *testing.T) {
	uploadCalled := false
	attachments := &mockTransactionAttachmentService{
		uploadFunc: func(context.Context, uuid.UUID, io.Reader) error {
			uploadCalled = true
			return nil
		},
	}
	router, token := setupTransactionTestRouter(t, &mockTransactionService{}, attachments)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, name := range []string{"first.pdf", "second.pdf"} {
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte("%PDF-1.7\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPut, "/api/v1/transaction/"+uuid.NewString()+"/file", &body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != http.StatusBadRequest || uploadCalled {
		t.Fatalf("expected multiple files to be rejected, status=%d uploadCalled=%v", response.Code, uploadCalled)
	}
}

func TestTransactionAttachmentHandler_ServesSafeFileAndDeletes(t *testing.T) {
	transactionID := uuid.New()
	file, err := os.CreateTemp(t.TempDir(), "attachment-*.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("%PDF-1.7\nreceipt"); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	deleteCalled := false
	deleteTransactionCalled := false
	attachments := &mockTransactionAttachmentService{
		openFunc: func(_ context.Context, id uuid.UUID) (domain.TransactionAttachment, error) {
			if id != transactionID {
				t.Fatalf("unexpected transaction ID %s", id)
			}
			info, err := file.Stat()
			if err != nil {
				return domain.TransactionAttachment{}, err
			}
			return domain.TransactionAttachment{
				File:        file,
				Filename:    "transaction-" + transactionID.String() + ".pdf",
				ContentType: "application/pdf",
				Size:        info.Size(),
			}, nil
		},
		deleteFunc: func(_ context.Context, id uuid.UUID) error {
			if id != transactionID {
				t.Fatalf("unexpected transaction ID %s", id)
			}
			deleteCalled = true
			return nil
		},
		deleteTransactionFunc: func(_ context.Context, id uuid.UUID) error {
			if id != transactionID {
				t.Fatalf("unexpected transaction ID %s", id)
			}
			deleteTransactionCalled = true
			return nil
		},
	}
	router, token := setupTransactionTestRouter(t, &mockTransactionService{}, attachments)

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/transaction/"+transactionID.String()+"/file", nil)
	getReq.Header.Set("Authorization", "Bearer "+token)
	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, getReq)
	if getResponse.Code != http.StatusOK || getResponse.Body.String() != "%PDF-1.7\nreceipt" {
		t.Fatalf("unexpected file response: %d %q", getResponse.Code, getResponse.Body.String())
	}
	if getResponse.Header().Get("X-Content-Type-Options") != "nosniff" ||
		getResponse.Header().Get("Content-Security-Policy") != "sandbox" ||
		!strings.HasPrefix(getResponse.Header().Get("Content-Disposition"), "inline;") {
		t.Fatalf("missing safe view headers: %v", getResponse.Header())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/v1/transaction/"+transactionID.String()+"/file", nil)
	deleteReq.Header.Set("Authorization", "Bearer "+token)
	deleteResponse := httptest.NewRecorder()
	router.ServeHTTP(deleteResponse, deleteReq)
	if deleteResponse.Code != http.StatusNoContent || !deleteCalled {
		t.Fatalf("expected attachment delete 204, got %d, called=%v", deleteResponse.Code, deleteCalled)
	}

	deleteTransactionReq := httptest.NewRequest(http.MethodDelete, "/api/v1/transaction/"+transactionID.String(), nil)
	deleteTransactionReq.Header.Set("Authorization", "Bearer "+token)
	deleteTransactionResponse := httptest.NewRecorder()
	router.ServeHTTP(deleteTransactionResponse, deleteTransactionReq)
	if deleteTransactionResponse.Code != http.StatusNoContent || !deleteTransactionCalled {
		t.Fatalf("expected transaction deletion to use attachment service, got %d, called=%v", deleteTransactionResponse.Code, deleteTransactionCalled)
	}
}

func multipartRequest(t *testing.T, fieldName, filename string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}
