package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dyva-fin-be/internal/domain"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(bytes.NewBufferString(body)),
		Header:     make(http.Header),
	}
}

// responsesBody wraps structured output text the way the Responses API returns it.
func responsesBody(t *testing.T, outputText string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"status": "completed",
		"output": []any{
			map[string]any{"type": "reasoning", "summary": []any{}},
			map[string]any{
				"type": "message",
				"content": []any{
					map[string]any{"type": "output_text", "text": outputText},
				},
			},
		},
		"usage": map[string]any{"input_tokens": 1200, "output_tokens": 300, "total_tokens": 1500},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func newTestOpenAIClient(rt roundTripFunc) *openAIHTTPClient {
	return &openAIHTTPClient{
		apiKey:          "test-key",
		model:           "gpt-6-luna",
		reasoningEffort: "low",
		endpoint:        "http://mock.openai.local/v1/responses",
		timeout:         5 * time.Second,
		httpClient:      &http.Client{Transport: rt},
		logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		retryDelay:      1 * time.Millisecond,
	}
}

const validOutput = `{"found":true,"source_sections":["Lampiran RAB"],"lines":[{"source_text":"Sewa venue","description":"Sewa venue","section":"Lampiran RAB","line_type":"item","qty":null,"unit":null,"unit_price":null,"line_total":1000,"suggested_category_name":"Venue"}],"document_total":1000,"unreadable_lines":[]}`

func TestOpenAIClient_RequestShapeAndRetryOn429(t *testing.T) {
	var calls int32
	var sentBody map[string]any

	client := newTestOpenAIClient(func(r *http.Request) (*http.Response, error) {
		n := atomic.AddInt32(&calls, 1)
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing bearer token")
		}
		if n == 1 {
			return jsonResponse(http.StatusTooManyRequests, `{}`), nil
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &sentBody); err != nil {
			t.Fatalf("request body is not JSON: %v", err)
		}
		return jsonResponse(http.StatusOK, responsesBody(t, validOutput)), nil
	})

	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)
	res, err := client.Extract(context.Background(), domain.OpenAIExtractionInput{
		Kind:       domain.ExtractionKindExpense,
		Filename:   "struk.png",
		MimeType:   "image/png",
		File:       png,
		Categories: []string{"Venue", "Konsumsi"},
	})
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if calls != 2 || !res.Found || len(res.Lines) != 1 || res.Lines[0].LineTotal != 1000 {
		t.Fatalf("unexpected result: calls=%d res=%+v", calls, res)
	}
	if res.Lines[0].SuggestedCategoryName == nil || *res.Lines[0].SuggestedCategoryName != "Venue" {
		t.Fatalf("unexpected category: %+v", res.Lines[0].SuggestedCategoryName)
	}

	// Request shape: Responses API, model, reasoning effort, image part, expense prompt, category enum.
	if sentBody["model"] != "gpt-6-luna" {
		t.Errorf("model = %v", sentBody["model"])
	}
	if r, _ := sentBody["reasoning"].(map[string]any); r["effort"] != "low" {
		t.Errorf("reasoning = %v", sentBody["reasoning"])
	}
	if instr, _ := sentBody["instructions"].(string); !strings.Contains(instr, "ACTUAL EXPENSE") || !strings.Contains(instr, "AVOID DOUBLE COUNTING") {
		t.Errorf("instructions do not contain the expense prompt")
	}
	raw, _ := json.Marshal(sentBody["input"])
	if !strings.Contains(string(raw), `"type":"input_image"`) || !strings.Contains(string(raw), "data:image/png;base64,") {
		t.Errorf("image was not sent as input_image: %s", raw)
	}
	schemaRaw, _ := json.Marshal(sentBody["text"])
	if !strings.Contains(string(schemaRaw), `"enum":["Venue","Konsumsi"]`) || !strings.Contains(string(schemaRaw), `"strict":true`) {
		t.Errorf("schema does not restrict categories: %s", schemaRaw)
	}
}

