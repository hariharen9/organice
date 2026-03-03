package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/hariharen9/organice/internal/engine"
)

// AIClassifier implements engine.Classifier using a local LLM via Ollama.
type AIClassifier struct {
	client     *Client
	categories []string

	mu    sync.RWMutex
	cache map[string]cachedResult
}

type cachedResult struct {
	category   string
	confidence float64
}

// classifyResponse is the expected JSON response from the LLM.
type classifyResponse struct {
	Category   string  `json:"category"`
	Confidence float64 `json:"confidence"`
}

// NewAIClassifier creates a new AI-powered file classifier.
func NewAIClassifier(client *Client, categories []string) *AIClassifier {
	return &AIClassifier{
		client:     client,
		categories: categories,
		cache:      make(map[string]cachedResult),
	}
}

// Classify determines the category of a file using the local LLM.
func (c *AIClassifier) Classify(ctx context.Context, fi engine.FileInfo) (string, float64, error) {
	// Check cache first
	c.mu.RLock()
	if cached, ok := c.cache[fi.Name]; ok {
		c.mu.RUnlock()
		return cached.category, cached.confidence, nil
	}
	c.mu.RUnlock()

	// Try heuristics first
	if cat := classifyByHeuristic(fi.Name); cat != "" {
		c.cacheResult(fi.Name, cat, 0.9)
		return cat, 0.9, nil
	}

	// Read first 512 bytes of file content for context
	contentPreview := readContentPreview(fi.Path, 512)

	systemPrompt := c.buildSystemPrompt()
	userPrompt := c.buildUserPrompt(fi.Name, contentPreview)

	response, err := c.client.Chat(ctx, systemPrompt, userPrompt)
	if err != nil {
		return "", 0, fmt.Errorf("AI classification failed: %w", err)
	}

	category, confidence, err := parseClassifyResponse(response)
	if err != nil {
		return "", 0, err
	}

	// Validate category is in our known list
	if !c.isValidCategory(category) {
		return "Other", 0.3, nil
	}

	c.cacheResult(fi.Name, category, confidence)
	return category, confidence, nil
}

func (c *AIClassifier) buildSystemPrompt() string {
	cats := strings.Join(c.categories, ", ")
	return fmt.Sprintf(`You are a file classification assistant. Your job is to categorize files into one of these categories: %s.

Respond ONLY with valid JSON in this exact format:
{"category": "CategoryName", "confidence": 0.85}

Rules:
- category must be EXACTLY one of the provided categories
- confidence must be between 0.0 and 1.0
- If unsure, use "Other" with low confidence
- Do not include any text outside the JSON`, cats)
}

func (c *AIClassifier) buildUserPrompt(filename, contentPreview string) string {
	prompt := fmt.Sprintf("Classify this file:\nFilename: %s", filename)
	if contentPreview != "" {
		prompt += fmt.Sprintf("\nContent preview (first 512 bytes):\n%s", contentPreview)
	}
	return prompt
}

func (c *AIClassifier) isValidCategory(cat string) bool {
	for _, valid := range c.categories {
		if strings.EqualFold(valid, cat) {
			return true
		}
	}
	return false
}

func (c *AIClassifier) cacheResult(name, category string, confidence float64) {
	c.mu.Lock()
	c.cache[name] = cachedResult{category: category, confidence: confidence}
	c.mu.Unlock()
}

// parseClassifyResponse extracts category and confidence from the LLM JSON response.
func parseClassifyResponse(response string) (string, float64, error) {
	response = strings.TrimSpace(response)

	var result classifyResponse
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		return "", 0, fmt.Errorf("parsing AI response: %w (raw: %s)", err, response)
	}

	if result.Category == "" {
		return "Other", 0.3, nil
	}

	if result.Confidence <= 0 || result.Confidence > 1 {
		result.Confidence = 0.5
	}

	return result.Category, result.Confidence, nil
}

// readContentPreview reads the first N bytes of a file as text.
// Returns empty string if file can't be read or appears to be binary.
func readContentPreview(path string, maxBytes int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	buf := make([]byte, maxBytes)
	n, err := io.ReadAtLeast(f, buf, 1)
	if err != nil {
		return ""
	}
	buf = buf[:n]

	// Check for binary content (null bytes)
	for _, b := range buf {
		if b == 0 {
			return "" // Binary file, skip content preview
		}
	}

	return string(buf)
}
