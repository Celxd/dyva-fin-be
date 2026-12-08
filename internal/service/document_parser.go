package service

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"dyva-fin-be/internal/domain"

	"github.com/ledongthuc/pdf"
	"github.com/xuri/excelize/v2"
)

type detectedFileType string

const (
	fileTypePDF  detectedFileType = "pdf"
	fileTypeDOCX detectedFileType = "docx"
	fileTypeXLSX detectedFileType = "xlsx"
	fileTypeCSV  detectedFileType = "csv"
	fileTypeJPEG detectedFileType = "jpeg"
	fileTypePNG  detectedFileType = "png"
	fileTypeWEBP detectedFileType = "webp"
)

// sentAsFile reports whether the document is sent to the AI as the original file
// (so scans and photos can be read) instead of being converted to text first.
func (t detectedFileType) sentAsFile() bool {
	switch t {
	case fileTypePDF, fileTypeJPEG, fileTypePNG, fileTypeWEBP:
		return true
	}
	return false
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
		return "text/csv"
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

// DetectFileType sniffs the real file type from content bytes (not just extension).
func DetectFileType(filename string, data []byte) (detectedFileType, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%w: uploaded file is empty", domain.ErrUnsupportedMediaType)
	}

	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return fileTypePDF, nil
	}

	// Photos and scans (struk, nota, kwitansi) are read directly by the AI.
	if bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}) {
		return fileTypeJPEG, nil
	}
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return fileTypePNG, nil
	}
	if len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return fileTypeWEBP, nil
	}
	if len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")) {
		brand := string(data[8:12])
		if brand == "heic" || brand == "heix" || brand == "mif1" || brand == "heif" {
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

	// CSV: must be valid UTF-8 text without NUL bytes, and have .csv extension or valid CSV structure.
	if !bytes.ContainsRune(data, 0) && utf8.Valid(data) {
		ext := strings.ToLower(filepath.Ext(filename))
		if ext == ".csv" || ext == "" || ext == ".txt" {
			return fileTypeCSV, nil
		}
	}

	return "", fmt.Errorf("%w: unsupported file type; accepted formats are PDF (including scans), JPG, PNG, WEBP, DOCX, XLSX, and CSV", domain.ErrUnsupportedMediaType)
}

// CountPDFPages returns the number of pages in a PDF, or 0 if the PDF cannot be parsed
// locally (the AI may still be able to read it, so this is not treated as an error).
func CountPDFPages(data []byte) (pages int) {
	// The PDF library can panic on malformed files; never let that crash the server.
	defer func() {
		if recover() != nil {
			pages = 0
		}
	}()
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0
	}
	return reader.NumPage()
}

// ExtractTextFromDocument extracts plain text from PDF, DOCX, XLSX, or CSV bytes and enforces maxChars.
// PDFs and images are normally sent to the AI as files; PDF text extraction is kept for completeness.
func ExtractTextFromDocument(fileType detectedFileType, data []byte, maxChars int) (string, error) {
	var text string
	var err error

	switch fileType {
	case fileTypePDF:
		text, err = extractPDFText(data)
	case fileTypeDOCX:
		text, err = extractDOCXText(data)
	case fileTypeXLSX:
		text, err = extractXLSXText(data)
	case fileTypeCSV:
		text, err = extractCSVText(data)
	default:
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrUnsupportedContent,
			Message: "Unsupported document format.",
		}
	}
	if err != nil {
		return "", err
	}

	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrNoTextExtracted,
			Message: "No readable text found in document. Scanned or image-only documents are not supported.",
		}
	}

	if maxChars > 0 && len(trimmed) > maxChars {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrUnsupportedContent,
			Message: fmt.Sprintf("Document text length (%d chars) exceeds the maximum limit (%d chars).", len(trimmed), maxChars),
		}
	}

	return trimmed, nil
}

func extractPDFText(data []byte) (string, error) {
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrUnsupportedContent,
			Message: "Failed to parse PDF document.",
		}
	}
	plainReader, err := reader.GetPlainText()
	if err != nil {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrNoTextExtracted,
			Message: "Failed to extract text from PDF.",
		}
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, plainReader); err != nil {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrNoTextExtracted,
			Message: "Failed to read extracted PDF text.",
		}
	}
	return buf.String(), nil
}

func extractDOCXText(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrUnsupportedContent,
			Message: "Failed to open DOCX archive.",
		}
	}

	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrUnsupportedContent,
			Message: "DOCX is missing word/document.xml.",
		}
	}

	rc, err := docFile.Open()
	if err != nil {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrUnsupportedContent,
			Message: "Failed to read DOCX content.",
		}
	}
	defer func() { _ = rc.Close() }()

	dec := xml.NewDecoder(rc)
	var out strings.Builder
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", &ExtractionParseError{
				Code:    domain.ExtractionErrUnsupportedContent,
				Message: "Invalid DOCX XML structure.",
			}
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tab":
				out.WriteByte('\t')
			case "br":
				out.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p", "tr":
				out.WriteByte('\n')
			case "tc":
				out.WriteByte('\t')
			}
		case xml.CharData:
			out.Write(t)
		}
	}
	return out.String(), nil
}

func extractXLSXText(data []byte) (string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrUnsupportedContent,
			Message: "Failed to parse XLSX spreadsheet.",
		}
	}
	defer func() { _ = f.Close() }()

	var out strings.Builder
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil {
			continue
		}
		out.WriteString("Sheet: ")
		out.WriteString(sheet)
		out.WriteByte('\n')
		for _, row := range rows {
			if len(row) == 0 {
				continue
			}
			out.WriteString(strings.Join(row, "\t"))
			out.WriteByte('\n')
		}
	}
	return out.String(), nil
}

func extractCSVText(data []byte) (string, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		return "", &ExtractionParseError{
			Code:    domain.ExtractionErrUnsupportedContent,
			Message: "Failed to parse CSV content.",
		}
	}
	var out strings.Builder
	for _, rec := range records {
		out.WriteString(strings.Join(rec, "\t"))
		out.WriteByte('\n')
	}
	return out.String(), nil
}
