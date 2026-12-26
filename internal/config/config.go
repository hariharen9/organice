package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level resolved application configuration.
type Config struct {
	Categories      map[string]CategoryRule `yaml:"categories"`
	Rules           []Rule                  `yaml:"rules,omitempty"`
	Ignore          []string                `yaml:"ignore"`
	Include         []string                `yaml:"include,omitempty"`
	Exclude         []string                `yaml:"exclude,omitempty"`
	ReplaceDefaults bool                    `yaml:"replace_defaults,omitempty"`
	AI              AIConfig                `yaml:"ai"`
	Engine          EngineConfig            `yaml:"engine"`

	// SourcePath records the config file that was loaded (empty if defaults only).
	SourcePath string `yaml:"-"`
}

// AIConfig holds settings for optional local LLM classification via Ollama.
type AIConfig struct {
	Enabled         bool          `yaml:"enabled"`
	Model           string        `yaml:"model"`
	Endpoint        string        `yaml:"endpoint"`
	Timeout         time.Duration `yaml:"timeout"`
	MinConfidence   float64       `yaml:"min_confidence"`
	CacheEnabled    bool          `yaml:"cache_enabled"`
	RedactSensitive bool          `yaml:"redact_sensitive"`
	MaxPreviewBytes int           `yaml:"max_preview_bytes"`
	MaxConcurrent   int           `yaml:"max_concurrent"`
}

// EngineConfig holds settings for the scanning, planning, and execution engine.
type EngineConfig struct {
	Workers       int    `yaml:"workers"`
	DedupMode     string `yaml:"dedup"`      // "move" | "symlink" | "skip"
	DedupExisting bool   `yaml:"dedup_existing"`
	Verify        bool   `yaml:"verify"`
	DryRun        bool   `yaml:"dry_run"`
	MoveMode      bool   `yaml:"move"`
	Recursive     bool   `yaml:"recursive"`
	IncludeHidden bool   `yaml:"include_hidden"`
	Template      string `yaml:"template"` // e.g. "" or "{category}/{year}/{month}"
}

// Default returns a Config populated with safe, sensible defaults.
func Default() *Config {
	return &Config{
		Categories: cloneCategories(DefaultCategories),
		Ignore:     append([]string(nil), DefaultIgnorePatterns...),
		AI: AIConfig{
			Enabled:         true,
			Model:           "llama3.2",
			Endpoint:        "http://localhost:11434",
			Timeout:         15 * time.Second,
			MinConfidence:   0.55,
			CacheEnabled:    true,
			RedactSensitive: true,
			MaxPreviewBytes: 1024,
			MaxConcurrent:   4,
		},
		Engine: EngineConfig{
			Workers:       runtime.NumCPU(),
			DedupMode:     "move",
			DedupExisting: false,
			Verify:        true,
			DryRun:        false,
			MoveMode:      false,
			Recursive:     false,
			IncludeHidden: false,
			Template:      "",
		},
	}
}

// userConfig uses pointer fields so omitted keys never overwrite defaults.
type userConfig struct {
	Categories      map[string]CategoryRule `yaml:"categories"`
	Rules           []Rule                  `yaml:"rules"`
	Ignore          []string                `yaml:"ignore"`
	Include         []string                `yaml:"include"`
	Exclude         []string                `yaml:"exclude"`
	ReplaceDefaults *bool                   `yaml:"replace_defaults"`
	AI              *userAIConfig           `yaml:"ai"`
	Engine          *userEngineConfig       `yaml:"engine"`
}

type userAIConfig struct {
	Enabled         *bool          `yaml:"enabled"`
	Model           *string        `yaml:"model"`
	Endpoint        *string        `yaml:"endpoint"`
	Timeout         *time.Duration `yaml:"timeout"`
	MinConfidence   *float64       `yaml:"min_confidence"`
	CacheEnabled    *bool          `yaml:"cache_enabled"`
	RedactSensitive *bool          `yaml:"redact_sensitive"`
	MaxPreviewBytes *int           `yaml:"max_preview_bytes"`
	MaxConcurrent   *int           `yaml:"max_concurrent"`
}

type userEngineConfig struct {
	Workers       *int    `yaml:"workers"`
	DedupMode     *string `yaml:"dedup"`
	DedupExisting *bool   `yaml:"dedup_existing"`
	Verify        *bool   `yaml:"verify"`
	DryRun        *bool   `yaml:"dry_run"`
	MoveMode      *bool   `yaml:"move"`
	Recursive     *bool   `yaml:"recursive"`
	IncludeHidden *bool   `yaml:"include_hidden"`
	Template      *string `yaml:"template"`
}

