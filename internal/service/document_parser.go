package service

import (
	"archive/zip"
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"dyva-fin-be/internal/domain"
)

type detectedFileType string

const (
	fileTypePDF  detectedFileType = "pdf"
	fileTypeJPEG detectedFileType = "jpeg"
	fileTypePNG  detectedFileType = "png"
	fileTypeWEBP detectedFileType = "webp"
	fileTypeDOCX detectedFileType = "docx"
	fileTypeXLSX detectedFileType = "xlsx"
	fileTypeText detectedFileType = "text"
)

// sentAsFile reports whether the document is sent to the AI as the original file.
// Only plain text (CSV/TXT) is sent as text; everything else (including scans and photos)
// is read by the AI directly, so no document-parsing libraries are needed.
func (t detectedFileType) sentAsFile() bool {
	return t != fileTypeText
}

// mimeType returns the MIME type used when sending the file to the AI.
func (t detectedFileType) mimeType() string {
	switch t {
	case fileTypePDF:
		return "application/pdf"
	case fileTypeJPEG:
		return "image/jpeg"
	case fileTypePNG:
		return "image/png"
	case fileTypeWEBP:
		return "image/webp"
	case fileTypeDOCX:
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case fileTypeXLSX:
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	default:
		return "text/plain"
	}
}

// ExtractionParseError carries a structured extraction error code and message.
type ExtractionParseError struct {
	Code    domain.ExtractionErrorCode
	Message string
}

func (e *ExtractionParseError) Error() string {
	return e.Message
}

// DetectFileType sniffs the real file type from content bytes (not just the extension).
func DetectFileType(filename string, data []byte) (detectedFileType, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%w: uploaded file is empty", domain.ErrUnsupportedMediaType)
	}

	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return fileTypePDF, nil
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return fileTypeJPEG, nil
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return fileTypePNG, nil
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return fileTypeWEBP, nil
	}

	if len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")) {
		switch string(data[8:12]) {
		case "heic", "heix", "heif", "mif1":
			return "", fmt.Errorf("%w: HEIC/HEIF photos are not supported; please upload JPG or PNG", domain.ErrUnsupportedMediaType)
		}
	}

	if bytes.HasPrefix(data, []byte("PK\x03\x04")) || bytes.HasPrefix(data, []byte("PK\x05\x06")) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return "", fmt.Errorf("%w: invalid zip-based document", domain.ErrUnsupportedMediaType)
		}
		for _, f := range zr.File {
			switch f.Name {
			case "word/document.xml":
				return fileTypeDOCX, nil
			case "xl/workbook.xml":
				return fileTypeXLSX, nil
			}
		}
		return "", fmt.Errorf("%w: unsupported zip archive; expected DOCX or XLSX", domain.ErrUnsupportedMediaType)
	}

	// Plain text (CSV/TXT): valid UTF-8 without NUL bytes.
	if !bytes.ContainsRune(data, 0) && utf8.Valid(data) {
		switch strings.ToLower(filepath.Ext(filename)) {
		case ".csv", ".txt", ".tsv", "":
			return fileTypeText, nil
		}
	}

	return "", fmt.Errorf("%w: unsupported file type; accepted formats are PDF (including scans), JPG, PNG, WEBP, DOCX, XLSX, CSV, and TXT", domain.ErrUnsupportedMediaType)
}

// pdfPageObject matches page objects ("/Type /Page", not "/Type /Pages").
var pdfPageObject = regexp.MustCompile(`/Type\s*/Page[^s]`)

// CountPDFPages estimates the page count by counting page objects. PDFs that keep their objects
// in compressed streams return 0, which callers treat as "unknown" rather than as an error.
func CountPDFPages(data []byte) int {
	return len(pdfPageObject.FindAllIndex(data, -1))
}

// ExtractPlainText validates a plain-text document (CSV/TXT) and enforces maxChars.
func ExtractPlainText(data []byte, maxChars int) (string, error) {
	text := strings.TrimSpace(string(data))
	if text == "" {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrNoTextExtracted,
			Message: "The document is empty.",
		}
	}
	if maxChars > 0 && len(text) > maxChars {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrUnsupportedContent,
			Message: fmt.Sprintf("Document text length (%d chars) exceeds the maximum limit (%d chars).", len(text), maxChars),
		}
	}
	return text, nil
}
