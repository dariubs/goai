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
	register("ollama", newOllamaProvider)
}

// ollamaProvider implements Provider for Ollama models
type ollamaProvider struct {
	host    string
	modelID string
}

// newOllamaProvider creates a new Ollama provider
func newOllamaProvider(model string, opts Options) (Provider, error) {
	host := opts.Endpoint
	if host == "" {
		// Try to use APIKey as host (for backward compatibility)
		host = opts.APIKey
	}
	if host == "" {
		host = "http://localhost:11434"
	}
	
	return &ollamaProvider{
		host:    host,
		modelID: model,
	}, nil
}

// chat sends a prompt to Ollama and returns the response
func (p *ollamaProvider) chat(ctx context.Context, prompt string, opts Options) (*Response, error) {
	start := time.Now()
	
	endpoint := fmt.Sprintf("%s/api/generate", p.host)
	
	requestBody := map[string]interface{}{
		"model":  p.modelID,
		"prompt": prompt,
		"stream": false,
		"options": map[string]interface{}{
			"temperature": opts.Temperature,
			"num_predict": opts.MaxTokens,
		},
	}
	
	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return nil, &Error{
			Provider: "ollama",
			Message:  fmt.Sprintf("failed to marshal request: %v", err),
			Err:      err,
		}
	}
	
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, &Error{
			Provider: "ollama",
			Message:  fmt.Sprintf("failed to create request: %v", err),
			Err:      err,
		}
	}
	
	req.Header.Set("Content-Type", "application/json")
	
	client := &http.Client{Timeout: opts.Timeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, &Error{
			Provider: "ollama",
			Message:  fmt.Sprintf("request failed: %v", err),
			Err:      err,
		}
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &Error{
			Provider: "ollama",
			Message:  fmt.Sprintf("failed to read response: %v", err),
			Err:      err,
		}
	}
	
	if resp.StatusCode != http.StatusOK {
		return nil, &Error{
			Provider:   "ollama",
			StatusCode: resp.StatusCode,
			Message:    string(body),
		}
	}
	
	var apiResponse struct {
		Response       string `json:"response"`
		TotalDuration  int64  `json:"total_duration"`
		PromptEvalCount int   `json:"prompt_eval_count"`
		EvalCount      int    `json:"eval_count"`
	}
	
	if err := json.Unmarshal(body, &apiResponse); err != nil {
		return nil, &Error{
			Provider: "ollama",
			Message:  fmt.Sprintf("failed to parse response: %v", err),
			Err:      err,
		}
	}
	
	if apiResponse.Response == "" {
		return nil, &Error{
			Provider: "ollama",
			Message:  "no response from Ollama",
			Err:      ErrNoResponse,
		}
	}
	
	return &Response{
		Content:    apiResponse.Response,
		TokensUsed: apiResponse.PromptEvalCount + apiResponse.EvalCount,
		LatencyMs:  time.Since(start).Milliseconds(),
		Model:      p.modelID,
		Provider:   "ollama",
		Metadata:   map[string]interface{}{"model": p.modelID, "host": p.host},
	}, nil
}

// name returns the provider name
func (p *ollamaProvider) name() string {
	return "ollama"
}

// model returns the model identifier
func (p *ollamaProvider) model() string {
	return p.modelID
}

