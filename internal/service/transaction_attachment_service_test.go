package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type memoryTransactionAttachmentRepo struct {
	mu                 sync.Mutex
	exists             bool
	link               *string
	setErr             error
	commitErr          error
	applyCommitOnError bool
}

func (r *memoryTransactionAttachmentRepo) GetLink(_ context.Context, _ uuid.UUID) (*string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.exists {
		return nil, domain.ErrNotFound
	}
	return cloneTestString(r.link), nil
}

func (r *memoryTransactionAttachmentRepo) BeginMutation(_ context.Context, _ uuid.UUID) (domain.TransactionAttachmentMutation, error) {
	r.mu.Lock()
	if !r.exists {
		r.mu.Unlock()
		return nil, domain.ErrNotFound
	}
	return &memoryTransactionAttachmentMutation{
		repo:        r,
		currentLink: cloneTestString(r.link),
	}, nil
}

func (r *memoryTransactionAttachmentRepo) DeleteTransaction(_ context.Context, _ uuid.UUID) (*string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.exists {
		return nil, domain.ErrNotFound
	}
	link := cloneTestString(r.link)
	r.exists = false
	r.link = nil
	return link, nil
}

type memoryTransactionAttachmentMutation struct {
	repo        *memoryTransactionAttachmentRepo
	currentLink *string
	pendingLink *string
	closed      bool
}

func (m *memoryTransactionAttachmentMutation) CurrentLink() *string {
	return cloneTestString(m.currentLink)
}

func (m *memoryTransactionAttachmentMutation) SetLink(_ context.Context, link *string) error {
	if m.repo.setErr != nil {
		return m.repo.setErr
	}
	m.pendingLink = cloneTestString(link)
	return nil
}

func (m *memoryTransactionAttachmentMutation) Commit() error {
	if m.closed {
		return errors.New("mutation already closed")
	}
	m.closed = true
	if m.repo.commitErr == nil || m.repo.applyCommitOnError {
		m.repo.link = cloneTestString(m.pendingLink)
	}
	m.repo.mu.Unlock()
	return m.repo.commitErr
}

func (m *memoryTransactionAttachmentMutation) Rollback() error {
	if !m.closed {
		m.closed = true
		m.repo.mu.Unlock()
	}
	return nil
}

