package service

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"dyva-fin-be/internal/domain"

	"github.com/xuri/excelize/v2"
)

func TestDetectFileTypeAndExtractText(t *testing.T) {
	t.Run("empty file returns ErrUnsupportedMediaType", func(t *testing.T) {
		_, err := DetectFileType("empty.csv", nil)
		if !errors.Is(err, domain.ErrUnsupportedMediaType) {
			t.Fatalf("expected ErrUnsupportedMediaType, got %v", err)
		}
	})

	t.Run("binary image masquerading as csv returns ErrUnsupportedMediaType", func(t *testing.T) {
		pngHeader := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00}
		_, err := DetectFileType("fake.csv", pngHeader)
		if !errors.Is(err, domain.ErrUnsupportedMediaType) {
			t.Fatalf("expected ErrUnsupportedMediaType, got %v", err)
		}
	})

	t.Run("valid CSV extracts text", func(t *testing.T) {
		data := []byte("Item,Amount\nVenue,1500000\n")
		ft, err := DetectFileType("budget.csv", data)
		if err != nil || ft != fileTypeCSV {
			t.Fatalf("expected fileTypeCSV, got %v, err=%v", ft, err)
		}
		text, err := ExtractTextFromDocument(ft, data, 10000)
		if err != nil || !strings.Contains(text, "Venue") {
			t.Fatalf("unexpected CSV text=%q, err=%v", text, err)
		}
	})

	t.Run("valid DOCX extracts text", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		fw, _ := zw.Create("word/document.xml")
		_, _ = fw.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Sewa Venue 5000000</w:t></w:r></w:p></w:body></w:document>`))
		_ = zw.Close()

		ft, err := DetectFileType("budget.docx", buf.Bytes())
		if err != nil || ft != fileTypeDOCX {
			t.Fatalf("expected fileTypeDOCX, got %v, err=%v", ft, err)
		}
		text, err := ExtractTextFromDocument(ft, buf.Bytes(), 10000)
		if err != nil || !strings.Contains(text, "Sewa Venue 5000000") {
			t.Fatalf("unexpected DOCX text=%q, err=%v", text, err)
		}
	})

	t.Run("valid XLSX extracts text", func(t *testing.T) {
		f := excelize.NewFile()
		_ = f.SetCellValue("Sheet1", "A1", "Catering")
		_ = f.SetCellValue("Sheet1", "B1", "2500000")
		buf, err := f.WriteToBuffer()
		if err != nil {
			t.Fatalf("excelize WriteToBuffer failed: %v", err)
		}

		ft, err := DetectFileType("budget.xlsx", buf.Bytes())
		if err != nil || ft != fileTypeXLSX {
			t.Fatalf("expected fileTypeXLSX, got %v, err=%v", ft, err)
		}
		text, err := ExtractTextFromDocument(ft, buf.Bytes(), 10000)
		if err != nil || !strings.Contains(text, "Catering") || !strings.Contains(text, "2500000") {
			t.Fatalf("unexpected XLSX text=%q, err=%v", text, err)
		}
	})

	t.Run("exceeding maxChars returns unsupported_content", func(t *testing.T) {
		data := []byte("Item,Amount\nVenue,1500000\n")
		_, err := ExtractTextFromDocument(fileTypeCSV, data, 5)
		var parseErr *ExtractionParseError
		if !errors.As(err, &parseErr) || parseErr.Code != domain.ExtractionErrUnsupportedContent {
			t.Fatalf("expected unsupported_content, got %v", err)
		}
	})
}