// Load reads configuration from YAML and merges it with defaults.
// Search order: explicitPath > CWD/.organice.yaml > ~/.config/organice/config.yaml.
func Load(explicitPath string) (*Config, error) {
	cfg := Default()

	path, err := FindConfigFile(explicitPath)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config %s: %w", path, err)
	}

	var uc userConfig
	if err := yaml.Unmarshal(data, &uc); err != nil {
		return nil, fmt.Errorf("parsing config %s: %w", path, err)
	}

	cfg.SourcePath = path

	if uc.ReplaceDefaults != nil && *uc.ReplaceDefaults {
		cfg.ReplaceDefaults = true
		cfg.Categories = make(map[string]CategoryRule)
	}

	if len(uc.Categories) > 0 {
		for name, rule := range uc.Categories {
			cfg.Categories[name] = rule
		}
	}
	if len(uc.Rules) > 0 {
		cfg.Rules = uc.Rules
	}
	if uc.Ignore != nil {
		cfg.Ignore = uc.Ignore
	}
	if uc.Include != nil {
		cfg.Include = uc.Include
	}
	if uc.Exclude != nil {
		cfg.Exclude = uc.Exclude
	}

	if uc.AI != nil {
		if uc.AI.Enabled != nil {
			cfg.AI.Enabled = *uc.AI.Enabled
		}
		if uc.AI.Model != nil && *uc.AI.Model != "" {
			cfg.AI.Model = *uc.AI.Model
		}
		if uc.AI.Endpoint != nil && *uc.AI.Endpoint != "" {
			cfg.AI.Endpoint = strings.TrimRight(*uc.AI.Endpoint, "/")
		}
		if uc.AI.Timeout != nil {
			cfg.AI.Timeout = *uc.AI.Timeout
		}
		if uc.AI.MinConfidence != nil {
			cfg.AI.MinConfidence = *uc.AI.MinConfidence
		}
		if uc.AI.CacheEnabled != nil {
			cfg.AI.CacheEnabled = *uc.AI.CacheEnabled
		}
		if uc.AI.RedactSensitive != nil {
			cfg.AI.RedactSensitive = *uc.AI.RedactSensitive
		}
		if uc.AI.MaxPreviewBytes != nil {
			cfg.AI.MaxPreviewBytes = *uc.AI.MaxPreviewBytes
		}
		if uc.AI.MaxConcurrent != nil {
			cfg.AI.MaxConcurrent = *uc.AI.MaxConcurrent
		}
	}

	if uc.Engine != nil {
		if uc.Engine.Workers != nil {
			cfg.Engine.Workers = *uc.Engine.Workers
		}
		if uc.Engine.DedupMode != nil && *uc.Engine.DedupMode != "" {
			cfg.Engine.DedupMode = strings.ToLower(strings.TrimSpace(*uc.Engine.DedupMode))
		}
		if uc.Engine.DedupExisting != nil {
			cfg.Engine.DedupExisting = *uc.Engine.DedupExisting
		}
		if uc.Engine.Verify != nil {
			cfg.Engine.Verify = *uc.Engine.Verify
		}
		if uc.Engine.DryRun != nil {
			cfg.Engine.DryRun = *uc.Engine.DryRun
		}
		if uc.Engine.MoveMode != nil {
			cfg.Engine.MoveMode = *uc.Engine.MoveMode
		}
		if uc.Engine.Recursive != nil {
			cfg.Engine.Recursive = *uc.Engine.Recursive
		}
		if uc.Engine.IncludeHidden != nil {
			cfg.Engine.IncludeHidden = *uc.Engine.IncludeHidden
		}
		if uc.Engine.Template != nil {
			cfg.Engine.Template = strings.TrimSpace(*uc.Engine.Template)
		}
	}

	if cfg.Engine.Workers == 0 {
		cfg.Engine.Workers = runtime.NumCPU()
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}

	return cfg, nil
}