func TestTransactionAttachmentService_UploadReplaceDelete(t *testing.T) {
	repo := &memoryTransactionAttachmentRepo{exists: true}
	uploadDir := t.TempDir()
	service := NewTransactionAttachmentService(repo, uploadDir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	transactionID := uuid.New()

	if err := service.Upload(context.Background(), transactionID, bytes.NewReader([]byte("%PDF-1.7\nreceipt"))); err != nil {
		t.Fatalf("upload PDF: %v", err)
	}
	firstLink := repoLink(t, repo)
	firstPath := filepath.Join(uploadDir, filepath.FromSlash(*firstLink))
	if _, err := os.Stat(firstPath); err != nil {
		t.Fatalf("expected stored first attachment: %v", err)
	}

	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	if err := service.Upload(context.Background(), transactionID, bytes.NewReader(png)); err != nil {
		t.Fatalf("replace with PNG: %v", err)
	}
	secondLink := repoLink(t, repo)
	if secondLink == nil || *secondLink == *firstLink {
		t.Fatalf("expected replacement link different from %v, got %v", firstLink, secondLink)
	}
	if _, err := os.Stat(firstPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected old attachment removed, stat error: %v", err)
	}

	opened, err := service.Open(context.Background(), transactionID)
	if err != nil {
		t.Fatalf("open replacement: %v", err)
	}
	if opened.ContentType != "image/png" || opened.Filename != "transaction-"+transactionID.String()+".png" || opened.Size != int64(len(png)) {
		_ = opened.File.Close()
		t.Fatalf("unexpected opened attachment metadata: %+v", opened)
	}
	if err := opened.File.Close(); err != nil {
		t.Fatalf("close opened attachment: %v", err)
	}

	if err := service.Delete(context.Background(), transactionID); err != nil {
		t.Fatalf("delete attachment: %v", err)
	}
	if link := repoLink(t, repo); link != nil {
		t.Fatalf("expected file link cleared, got %q", *link)
	}
	if _, err := os.Stat(filepath.Join(uploadDir, filepath.FromSlash(*secondLink))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected deleted attachment removed, stat error: %v", err)
	}
}

func TestTransactionAttachmentService_EnforcesSizeAndType(t *testing.T) {
	tests := []struct {
		name    string
		content []byte
		wantErr error
	}{
		{
			name:    "over limit",
			content: bytes.Repeat([]byte{'a'}, int(domain.MaxTransactionAttachmentBytes+1)),
			wantErr: domain.ErrAttachmentTooLarge,
		},
		{
			name:    "unsupported type",
			content: []byte("plain text is not an allowed attachment"),
			wantErr: domain.ErrUnsupportedAttachment,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &memoryTransactionAttachmentRepo{exists: true}
			uploadDir := t.TempDir()
			service := NewTransactionAttachmentService(repo, uploadDir, slog.New(slog.NewTextHandler(io.Discard, nil)))
			err := service.Upload(context.Background(), uuid.New(), bytes.NewReader(test.content))
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("expected error %v, got %v", test.wantErr, err)
			}
			if link := repoLink(t, repo); link != nil {
				t.Fatalf("failed upload changed file link to %q", *link)
			}
			var remainingFiles []string
			err = filepath.WalkDir(uploadDir, func(path string, entry os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if !entry.IsDir() {
					remainingFiles = append(remainingFiles, path)
				}
				return nil
			})
			if err != nil {
				t.Fatalf("walk upload directory: %v", err)
			}
			if len(remainingFiles) != 0 {
				t.Fatalf("failed upload left files behind: %v", remainingFiles)
			}
		})
	}
}

