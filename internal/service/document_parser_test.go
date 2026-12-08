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

	t.Run("binary executable masquerading as csv returns ErrUnsupportedMediaType", func(t *testing.T) {
		exe := []byte{'M', 'Z', 0x90, 0x00, 0x03, 0x00}
		_, err := DetectFileType("fake.csv", exe)
		if !errors.Is(err, domain.ErrUnsupportedMediaType) {
			t.Fatalf("expected ErrUnsupportedMediaType, got %v", err)
		}
	})

	t.Run("photos are detected by content, not extension", func(t *testing.T) {
		cases := []struct {
			name string
			data []byte
			want detectedFileType
			mime string
		}{
			{"struk.jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}, fileTypeJPEG, "image/jpeg"},
			{"nota.csv", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00}, fileTypePNG, "image/png"},
			{"kwitansi.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), fileTypeWEBP, "image/webp"},
		}
		for _, c := range cases {
			ft, err := DetectFileType(c.name, c.data)
			if err != nil || ft != c.want {
				t.Fatalf("%s: expected %v, got %v err=%v", c.name, c.want, ft, err)
			}
			if !ft.sentAsFile() || ft.mimeType() != c.mime {
				t.Fatalf("%s: expected to be sent as file with mime %s", c.name, c.mime)
			}
		}
	})

	t.Run("HEIC photos are rejected with a clear message", func(t *testing.T) {
		heic := []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00")
		_, err := DetectFileType("IMG_0001.HEIC", heic)
		if !errors.Is(err, domain.ErrUnsupportedMediaType) || !strings.Contains(err.Error(), "JPG") {
			t.Fatalf("expected HEIC rejection, got %v", err)
		}
	})

	t.Run("PDF is sent as file; office documents are sent as text", func(t *testing.T) {
		if !fileTypePDF.sentAsFile() || fileTypePDF.mimeType() != "application/pdf" {
			t.Fatal("PDF should be sent as a file")
		}
		if fileTypeDOCX.sentAsFile() || fileTypeXLSX.sentAsFile() || fileTypeCSV.sentAsFile() {
			t.Fatal("DOCX/XLSX/CSV should be converted to text")
		}
	})

	t.Run("CountPDFPages never panics on garbage", func(t *testing.T) {
		if n := CountPDFPages([]byte("%PDF-1.7 not really a pdf")); n != 0 {
			t.Fatalf("expected 0 pages for an unparseable PDF, got %d", n)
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
