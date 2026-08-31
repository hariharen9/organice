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

const (
	// maxConcurrentAICalls limits how many requests fly to Ollama at once.
	maxConcurrentAICalls = 4
	// contentPreviewBytes is how many bytes of file content to send for context.
	contentPreviewBytes = 512
)

// AIClassifier implements engine.Classifier using a local LLM via Ollama.
type AIClassifier struct {
	client     *Client
	categories []string

	mu        sync.RWMutex
	cache     map[string]cachedResult // key: file path
	semaphore chan struct{}            // limits concurrent Ollama calls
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
	sem := make(chan struct{}, maxConcurrentAICalls)
	for i := 0; i < maxConcurrentAICalls; i++ {
		sem <- struct{}{}
	}
	return &AIClassifier{
		client:     client,
		categories: categories,
		cache:      make(map[string]cachedResult),
		semaphore:  sem,
	}
}

// Classify determines the category of a file using the local LLM.
func (c *AIClassifier) Classify(ctx context.Context, fi engine.FileInfo) (string, float64, error) {
	// Cache key is the full path to avoid false hits on same-named files in different dirs
	cacheKey := fi.Path

	// Check cache first (read lock)
	c.mu.RLock()
	if cached, ok := c.cache[cacheKey]; ok {
		c.mu.RUnlock()
		return cached.category, cached.confidence, nil
	}
	c.mu.RUnlock()

	// Try heuristics before hitting the LLM (saves latency)
	if cat := classifyByHeuristic(fi.Name); cat != "" {
		c.cacheResult(cacheKey, cat, 0.9)
		return cat, 0.9, nil
	}

	// Acquire semaphore to limit concurrent Ollama calls
	select {
	case <-c.semaphore:
		defer func() { c.semaphore <- struct{}{} }()
	case <-ctx.Done():
		return "", 0, ctx.Err()
	}

	// Read first N bytes of file content for context
	contentPreview := readContentPreview(fi.Path, contentPreviewBytes)

	systemPrompt := c.buildSystemPrompt()
	userPrompt := c.buildUserPrompt(fi.Name, fi.Size, contentPreview)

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

	c.cacheResult(cacheKey, category, confidence)
	return category, confidence, nil
}

func (c *AIClassifier) buildSystemPrompt() string {
	cats := strings.Join(c.categories, "\n- ")
	return fmt.Sprintf(`You are a file classification assistant. Your ONLY job is to categorize files.

Available categories:
- %s

Respond with ONLY valid JSON in exactly this format (no markdown, no explanation):
{"category": "CategoryName", "confidence": 0.85}

Rules:
- category MUST be one of the listed categories (exact match including case and special characters)
- confidence is a float between 0.0 and 1.0
- Use "Other" with low confidence (0.2) if truly unsure`, cats)
}

func (c *AIClassifier) buildUserPrompt(filename string, size int64, contentPreview string) string {
	prompt := fmt.Sprintf("Classify this file:\nFilename: %s\nSize: %d bytes", filename, size)
	if contentPreview != "" {
		prompt += fmt.Sprintf("\nContent preview:\n%s", contentPreview)
	}
	return prompt
}

func (c *AIClassifier) isValidCategory(cat string) bool {
	for _, valid := range c.categories {
		if strings.EqualFold(valid, cat) {
			return true
		}
	}
	return cat == "Other"
}

func (c *AIClassifier) cacheResult(key, category string, confidence float64) {
	c.mu.Lock()
	c.cache[key] = cachedResult{category: category, confidence: confidence}
	c.mu.Unlock()
}

// parseClassifyResponse extracts category and confidence from the LLM JSON response.
func parseClassifyResponse(response string) (string, float64, error) {
	response = strings.TrimSpace(response)

	// Some models wrap output in markdown code blocks — strip them
	if strings.HasPrefix(response, "```") {
		lines := strings.Split(response, "\n")
		var filtered []string
		for _, l := range lines {
			if !strings.HasPrefix(l, "```") {
				filtered = append(filtered, l)
			}
		}
		response = strings.TrimSpace(strings.Join(filtered, "\n"))
	}

	var result classifyResponse
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		return "", 0, fmt.Errorf("parsing AI response: %w (raw: %.100s)", err, response)
	}

	if result.Category == "" {
		return "Other", 0.3, nil
	}

	// Clamp confidence to valid range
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

	// Check for binary content: null bytes or high non-printable byte ratio
	nullCount := 0
	for _, b := range buf {
		if b == 0 {
			nullCount++
		}
	}
	if nullCount > 0 || isLikelyBinary(buf) {
		return "" // Binary file, skip content preview
	}

	return strings.ToValidUTF8(string(buf), "")
}

// isLikelyBinary returns true if more than 30% of bytes are non-printable non-whitespace.
func isLikelyBinary(buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	nonPrint := 0
	for _, b := range buf {
		if b < 0x09 || (b >= 0x0e && b <= 0x1f) || b == 0x7f {
			nonPrint++
		}
	}
	return float64(nonPrint)/float64(len(buf)) > 0.30
}
