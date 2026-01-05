package goai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

func init() {
	register("openai", newOpenAIProvider)
}

// openAIProvider implements Provider for OpenAI models
type openAIProvider struct {
	apiKey      string
	modelID     string
	apiEndpoint string
}

// newOpenAIProvider creates a new OpenAI provider
func newOpenAIProvider(model string, opts Options) (Provider, error) {
	if opts.APIKey == "" {
		return nil, fmt.Errorf("%w: openai", ErrNoAPIKey)
	}
	
	endpoint := opts.Endpoint
	if endpoint == "" {
		endpoint = "https://api.openai.com/v1/chat/completions"
	}
	
	return &openAIProvider{
		apiKey:      opts.APIKey,
		modelID:     model,
		apiEndpoint: endpoint,
	}, nil
}

// chat sends a prompt to OpenAI and returns the response
func (p *openAIProvider) chat(ctx context.Context, prompt string, opts Options) (*Response, error) {
	start := time.Now()
	
	requestBody := map[string]interface{}{
		"model": p.modelID,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"max_tokens":  opts.MaxTokens,
		"temperature": opts.Temperature,
	}
	
	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return nil, &Error{
			Provider: "openai",
			Message:  fmt.Sprintf("failed to marshal request: %v", err),
			Err:      err,
		}
	}
	
	req, err := http.NewRequestWithContext(ctx, "POST", p.apiEndpoint, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, &Error{
			Provider: "openai",
			Message:  fmt.Sprintf("failed to create request: %v", err),
			Err:      err,
		}
	}
	
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")
	
	client := &http.Client{Timeout: opts.Timeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, &Error{
			Provider: "openai",
			Message:  fmt.Sprintf("request failed: %v", err),
			Err:      err,
		}
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &Error{
			Provider: "openai",
			Message:  fmt.Sprintf("failed to read response: %v", err),
			Err:      err,
		}
	}
	
	if resp.StatusCode != http.StatusOK {
		return nil, &Error{
			Provider:   "openai",
			StatusCode: resp.StatusCode,
			Message:    string(body),
		}
	}
	
	var apiResponse struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			TotalTokens int `json:"total_tokens"`
		} `json:"usage"`
	}
	
	if err := json.Unmarshal(body, &apiResponse); err != nil {
		return nil, &Error{
			Provider: "openai",
			Message:  fmt.Sprintf("failed to parse response: %v", err),
			Err:      err,
		}
	}
	
	if len(apiResponse.Choices) == 0 {
		return nil, &Error{
			Provider: "openai",
			Message:  "no response from OpenAI",
			Err:      ErrNoResponse,
		}
	}
	
	return &Response{
		Content:    apiResponse.Choices[0].Message.Content,
		TokensUsed: apiResponse.Usage.TotalTokens,
		LatencyMs:  time.Since(start).Milliseconds(),
		Model:      p.modelID,
		Provider:   "openai",
		Metadata:   map[string]interface{}{"model": p.modelID},
	}, nil
}

// name returns the provider name
func (p *openAIProvider) name() string {
	return "openai"
}

// model returns the model identifier
func (p *openAIProvider) model() string {
	return p.modelID
}

