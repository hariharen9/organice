package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// HealthStatus describes the result of probing the local Ollama server.
type HealthStatus struct {
	Available  bool
	ModelFound bool
	Endpoint   string
	Model      string
	Models     []string
	Reason     string
}

// Client communicates with the local Ollama REST API.
type Client struct {
	endpoint   string
	model      string
	httpClient *http.Client

	mu     sync.RWMutex
	status HealthStatus
}

// NewClient creates a new Ollama REST client.
func NewClient(endpoint, model string, timeout time.Duration) *Client {
	endpoint = strings.TrimRight(endpoint, "/")
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &Client{
		endpoint: endpoint,
		model:    model,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		status: HealthStatus{
			Endpoint: endpoint,
			Model:    model,
		},
	}
}

// Model returns the configured model name.
func (c *Client) Model() string { return c.model }

// Endpoint returns the configured endpoint URL.
func (c *Client) Endpoint() string { return c.endpoint }

// Status returns the last recorded HealthStatus.
func (c *Client) Status() HealthStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

// IsAvailable returns whether Ollama was reachable and the model is usable.
func (c *Client) IsAvailable() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status.Available && c.status.ModelFound
}

type tagsResponse struct {
	Models []struct {
		Name string `json:"name"`
	} `json:"models"`
}

// CheckHealth probes Ollama's /api/tags endpoint and checks if the target model is pulled.
func (c *Client) CheckHealth(ctx context.Context) bool {
	st := c.Probe(ctx)
	return st.Available && st.ModelFound
}

// Probe checks Ollama availability and returns a detailed HealthStatus.
func (c *Client) Probe(ctx context.Context) HealthStatus {
	st := HealthStatus{
		Endpoint: c.endpoint,
		Model:    c.model,
	}

	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, c.endpoint+"/api/tags", nil)
	if err != nil {
		st.Reason = fmt.Sprintf("invalid endpoint: %v", err)
		c.setStatus(st)
		return st
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		st.Reason = fmt.Sprintf("Ollama unreachable at %s", c.endpoint)
		c.setStatus(st)
		return st
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		st.Reason = fmt.Sprintf("Ollama returned HTTP %d", resp.StatusCode)
		c.setStatus(st)
		return st
	}

	st.Available = true

	var tags tagsResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tags); err != nil {
		// Server responded 200 but body couldn't parse — treat model as optimistically unknown.
		st.ModelFound = true
		st.Reason = "ready"
		c.setStatus(st)
		return st
	}

	modelLower := strings.ToLower(c.model)
	for _, m := range tags.Models {
		st.Models = append(st.Models, m.Name)
		ml := strings.ToLower(m.Name)
		if ml == modelLower || strings.HasPrefix(ml, modelLower+":") || strings.TrimSuffix(ml, ":latest") == modelLower {
			st.ModelFound = true
		}
	}

	if !st.ModelFound {
		st.Reason = fmt.Sprintf("model %q not pulled (run: ollama pull %s)", c.model, c.model)
	} else {
		st.Reason = fmt.Sprintf("%s ready", c.model)
	}

	c.setStatus(st)
	return st
}

func (c *Client) setStatus(st HealthStatus) {
	c.mu.Lock()
	c.status = st
	c.mu.Unlock()
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
	Format   string        `json:"format,omitempty"`
	Options  *chatOptions  `json:"options,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatOptions struct {
	Temperature float64 `json:"temperature"`
	NumPredict  int     `json:"num_predict,omitempty"`
}

type chatResponse struct {
	Message chatMessage `json:"message"`
}

// Chat sends a deterministic JSON chat completion request to Ollama with one transient retry.
func (c *Client) Chat(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if !c.IsAvailable() {
		st := c.Status()
		if st.Reason != "" {
			return "", fmt.Errorf("ollama unavailable: %s", st.Reason)
		}
		return "", fmt.Errorf("ollama not available")
	}

	reqBody := chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Stream: false,
		Format: "json",
		Options: &chatOptions{
			Temperature: 0.0,
			NumPredict:  160,
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshaling request: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/api/chat", bytes.NewReader(jsonData))
		if err != nil {
			return "", fmt.Errorf("creating request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("calling ollama: %w", err)
			continue
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("reading response: %w", readErr)
			continue
		}

		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("ollama returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("ollama returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}

		var chatResp chatResponse
		if err := json.Unmarshal(body, &chatResp); err != nil {
			return "", fmt.Errorf("parsing response: %w", err)
		}
		return chatResp.Message.Content, nil
	}

	return "", lastErr
}
