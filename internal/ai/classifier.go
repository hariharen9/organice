package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/detect"
)

// ClassifyRequest describes a file handed to the AI classifier.
type ClassifyRequest struct {
	Path      string
	Name      string
	Size      int64
	SHA256    string
	MIMEHint  string
	LabelHint string
}

// ClassifyResult is the validated result returned by AIClassifier.
type ClassifyResult struct {
	Category   string
	Confidence float64
	Reason     string
	Model      string
	Cached     bool
}

type classifyResponse struct {
	Category   string  `json:"category"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason,omitempty"`
}

var secretLineRe = regexp.MustCompile(`(?i)\b(api[_-]?key|secret|token|password|passwd|bearer|private[_-]?key)\s*[:=]\s*\S+`)

// AIClassifier classifies ambiguous files using a local Ollama LLM with
// content-hash caching, concurrency limiting, and secret redaction.
type AIClassifier struct {
	client          *Client
	categories      []string
	canonMap        map[string]string // lowercase -> canonical name
	cache           *Cache
	redactSensitive bool
	maxPreviewBytes int
	semaphore       chan struct{}

	mu        sync.RWMutex
	memCache  map[string]ClassifyResult
	active    atomic.Int64
	calls     atomic.Int64
	cacheHits atomic.Int64
	onStart   func(filename string)
}

// ClassifierOption configures an AIClassifier.
type ClassifierOption func(*AIClassifier)

// WithCache attaches a persistent JSON cache.
func WithCache(c *Cache) ClassifierOption {
	return func(ac *AIClassifier) { ac.cache = c }
}

// WithRedactSensitive toggles skipping/redacting sensitive file contents.
func WithRedactSensitive(redact bool) ClassifierOption {
	return func(ac *AIClassifier) { ac.redactSensitive = redact }
}

// WithMaxPreviewBytes limits how many bytes of text preview are sent to the model.
func WithMaxPreviewBytes(n int) ClassifierOption {
	return func(ac *AIClassifier) { ac.maxPreviewBytes = n }
}

// WithMaxConcurrent sets max parallel Ollama requests.
func WithMaxConcurrent(n int) ClassifierOption {
	return func(ac *AIClassifier) {
		if n < 1 {
			n = 1
		}
		ac.semaphore = make(chan struct{}, n)
	}
}

// WithOnStart registers a callback invoked right before querying the LLM for a file.
func WithOnStart(fn func(filename string)) ClassifierOption {
	return func(ac *AIClassifier) { ac.onStart = fn }
}

// NewAIClassifier creates a new AI classifier.
func NewAIClassifier(client *Client, categories []string, opts ...ClassifierOption) *AIClassifier {
	sorted := append([]string(nil), categories...)
	sort.Strings(sorted)

	canon := make(map[string]string, len(sorted)+1)
	for _, c := range sorted {
		canon[strings.ToLower(c)] = c
	}
	canon["other"] = "Other"

	ac := &AIClassifier{
		client:          client,
		categories:      sorted,
		canonMap:        canon,
		redactSensitive: true,
		maxPreviewBytes: 1024,
		semaphore:       make(chan struct{}, 4),
		memCache:        make(map[string]ClassifyResult),
	}
	for _, opt := range opts {
		opt(ac)
	}
	return ac
}

// ActiveCount returns the number of in-flight Ollama requests.
func (c *AIClassifier) ActiveCount() int { return int(c.active.Load()) }

// CallsMade returns the total number of live Ollama requests made.
func (c *AIClassifier) CallsMade() int { return int(c.calls.Load()) }

// CacheHits returns how many classifications were served from cache.
func (c *AIClassifier) CacheHits() int { return int(c.cacheHits.Load()) }

// SaveCache persists the persistent cache if dirty.
func (c *AIClassifier) SaveCache() error {
	if c.cache == nil {
		return nil
	}
	return c.cache.Save()
}

