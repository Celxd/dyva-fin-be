package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"dyva-fin-be/internal/domain"
)

const openAIChatCompletionsURL = "https://api.openai.com/v1/chat/completions"

// OpenAIClientError represents a categorized failure when calling OpenAI.
type OpenAIClientError struct {
	Code    domain.ExtractionErrorCode
	Message string
}

func (e *OpenAIClientError) Error() string {
	return e.Message
}

type openAIHTTPClient struct {
	apiKey     string
	model      string
	endpoint   string
	httpClient *http.Client
	logger     *slog.Logger
	retryDelay time.Duration
}

// NewOpenAIExtractionClient creates an OpenAIExtractionClient using net/http.
func NewOpenAIExtractionClient(apiKey, model string, logger *slog.Logger) domain.OpenAIExtractionClient {
	if logger == nil {
		logger = slog.Default()
	}
	if model == "" {
		model = "gpt-4o-mini"
	}
	return &openAIHTTPClient{
		apiKey:     apiKey,
		model:      model,
		endpoint:   openAIChatCompletionsURL,
		httpClient: &http.Client{Timeout: 60 * time.Second},
		logger:     logger,
		retryDelay: 1 * time.Second,
	}
}

func (c *openAIHTTPClient) ExtractBudget(ctx context.Context, documentText string) (domain.OpenAIExtractionResult, error) {
	if c.apiKey == "" {
		return domain.OpenAIExtractionResult{}, &OpenAIClientError{
			Code:    domain.ExtractionErrAIUnavailable,
			Message: "OpenAI API key is not configured.",
		}
	}

	reqBody := map[string]any{
		"model":       c.model,
		"temperature": 0,
		"messages": []map[string]string{
			{
				"role": "system",
				"content": "You extract budget line items from Indonesian or English event/project budget documents. " +
					"Return only actual budget line items (exclude subtotals, headers, and grand totals from lines). " +
					"Normalize all monetary amounts to integer Indonesian Rupiah (e.g. 'Rp 1.500.000' -> 1500000, '1,5 jt' -> 1500000). " +
					"If a grand total is stated in the document, set document_total to that integer; otherwise null.",
			},
			{
				"role":    "user",
				"content": documentText,
			},
		},
		"response_format": map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "budget_extraction",
				"strict": true,
				"schema": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"lines", "document_total"},
					"properties": map[string]any{
						"document_total": map[string]any{
							"type": []string{"integer", "null"},
						},
						"lines": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type":                 "object",
								"additionalProperties": false,
								"required":             []string{"source_text", "suggested_category_name", "budget_amount"},
								"properties": map[string]any{
									"source_text":             map[string]any{"type": "string"},
									"suggested_category_name": map[string]any{"type": "string"},
									"budget_amount":           map[string]any{"type": "integer"},
								},
							},
						},
					},
				},
			},
		},
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return domain.OpenAIExtractionResult{}, fmt.Errorf("marshal openai request: %w", err)
	}

	var respBytes []byte
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return domain.OpenAIExtractionResult{}, &OpenAIClientError{
					Code:    domain.ExtractionErrTimeout,
					Message: "OpenAI request timed out.",
				}
			case <-time.After(c.retryDelay):
			}
		}

		reqCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
		if err != nil {
			cancel()
			return domain.OpenAIExtractionResult{}, fmt.Errorf("build openai request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			cancel()
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
				lastErr = &OpenAIClientError{
					Code:    domain.ExtractionErrTimeout,
					Message: "OpenAI request timed out.",
				}
			} else {
				lastErr = &OpenAIClientError{
					Code:    domain.ExtractionErrAIUnavailable,
					Message: "OpenAI service is unavailable.",
				}
			}
			continue
		}

		respBytes, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = &OpenAIClientError{
				Code:    domain.ExtractionErrAIUnavailable,
				Message: "Failed to read OpenAI response.",
			}
			continue
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = &OpenAIClientError{
				Code:    domain.ExtractionErrAIUnavailable,
				Message: fmt.Sprintf("OpenAI returned status %d.", resp.StatusCode),
			}
			continue
		}

		if resp.StatusCode != http.StatusOK {
			return domain.OpenAIExtractionResult{}, &OpenAIClientError{
				Code:    domain.ExtractionErrAIUnavailable,
				Message: fmt.Sprintf("OpenAI returned unexpected status %d.", resp.StatusCode),
			}
		}

		return c.parseResponse(respBytes)
	}

	if lastErr != nil {
		return domain.OpenAIExtractionResult{}, lastErr
	}
	_ = respBytes
	return domain.OpenAIExtractionResult{}, &OpenAIClientError{
		Code:    domain.ExtractionErrAIUnavailable,
		Message: "OpenAI service is unavailable.",
	}
}

type openAIChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

func (c *openAIHTTPClient) parseResponse(raw []byte) (domain.OpenAIExtractionResult, error) {
	var chatResp openAIChatResponse
	if err := json.Unmarshal(raw, &chatResp); err != nil {
		return domain.OpenAIExtractionResult{}, &OpenAIClientError{
			Code:    domain.ExtractionErrAIInvalidOutput,
			Message: "Failed to decode OpenAI response.",
		}
	}

	c.logger.Info("openai budget extraction usage",
		slog.String("model", c.model),
		slog.Int("prompt_tokens", chatResp.Usage.PromptTokens),
		slog.Int("completion_tokens", chatResp.Usage.CompletionTokens),
		slog.Int("total_tokens", chatResp.Usage.TotalTokens),
	)

	if len(chatResp.Choices) == 0 || chatResp.Choices[0].Message.Content == "" {
		return domain.OpenAIExtractionResult{}, &OpenAIClientError{
			Code:    domain.ExtractionErrAIInvalidOutput,
			Message: "OpenAI returned an empty response.",
		}
	}

	var result domain.OpenAIExtractionResult
	if err := json.Unmarshal([]byte(chatResp.Choices[0].Message.Content), &result); err != nil {
		return domain.OpenAIExtractionResult{}, &OpenAIClientError{
			Code:    domain.ExtractionErrAIInvalidOutput,
			Message: "OpenAI output did not match expected JSON schema.",
		}
	}

	for _, line := range result.Lines {
		if line.BudgetAmount < 0 {
			return domain.OpenAIExtractionResult{}, &OpenAIClientError{
				Code:    domain.ExtractionErrAIInvalidOutput,
				Message: "OpenAI returned a negative budget amount.",
			}
		}
	}
	if result.DocumentTotal != nil && *result.DocumentTotal < 0 {
		return domain.OpenAIExtractionResult{}, &OpenAIClientError{
			Code:    domain.ExtractionErrAIInvalidOutput,
			Message: "OpenAI returned a negative document total.",
		}
	}

	return result, nil
}