// Validate checks configuration values and returns descriptive errors on misconfiguration.
func (c *Config) Validate() error {
	switch c.Engine.DedupMode {
	case "move", "symlink", "skip":
	default:
		return fmt.Errorf("engine.dedup must be 'move', 'symlink', or 'skip' (got %q)", c.Engine.DedupMode)
	}

	if c.Engine.Workers < 0 {
		return fmt.Errorf("engine.workers must be >= 0 (got %d)", c.Engine.Workers)
	}

	if c.Engine.Template != "" {
		allowed := map[string]bool{
			"{category}": true,
			"{year}":     true,
			"{month}":    true,
			"{day}":      true,
			"{ext}":      true,
		}
		tokenRe := regexp.MustCompile(`\{[^}]+\}`)
		for _, tok := range tokenRe.FindAllString(c.Engine.Template, -1) {
			if !allowed[tok] {
				return fmt.Errorf("unknown token %s in engine.template (allowed: {category}, {year}, {month}, {day}, {ext})", tok)
			}
		}
		if strings.Contains(c.Engine.Template, "..") {
			return fmt.Errorf("engine.template must not contain '..'")
		}
	}

	if c.AI.Endpoint != "" {
		u, err := url.Parse(c.AI.Endpoint)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("ai.endpoint must be a valid http/https URL (got %q)", c.AI.Endpoint)
		}
	}

	if c.AI.Timeout <= 0 {
		return fmt.Errorf("ai.timeout must be positive (got %s)", c.AI.Timeout)
	}

	if c.AI.MinConfidence < 0 || c.AI.MinConfidence > 1 {
		return fmt.Errorf("ai.min_confidence must be between 0.0 and 1.0 (got %v)", c.AI.MinConfidence)
	}

	if c.AI.MaxPreviewBytes < 0 || c.AI.MaxPreviewBytes > 64*1024 {
		return fmt.Errorf("ai.max_preview_bytes must be between 0 and 65536 (got %d)", c.AI.MaxPreviewBytes)
	}

	if c.AI.MaxConcurrent < 1 {
		return fmt.Errorf("ai.max_concurrent must be >= 1 (got %d)", c.AI.MaxConcurrent)
	}

	for _, p := range c.Ignore {
		if _, err := filepath.Match(p, "test"); err != nil {
			return fmt.Errorf("invalid ignore glob %q: %w", p, err)
		}
	}
	for _, p := range c.Include {
		if _, err := filepath.Match(p, "test"); err != nil {
			return fmt.Errorf("invalid include glob %q: %w", p, err)
		}
	}
	for _, p := range c.Exclude {
		if _, err := filepath.Match(p, "test"); err != nil {
			return fmt.Errorf("invalid exclude glob %q: %w", p, err)
		}
	}

	for name, rule := range c.Categories {
		for _, g := range rule.Globs {
			if _, err := filepath.Match(g, "test"); err != nil {
				return fmt.Errorf("category %q invalid glob %q: %w", name, g, err)
			}
		}
		for _, r := range rule.Regex {
			if _, err := regexp.Compile(r); err != nil {
				return fmt.Errorf("category %q invalid regex %q: %w", name, r, err)
			}
		}
	}

	for i, rule := range c.Rules {
		if rule.Category == "" {
			return fmt.Errorf("rules[%d] (%q) is missing category", i, rule.Name)
		}
		for _, g := range rule.Globs {
			if _, err := filepath.Match(g, "test"); err != nil {
				return fmt.Errorf("rules[%d] (%q) invalid glob %q: %w", i, rule.Name, g, err)
			}
		}
		for _, r := range rule.Regex {
			if _, err := regexp.Compile(r); err != nil {
				return fmt.Errorf("rules[%d] (%q) invalid regex %q: %w", i, rule.Name, r, err)
			}
		}
	}

	return nil
}

// FindConfigFile returns the path to the config file, searching in order:
// explicit > CWD/.organice.yaml > ~/.config/organice/config.yaml.
func FindConfigFile(explicit string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			if os.IsNotExist(err) {
				return "", fmt.Errorf("config file not found: %s", explicit)
			}
			return "", fmt.Errorf("accessing config file %s: %w", explicit, err)
		}
		return explicit, nil
	}

	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		p := filepath.Join(cwd, ".organice.yaml")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	if home, err := os.UserHomeDir(); err == nil && home != "" {
		p := filepath.Join(home, ".config", "organice", "config.yaml")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	return "", nil
}

