package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type transactionAttachmentService struct {
	repo      domain.TransactionAttachmentRepo
	uploadDir string
	logger    *slog.Logger
}

type officeContentTypeOverride struct {
	ContentType string `xml:"ContentType,attr"`
	PartName    string `xml:"PartName,attr"`
}

func NewTransactionAttachmentService(repo domain.TransactionAttachmentRepo, uploadDir string, logger *slog.Logger) domain.TransactionAttachmentService {
	if logger == nil {
		logger = slog.Default()
	}
	return &transactionAttachmentService{
		repo:      repo,
		uploadDir: uploadDir,
		logger:    logger,
	}
}

func (s *transactionAttachmentService) Upload(ctx context.Context, transactionID uuid.UUID, content io.Reader) error {
	mutation, err := s.repo.BeginMutation(ctx, transactionID)
	if err != nil {
		return err
	}
	defer func() {
		if err := mutation.Rollback(); err != nil {
			s.logger.Error("failed to roll back transaction attachment mutation", slog.Any("error", err))
		}
	}()

	now := time.Now().UTC()
	dir, err := s.directory(now)
	if err != nil {
		return fmt.Errorf("prepare transaction attachment directory: %w", err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create transaction attachment directory: %w", err)
	}

	staged, err := os.CreateTemp(dir, ".transaction-attachment-*")
	if err != nil {
		return fmt.Errorf("stage transaction attachment: %w", err)
	}
	stagedPath := staged.Name()
	stagedClosed := false
	defer func() {
		if !stagedClosed {
			if err := staged.Close(); err != nil {
				s.logger.Error("failed to close staged transaction attachment",
					slog.String("path", stagedPath),
					slog.Any("error", err),
				)
			}
		}
		if err := os.Remove(stagedPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.logger.Error("failed to remove staged transaction attachment",
				slog.String("path", stagedPath),
				slog.Any("error", err),
			)
		}
	}()

	size, err := io.Copy(staged, io.LimitReader(content, domain.MaxTransactionAttachmentBytes+1))
	if err != nil {
		return fmt.Errorf("read transaction attachment: %w", err)
	}
	if size > domain.MaxTransactionAttachmentBytes {
		return domain.ErrAttachmentTooLarge
	}
	if size == 0 {
		return domain.ErrInvalidAttachment
	}
	if err := staged.Sync(); err != nil {
		return fmt.Errorf("sync staged transaction attachment: %w", err)
	}
	if err := staged.Close(); err != nil {
		return fmt.Errorf("close staged transaction attachment: %w", err)
	}
	stagedClosed = true

	extension, err := detectAttachmentExtension(stagedPath)
	if err != nil {
		return err
	}

	filename := uuid.NewString() + extension
	link := filepath.ToSlash(filepath.Join(now.Format("2006"), now.Format("01"), filename))
	finalPath, err := s.resolveLink(link)
	if err != nil {
		return err
	}

	if err := copyExclusive(stagedPath, finalPath); err != nil {
		return fmt.Errorf("persist transaction attachment: %w", err)
	}

	if err := mutation.SetLink(ctx, &link); err != nil {
		s.removeFile(link)
		return err
	}
	if err := mutation.Commit(); err != nil {
		s.logger.Error("transaction attachment commit outcome is uncertain; retaining new file",
			slog.String("file_link", link),
			slog.Any("error", err),
		)
		return err
	}

	if oldLink := mutation.CurrentLink(); oldLink != nil && *oldLink != link {
		s.removeFile(*oldLink)
	}
	return nil
}

func (s *transactionAttachmentService) Open(ctx context.Context, transactionID uuid.UUID) (domain.TransactionAttachment, error) {
	link, err := s.repo.GetLink(ctx, transactionID)
	if err != nil {
		return domain.TransactionAttachment{}, err
	}
	if link == nil {
		return domain.TransactionAttachment{}, domain.ErrNotFound
	}

	path, err := s.resolveLink(*link)
	if err != nil {
		return domain.TransactionAttachment{}, fmt.Errorf("resolve transaction attachment: %w", err)
	}
	file, err := os.Open(path)
	if err != nil {
		return domain.TransactionAttachment{}, fmt.Errorf("open transaction attachment: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return domain.TransactionAttachment{}, fmt.Errorf("stat transaction attachment: %w", err)
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return domain.TransactionAttachment{}, fmt.Errorf("stored transaction attachment is not a regular file")
	}

	contentType, ok := attachmentContentType(filepath.Ext(path))
	if !ok {
		_ = file.Close()
		return domain.TransactionAttachment{}, fmt.Errorf("unsupported stored transaction attachment extension")
	}
	return domain.TransactionAttachment{
		File:        file,
		Filename:    "transaction-" + transactionID.String() + filepath.Ext(path),
		ContentType: contentType,
		Size:        info.Size(),
	}, nil
}

func (s *transactionAttachmentService) Delete(ctx context.Context, transactionID uuid.UUID) error {
	mutation, err := s.repo.BeginMutation(ctx, transactionID)
	if err != nil {
		return err
	}
	defer func() {
		if err := mutation.Rollback(); err != nil {
			s.logger.Error("failed to roll back transaction attachment deletion", slog.Any("error", err))
		}
	}()

	oldLink := mutation.CurrentLink()
	if err := mutation.SetLink(ctx, nil); err != nil {
		return err
	}
	if err := mutation.Commit(); err != nil {
		return err
	}
	if oldLink != nil {
		s.removeFile(*oldLink)
	}
	return nil
}

func (s *transactionAttachmentService) DeleteTransaction(ctx context.Context, transactionID uuid.UUID) error {
	link, err := s.repo.DeleteTransaction(ctx, transactionID)
	if err != nil {
		return err
	}
	if link != nil {
		s.removeFile(*link)
	}
	return nil
}

func (s *transactionAttachmentService) directory(now time.Time) (string, error) {
	root, err := filepath.Abs(s.uploadDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, now.Format("2006"), now.Format("01")), nil
}

func (s *transactionAttachmentService) resolveLink(link string) (string, error) {
	parts := strings.Split(link, "/")
	if len(parts) != 3 || strings.Contains(link, "\\") || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid stored transaction attachment key")
	}
	year, err := strconv.Atoi(parts[0])
	if err != nil || year < 1 || year > 9999 {
		return "", fmt.Errorf("invalid stored transaction attachment year")
	}
	month, err := strconv.Atoi(parts[1])
	if err != nil || month < 1 || month > 12 || len(parts[1]) != 2 {
		return "", fmt.Errorf("invalid stored transaction attachment month")
	}
	extension := strings.ToLower(filepath.Ext(parts[2]))
	if _, ok := attachmentContentType(extension); !ok {
		return "", fmt.Errorf("invalid stored transaction attachment extension")
	}
	if _, err := uuid.Parse(strings.TrimSuffix(parts[2], filepath.Ext(parts[2]))); err != nil {
		return "", fmt.Errorf("invalid stored transaction attachment identifier")
	}

	root, err := filepath.Abs(s.uploadDir)
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, filepath.FromSlash(link))
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("transaction attachment key escapes upload directory")
	}
	return path, nil
}

