package service

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"dyva-fin-be/internal/domain"
)

func zipWith(t *testing.T, name string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	_, _ = w.Write([]byte("<x/>"))
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestDetectFileType(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		data     []byte
		want     detectedFileType
		mime     string
		asFile   bool
	}{
		{"pdf", "proposal.pdf", []byte("%PDF-1.7 ..."), fileTypePDF, "application/pdf", true},
		{"jpeg", "struk.jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00}, fileTypeJPEG, "image/jpeg", true},
		{"png named csv", "nota.csv", []byte("\x89PNG\r\n\x1a\n\x00"), fileTypePNG, "image/png", true},
		{"webp", "kwitansi.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), fileTypeWEBP, "image/webp", true},
		{"docx", "rab.docx", zipWith(t, "word/document.xml"), fileTypeDOCX, fileTypeDOCX.mimeType(), true},
		{"xlsx", "rab.xlsx", zipWith(t, "xl/workbook.xml"), fileTypeXLSX, fileTypeXLSX.mimeType(), true},
		{"csv", "rab.csv", []byte("Item,Amount\nVenue,1500000\n"), fileTypeText, "text/plain", false},
		{"txt", "catatan.txt", []byte("Konsumsi 500rb"), fileTypeText, "text/plain", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := DetectFileType(c.filename, c.data)
			if err != nil || got != c.want {
				t.Fatalf("expected %v, got %v err=%v", c.want, got, err)
			}
			if got.mimeType() != c.mime || got.sentAsFile() != c.asFile {
				t.Fatalf("unexpected mime=%q sentAsFile=%v", got.mimeType(), got.sentAsFile())
			}
		})
	}
}

func TestDetectFileType_Rejections(t *testing.T) {
	cases := map[string]struct {
		filename string
		data     []byte
		contains string
	}{
		"empty":       {"a.csv", nil, "empty"},
		"executable":  {"a.csv", []byte{'M', 'Z', 0x90, 0x00}, "unsupported file type"},
		"heic photo":  {"IMG_0001.HEIC", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00"), "JPG"},
		"other zip":   {"a.zip", zipWith(t, "readme.txt"), "DOCX or XLSX"},
		"broken zip":  {"a.docx", []byte("PK\x03\x04garbage"), "invalid zip"},
		"text as exe": {"a.exe", []byte("hello"), "unsupported file type"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := DetectFileType(c.filename, c.data)
			if !errors.Is(err, domain.ErrUnsupportedMediaType) || !strings.Contains(err.Error(), c.contains) {
				t.Fatalf("expected ErrUnsupportedMediaType containing %q, got %v", c.contains, err)
			}
		})
	}
}

func TestCountPDFPages(t *testing.T) {
	pdf := []byte("%PDF-1.4\n1 0 obj << /Type /Pages /Count 2 >>\n2 0 obj << /Type /Page >>\n3 0 obj <</Type/Page/Parent 1 0 R>>\n")
	if n := CountPDFPages(pdf); n != 2 {
		t.Fatalf("expected 2 pages, got %d", n)
	}
	if n := CountPDFPages([]byte("%PDF-1.7 compressed")); n != 0 {
		t.Fatalf("expected 0 (unknown) pages, got %d", n)
	}
}

func TestExtractPlainText(t *testing.T) {
	text, err := ExtractPlainText([]byte("  Venue,1000  \n"), 100)
	if err != nil || text != "Venue,1000" {
		t.Fatalf("unexpected text=%q err=%v", text, err)
	}

	var parseErr *ExtractionParseError
	if _, err := ExtractPlainText([]byte("   "), 100); !errors.As(err, &parseErr) || parseErr.Code != domain.ExtractionErrNoTextExtracted {
		t.Fatalf("expected no_text_extracted, got %v", err)
	}
	if _, err := ExtractPlainText([]byte("Venue,1000"), 5); !errors.As(err, &parseErr) || parseErr.Code != domain.ExtractionErrUnsupportedContent {
		t.Fatalf("expected unsupported_content, got %v", err)
	}
	if parseErr.Error() == "" {
		t.Fatal("parse error should have a message")
	}
}