// CategoryNames returns a deterministically sorted list of all category names.
func (c *Config) CategoryNames() []string {
	names := make([]string, 0, len(c.Categories))
	for name := range c.Categories {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// IsIgnored checks if a filename matches any ignore or exclude pattern.
func (c *Config) IsIgnored(name string) bool {
	if matchAny(c.Ignore, name) {
		return true
	}
	if matchAny(c.Exclude, name) {
		return true
	}
	return false
}

// MatchesInclude returns true if no include patterns are set or if name matches one.
func (c *Config) MatchesInclude(name string) bool {
	if len(c.Include) == 0 {
		return true
	}
	return matchAny(c.Include, name)
}

// IsSensitive checks whether a filename looks like it may contain secrets or credentials.
func IsSensitive(name string) bool {
	lower := strings.ToLower(name)
	for _, pat := range DefaultSensitivePatterns {
		if lower == strings.ToLower(pat) {
			return true
		}
		if matched, _ := filepath.Match(strings.ToLower(pat), lower); matched {
			return true
		}
		if strings.HasPrefix(pat, "*") && strings.HasSuffix(pat, "*") {
			sub := strings.Trim(strings.ToLower(pat), "*")
			if sub != "" && strings.Contains(lower, sub) {
				return true
			}
		}
	}
	return false
}

// DefaultYAML returns a documented YAML representation of the default config.
func DefaultYAML() string {
	return `# Organice Configuration
# Place as .organice.yaml in a project/target folder,
# or at ~/.config/organice/config.yaml for global defaults.
#
# Categories defined here MERGE with built-in defaults unless replace_defaults: true.

replace_defaults: false

# Optional high-priority rules evaluated before extension/magic/heuristic matching:
# rules:
#   - name: "Tax Documents"
#     category: "Finance & Tax"
#     globs: ["*tax*", "*invoice*", "*w2*"]
#     extensions: [".pdf"]
#   - name: "Large Videos"
#     category: "Archive Videos"
#     extensions: [".mp4", ".mkv"]
#     min_size: 104857600   # 100 MiB

categories: {}
  # "Design Assets":
  #   extensions: [.fig, .sketch, .psd, .ai, .xd]
  #   globs: ["wireframe_*", "mockup_*"]

ignore:
  - ".DS_Store"
  - "Thumbs.db"
  - "desktop.ini"
  - ".localized"
  - ".git"
  - ".svn"
  - ".hg"
  - "node_modules"
  - "__pycache__"
  - ".venv"
  - "venv"
  - ".vscode"
  - ".idea"
  - ".organice"

ai:
  enabled: true
  model: "llama3.2"
  endpoint: "http://localhost:11434"
  timeout: 15s
  min_confidence: 0.55
  cache_enabled: true
  redact_sensitive: true
  max_preview_bytes: 1024
  max_concurrent: 4

engine:
  workers: 0               # 0 = auto (CPU core count)
  dedup: "move"            # "move" | "symlink" | "skip"
  dedup_existing: false    # true = also compare against existing files in output dir
  verify: true             # SHA-256 verification (copy) / size check (move)
  dry_run: false
  move: false              # false = copy (safe), true = move
  recursive: false
  include_hidden: false    # true = include dotfiles (still respects ignore list)
  template: ""             # e.g. "{category}/{year}/{month}" for date-organized folders
`
}

// MarshalYAMLString returns the effective config rendered as YAML.
func (c *Config) MarshalYAMLString() (string, error) {
	data, err := yaml.Marshal(c)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func matchAny(patterns []string, name string) bool {
	lower := strings.ToLower(name)
	for _, pattern := range patterns {
		if name == pattern || lower == strings.ToLower(pattern) {
			return true
		}
		if matched, _ := filepath.Match(pattern, name); matched {
			return true
		}
		if matched, _ := filepath.Match(strings.ToLower(pattern), lower); matched {
			return true
		}
	}
	return false
}

func cloneCategories(src map[string]CategoryRule) map[string]CategoryRule {
	dst := make(map[string]CategoryRule, len(src))
	for k, v := range src {
		rule := CategoryRule{Priority: v.Priority}
		if len(v.Extensions) > 0 {
			rule.Extensions = append([]string(nil), v.Extensions...)
		}
		if len(v.Patterns) > 0 {
			rule.Patterns = append([]string(nil), v.Patterns...)
		}
		if len(v.Globs) > 0 {
			rule.Globs = append([]string(nil), v.Globs...)
		}
		if len(v.Regex) > 0 {
			rule.Regex = append([]string(nil), v.Regex...)
		}
		dst[k] = rule
	}
	return dst
}