func (s *transactionAttachmentService) removeFile(link string) {
	path, err := s.resolveLink(link)
	if err != nil {
		s.logger.Error("invalid transaction attachment key during cleanup",
			slog.String("file_link", link),
			slog.Any("error", err),
		)
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.logger.Error("failed to remove transaction attachment",
			slog.String("file_link", link),
			slog.Any("error", err),
		)
	}
}

func copyExclusive(sourcePath, destinationPath string) error {
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}

	destination, err := os.OpenFile(destinationPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		_ = source.Close()
		return err
	}
	_, copyErr := io.Copy(destination, source)
	sourceCloseErr := source.Close()
	if copyErr == nil {
		copyErr = sourceCloseErr
	}
	if copyErr == nil {
		copyErr = destination.Sync()
	}
	closeErr := destination.Close()
	if copyErr != nil {
		_ = os.Remove(destinationPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destinationPath)
		return closeErr
	}
	return nil
}

func detectAttachmentExtension(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open staged transaction attachment: %w", err)
	}
	defer file.Close()

	header := make([]byte, 512)
	n, err := file.Read(header)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read staged transaction attachment header: %w", err)
	}
	header = header[:n]

	if bytes.HasPrefix(bytes.TrimSpace(header), []byte("%PDF-")) {
		return ".pdf", nil
	}
	if bytes.HasPrefix(header, []byte{0xff, 0xd8, 0xff}) {
		return ".jpg", nil
	}
	if bytes.HasPrefix(header, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return ".png", nil
	}
	if bytes.HasPrefix(header, []byte("PK\x03\x04")) {
		return detectOfficeExtension(path)
	}
	return "", domain.ErrUnsupportedAttachment
}

func detectOfficeExtension(path string) (string, error) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return "", domain.ErrInvalidAttachment
	}
	defer archive.Close()

	var contentTypesFile *zip.File
	hasWordDocument := false
	hasWorkbook := false
	for _, file := range archive.File {
		switch file.Name {
		case "[Content_Types].xml":
			contentTypesFile = file
		case "word/document.xml":
			hasWordDocument = true
		case "xl/workbook.xml":
			hasWorkbook = true
		}
	}
	if contentTypesFile == nil || contentTypesFile.UncompressedSize64 > 1_000_000 || hasWordDocument == hasWorkbook {
		return "", domain.ErrUnsupportedAttachment
	}

	reader, err := contentTypesFile.Open()
	if err != nil {
		return "", domain.ErrInvalidAttachment
	}
	contentTypesXML, readErr := io.ReadAll(io.LimitReader(reader, 1_000_001))
	closeErr := reader.Close()
	if readErr != nil || closeErr != nil || len(contentTypesXML) > 1_000_000 {
		return "", domain.ErrInvalidAttachment
	}
	var contentTypes struct {
		Overrides []officeContentTypeOverride `xml:"Override"`
	}
	if err := xml.Unmarshal(contentTypesXML, &contentTypes); err != nil {
		return "", domain.ErrInvalidAttachment
	}

	if hasWordDocument {
		if !hasOfficeContentType(contentTypes.Overrides, "/word/document.xml", "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml") {
			return "", domain.ErrUnsupportedAttachment
		}
		return ".docx", nil
	}
	if !hasOfficeContentType(contentTypes.Overrides, "/xl/workbook.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml") {
		return "", domain.ErrUnsupportedAttachment
	}
	return ".xlsx", nil
}

func hasOfficeContentType(overrides []officeContentTypeOverride, partName, contentType string) bool {
	for _, override := range overrides {
		if override.PartName == partName && override.ContentType == contentType {
			return true
		}
	}
	return false
}

func attachmentContentType(extension string) (string, bool) {
	switch strings.ToLower(extension) {
	case ".pdf":
		return "application/pdf", true
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	case ".png":
		return "image/png", true
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document", true
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", true
	default:
		return "", false
	}
}