func TestOpenAIClient_PDFAndTextInputs(t *testing.T) {
	pdfParts, err := buildDocumentContent(domain.OpenAIExtractionInput{
		Kind: domain.ExtractionKindBudget, Filename: "proposal.pdf", MimeType: "application/pdf", File: []byte("%PDF-1.7"),
	})
	if err != nil || pdfParts[0]["type"] != "input_file" || pdfParts[0]["filename"] != "proposal.pdf" {
		t.Fatalf("PDF should be sent as input_file, got %v err=%v", pdfParts, err)
	}

	textParts, err := buildDocumentContent(domain.OpenAIExtractionInput{
		Kind: domain.ExtractionKindBudget, Filename: "rab.xlsx", MimeType: "text/csv", Text: "Sewa venue\t1000",
	})
	if err != nil || textParts[0]["type"] != "input_text" || !strings.Contains(textParts[0]["text"].(string), "Sewa venue") {
		t.Fatalf("text documents should be sent as input_text, got %v err=%v", textParts, err)
	}

	if _, err := buildDocumentContent(domain.OpenAIExtractionInput{Kind: domain.ExtractionKindBudget}); err == nil {
		t.Fatal("expected error for empty input")
	}

	// Without categories the field is free text; with too many it also falls back.
	schema, _ := buildExtractionSchema(nil)
	if strings.Contains(string(schema), `"anyOf"`) || !json.Valid(schema) {
		t.Fatalf("schema without categories should be valid JSON with a free-text category")
	}
	many := make([]string, maxEnumCategories+1)
	for i := range many {
		many[i] = "c"
	}
	schema, _ = buildExtractionSchema(many)
	if strings.Contains(string(schema), `"anyOf"`) || !json.Valid(schema) {
		t.Fatalf("schema with too many categories should fall back to free text")
	}
}

func TestOpenAIClient_InvalidIncompleteAndRefusal(t *testing.T) {
	input := domain.OpenAIExtractionInput{Kind: domain.ExtractionKindBudget, Filename: "a.csv", Text: "Venue 1000"}

	cases := map[string]string{
		"malformed JSON":   responsesBody(t, "not-json"),
		"incomplete":       `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[]}`,
		"refusal":          `{"status":"completed","output":[{"type":"message","content":[{"type":"refusal","refusal":"no"}]}]}`,
		"empty":            `{"status":"completed","output":[]}`,
		"negative total":   responsesBody(t, `{"found":true,"source_sections":[],"lines":[],"document_total":-5,"unreadable_lines":[]}`),
		"undecodable body": `<<<`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			client := newTestOpenAIClient(func(r *http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusOK, body), nil
			})
			_, err := client.Extract(context.Background(), input)
			var aiErr *OpenAIClientError
			if !errors.As(err, &aiErr) || aiErr.Code != domain.ExtractionErrAIInvalidOutput {
				t.Fatalf("expected ai_invalid_output, got %v", err)
			}
		})
	}
}

func TestOpenAIClient_BadRequestIsNotRetriedAndShowsMessage(t *testing.T) {
	var calls int32
	client := newTestOpenAIClient(func(r *http.Request) (*http.Response, error) {
		atomic.AddInt32(&calls, 1)
		return jsonResponse(http.StatusBadRequest, `{"error":{"message":"Unsupported parameter: 'temperature'"}}`), nil
	})
	_, err := client.Extract(context.Background(), domain.OpenAIExtractionInput{Kind: domain.ExtractionKindBudget, Text: "x"})
	if calls != 1 {
		t.Fatalf("400 should not be retried, calls=%d", calls)
	}
	if err == nil || !strings.Contains(err.Error(), "Unsupported parameter") {
		t.Fatalf("expected OpenAI error message to be surfaced, got %v", err)
	}
}

func TestOpenAIClient_MissingAPIKey(t *testing.T) {
	client := newTestOpenAIClient(nil)
	client.apiKey = ""
	_, err := client.Extract(context.Background(), domain.OpenAIExtractionInput{Kind: domain.ExtractionKindBudget, Text: "x"})
	var aiErr *OpenAIClientError
	if !errors.As(err, &aiErr) || aiErr.Code != domain.ExtractionErrAIUnavailable {
		t.Fatalf("expected ai_unavailable, got %v", err)
	}
}