// Classify analyzes a file using cache first, then the local Ollama model.
func (c *AIClassifier) Classify(ctx context.Context, req ClassifyRequest) (ClassifyResult, error) {
	model := c.client.Model()

	// 1. In-memory path cache.
	c.mu.RLock()
	if cached, ok := c.memCache[req.Path]; ok {
		c.mu.RUnlock()
		c.cacheHits.Add(1)
		return cached, nil
	}
	c.mu.RUnlock()

	// 2. Persistent content-hash cache (compute a quick prefix hash if SHA-256 not provided).
	hashKey := req.SHA256
	if hashKey == "" && c.cache != nil {
		hashKey = quickContentKey(req.Path, req.Name, req.Size)
	}
	if c.cache != nil && hashKey != "" {
		if ce, ok := c.cache.Get(hashKey, model); ok {
			if canon, valid := c.canonMap[strings.ToLower(ce.Category)]; valid {
				res := ClassifyResult{
					Category:   canon,
					Confidence: ce.Confidence,
					Reason:     ce.Reason,
					Model:      model,
					Cached:     true,
				}
				c.storeMem(req.Path, res)
				c.cacheHits.Add(1)
				return res, nil
			}
		}
	}

	// 3. Concurrency semaphore.
	select {
	case c.semaphore <- struct{}{}:
		defer func() { <-c.semaphore }()
	case <-ctx.Done():
		return ClassifyResult{}, ctx.Err()
	}

	c.active.Add(1)
	defer c.active.Add(-1)
	c.calls.Add(1)
	if c.onStart != nil {
		c.onStart(req.Name)
	}

	// 4. Safe preview read (skips binary & sensitive files).
	preview := ""
	redactedNote := ""
	if c.redactSensitive && config.IsSensitive(req.Name) {
		redactedNote = "(content omitted: sensitive filename)"
	} else if c.maxPreviewBytes > 0 {
		preview = readContentPreview(req.Path, c.maxPreviewBytes, c.redactSensitive)
	}

	sysPrompt := c.buildSystemPrompt()
	userPrompt := buildUserPrompt(req, preview, redactedNote)

	raw, err := c.client.Chat(ctx, sysPrompt, userPrompt)
	if err != nil {
		return ClassifyResult{}, fmt.Errorf("AI classification failed: %w", err)
	}

	parsed, err := parseClassifyResponse(raw)
	if err != nil {
		return ClassifyResult{}, err
	}

	canon, ok := c.canonMap[strings.ToLower(strings.TrimSpace(parsed.Category))]
	if !ok {
		return ClassifyResult{
			Category:   "Other",
			Confidence: 0.2,
			Reason:     fmt.Sprintf("AI (%s) suggested unknown category %q", model, parsed.Category),
			Model:      model,
		}, nil
	}

	reason := strings.TrimSpace(parsed.Reason)
	if reason == "" {
		reason = fmt.Sprintf("classified by %s", model)
	}

	res := ClassifyResult{
		Category:   canon,
		Confidence: parsed.Confidence,
		Reason:     reason,
		Model:      model,
	}

	c.storeMem(req.Path, res)
	if c.cache != nil && hashKey != "" {
		c.cache.Set(hashKey, model, CacheEntry{
			Category:   res.Category,
			Confidence: res.Confidence,
			Reason:     res.Reason,
		})
	}

	return res, nil
}

func (c *AIClassifier) storeMem(path string, res ClassifyResult) {
	c.mu.Lock()
	c.memCache[path] = res
	c.mu.Unlock()
}

func (c *AIClassifier) buildSystemPrompt() string {
	var b strings.Builder
	b.WriteString("You are a precise file classification assistant.\n")
	b.WriteString("Pick the single best category from this list:\n")
	for _, cat := range c.categories {
		b.WriteString("- ")
		b.WriteString(cat)
		b.WriteByte('\n')
	}
	b.WriteString("- Other\n\n")
	b.WriteString(`Respond ONLY with valid JSON:
{"category": "ExactCategoryName", "confidence": 0.85, "reason": "short 4-10 word explanation"}

Rules:
- category MUST match one of the listed names exactly.
- confidence MUST be a number between 0.0 and 1.0.
- Use "Other" with confidence <= 0.3 if unsure.`)
	return b.String()
}

func buildUserPrompt(req ClassifyRequest, preview, redactedNote string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Filename: %s\nSize: %d bytes\n", req.Name, req.Size)
	if req.MIMEHint != "" {
		fmt.Fprintf(&b, "Detected MIME: %s (%s)\n", req.MIMEHint, req.LabelHint)
	}
	if redactedNote != "" {
		b.WriteString(redactedNote + "\n")
	} else if preview != "" {
		b.WriteString("Content preview:\n")
		b.WriteString(preview)
		b.WriteByte('\n')
	}
	return b.String()
}

func parseClassifyResponse(response string) (classifyResponse, error) {
	response = strings.TrimSpace(response)

	// Strip markdown fences if present.
	if strings.HasPrefix(response, "```") {
		lines := strings.Split(response, "\n")
		var filtered []string
		for _, l := range lines {
			if !strings.HasPrefix(strings.TrimSpace(l), "```") {
				filtered = append(filtered, l)
			}
		}
		response = strings.TrimSpace(strings.Join(filtered, "\n"))
	}

	var result classifyResponse
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		// Fallback: extract first {...} JSON object.
		start := strings.IndexByte(response, '{')
		end := strings.LastIndexByte(response, '}')
		if start >= 0 && end > start {
			if err2 := json.Unmarshal([]byte(response[start:end+1]), &result); err2 != nil {
				return classifyResponse{}, fmt.Errorf("parsing AI response: %w (raw: %.120s)", err, response)
			}
		} else {
			return classifyResponse{}, fmt.Errorf("parsing AI response: %w (raw: %.120s)", err, response)
		}
	}

	if result.Category == "" {
		return classifyResponse{Category: "Other", Confidence: 0.25, Reason: "empty AI response"}, nil
	}
	if result.Confidence < 0 {
		result.Confidence = 0
	}
	if result.Confidence > 1 {
		result.Confidence = 1
	}
	if result.Confidence == 0 {
		result.Confidence = 0.5
	}
	return result, nil
}

func readContentPreview(path string, maxBytes int, redact bool) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	buf := make([]byte, maxBytes)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return ""
	}
	if n == 0 {
		return ""
	}
	buf = buf[:n]

	if detect.IsLikelyBinary(buf) {
		return ""
	}

	text := strings.ToValidUTF8(string(buf), "")
	if redact {
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			if secretLineRe.MatchString(line) {
				lines[i] = "[REDACTED SECRET LINE]"
			}
		}
		text = strings.Join(lines, "\n")
	}
	return text
}

func quickContentKey(path, name string, size int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s|%d|", name, size)
	_, _ = io.CopyN(h, f, 8192)
	return "q:" + hex.EncodeToString(h.Sum(nil))
}