func TestTransactionAttachmentService_AcceptsExactly10Megabytes(t *testing.T) {
	content := bytes.Repeat([]byte{0}, int(domain.MaxTransactionAttachmentBytes))
	copy(content, []byte("%PDF-1.7\n"))
	repo := &memoryTransactionAttachmentRepo{exists: true}
	uploadDir := t.TempDir()
	svc := NewTransactionAttachmentService(repo, uploadDir, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := svc.Upload(context.Background(), uuid.New(), bytes.NewReader(content)); err != nil {
		t.Fatalf("upload exactly 10,000,000 bytes: %v", err)
	}
	link := repoLink(t, repo)
	if link == nil {
		t.Fatal("expected a stored file link")
	}
	info, err := os.Stat(filepath.Join(uploadDir, filepath.FromSlash(*link)))
	if err != nil {
		t.Fatalf("stat stored attachment: %v", err)
	}
	if info.Size() != domain.MaxTransactionAttachmentBytes {
		t.Fatalf("expected file size %d, got %d", domain.MaxTransactionAttachmentBytes, info.Size())
	}
}

func TestTransactionAttachmentService_CleansUpAfterDatabaseUpdateFailure(t *testing.T) {
	repo := &memoryTransactionAttachmentRepo{exists: true}
	uploadDir := t.TempDir()
	svc := NewTransactionAttachmentService(repo, uploadDir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	transactionID := uuid.New()
	if err := svc.Upload(context.Background(), transactionID, bytes.NewReader([]byte("%PDF-1.7\nold"))); err != nil {
		t.Fatalf("upload initial attachment: %v", err)
	}
	oldLink := repoLink(t, repo)
	oldPath := filepath.Join(uploadDir, filepath.FromSlash(*oldLink))

	repo.setErr = errors.New("database update failed")
	if err := svc.Upload(context.Background(), transactionID, bytes.NewReader([]byte("%PDF-1.7\nnew"))); err == nil {
		t.Fatal("expected database update error")
	}
	currentLink := repoLink(t, repo)
	if currentLink == nil || *currentLink != *oldLink {
		t.Fatalf("failed replacement changed stored link: %v", currentLink)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("failed replacement removed old file: %v", err)
	}
	remainingFiles := attachmentFiles(t, uploadDir)
	if len(remainingFiles) != 1 || remainingFiles[0] != oldPath {
		t.Fatalf("expected only the original file to remain, got %v", remainingFiles)
	}
}

func TestTransactionAttachmentService_RetainsFileOnAmbiguousCommitFailure(t *testing.T) {
	commitErr := errors.New("commit outcome unknown")
	repo := &memoryTransactionAttachmentRepo{
		exists:             true,
		commitErr:          commitErr,
		applyCommitOnError: true,
	}
	uploadDir := t.TempDir()
	svc := NewTransactionAttachmentService(repo, uploadDir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	err := svc.Upload(context.Background(), uuid.New(), bytes.NewReader([]byte("%PDF-1.7\nreceipt")))
	if !errors.Is(err, commitErr) {
		t.Fatalf("expected commit error, got %v", err)
	}

	link := repoLink(t, repo)
	if link == nil {
		t.Fatal("expected committed link despite ambiguous error")
	}
	if _, err := os.Stat(filepath.Join(uploadDir, filepath.FromSlash(*link))); err != nil {
		t.Fatalf("expected file retained for committed link: %v", err)
	}
}

func TestTransactionAttachmentService_RequiresOOXMLContent(t *testing.T) {
	validDocx := officeArchive(t, "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml", "word/document.xml")
	randomZip := officeArchive(t, "application/zip", "word/document.xml")

	tests := []struct {
		name    string
		content []byte
		wantErr error
	}{
		{name: "valid DOCX", content: validDocx},
		{name: "renamed ZIP", content: randomZip, wantErr: domain.ErrUnsupportedAttachment},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &memoryTransactionAttachmentRepo{exists: true}
			uploadDir := t.TempDir()
			svc := NewTransactionAttachmentService(repo, uploadDir, slog.New(slog.NewTextHandler(io.Discard, nil)))
			err := svc.Upload(context.Background(), uuid.New(), bytes.NewReader(test.content))
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("expected error %v, got %v", test.wantErr, err)
			}
			if test.wantErr == nil {
				link := repoLink(t, repo)
				if link == nil || !strings.HasSuffix(*link, ".docx") {
					t.Fatalf("expected DOCX storage key, got %v", link)
				}
			}
		})
	}
}

func TestTransactionAttachmentService_DeleteTransactionRemovesAttachment(t *testing.T) {
	repo := &memoryTransactionAttachmentRepo{exists: true}
	uploadDir := t.TempDir()
	svc := NewTransactionAttachmentService(repo, uploadDir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	transactionID := uuid.New()
	if err := svc.Upload(context.Background(), transactionID, bytes.NewReader([]byte("%PDF-1.7\nreceipt"))); err != nil {
		t.Fatalf("upload attachment: %v", err)
	}
	link := repoLink(t, repo)
	path := filepath.Join(uploadDir, filepath.FromSlash(*link))

	if err := svc.DeleteTransaction(context.Background(), transactionID); err != nil {
		t.Fatalf("delete transaction and attachment: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected parent deletion to remove attachment, stat error: %v", err)
	}
}

func repoLink(t *testing.T, repo *memoryTransactionAttachmentRepo) *string {
	t.Helper()
	repo.mu.Lock()
	defer repo.mu.Unlock()
	return cloneTestString(repo.link)
}

func attachmentFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk attachment directory: %v", err)
	}
	return files
}

func cloneTestString(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func officeArchive(t *testing.T, contentType, documentPath string) []byte {
	t.Helper()
	var content bytes.Buffer
	writer := zip.NewWriter(&content)
	parts := map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="` + contentType + `"/></Types>`,
		documentPath:          `<document/>`,
	}
	for name, value := range parts {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("create archive entry: %v", err)
		}
		if _, err := io.WriteString(entry, value); err != nil {
			t.Fatalf("write archive entry: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}
	return content.Bytes()
}
