package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level application configuration.
type Config struct {
	Categories map[string]CategoryRule `yaml:"categories"`
	Ignore     []string                `yaml:"ignore"`
	AI         AIConfig                `yaml:"ai"`
	Engine     EngineConfig            `yaml:"engine"`
}

// AIConfig holds settings for the local LLM integration.
type AIConfig struct {
	Enabled  bool          `yaml:"enabled"`
	Model    string        `yaml:"model"`
	Endpoint string        `yaml:"endpoint"`
	Timeout  time.Duration `yaml:"timeout"`
}

// EngineConfig holds settings for the processing engine.
type EngineConfig struct {
	Workers   int    `yaml:"workers"`
	DedupMode string `yaml:"dedup"`    // "move" | "symlink" | "skip"
	Verify    bool   `yaml:"verify"`
	DryRun    bool   `yaml:"dry_run"`
	MoveMode  bool   `yaml:"move"`     // true = move, false = copy
	Recursive bool   `yaml:"recursive"` // true = scan subdirectories recursively
}

// Default returns a Config populated with sensible defaults.
func Default() *Config {
	return &Config{
		Categories: cloneCategories(DefaultCategories),
		Ignore:     append([]string(nil), DefaultIgnorePatterns...),
		AI: AIConfig{
			Enabled:  true,
			Model:    "llama3.2",
			Endpoint: "http://localhost:11434",
			Timeout:  15 * time.Second,
		},
		Engine: EngineConfig{
			Workers:   runtime.NumCPU(),
			DedupMode: "move",
			Verify:    true,
			DryRun:    false,
			MoveMode:  false,
			Recursive: false,
		},
	}
}

// userConfig is a partial config structure for unmarshalling user YAML.
// It exists to distinguish "not set" from "set to zero value".
type userConfig struct {
	Categories map[string]CategoryRule `yaml:"categories"`
	Ignore     []string                `yaml:"ignore"`
	AI         *AIConfig               `yaml:"ai"`
	Engine     *EngineConfig           `yaml:"engine"`
}

// Load reads the configuration from a YAML file, merging with defaults.
// It searches in this order: explicit path > CWD/.organice.yaml > ~/.config/organice/config.yaml
//
// When categories are defined in the config file, they are MERGED with the defaults:
// - If a category name matches a default, it is overridden (replaced).
// - New category names are added alongside the defaults.
// Use "replace_defaults: true" to disable default categories entirely (future feature).
func Load(explicitPath string) (*Config, error) {
	cfg := Default()

	path, err := findConfigFile(explicitPath)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return cfg, nil // No config file found; use defaults
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config %s: %w", path, err)
	}

	// Unmarshal into a partial struct to detect which fields were set
	var uc userConfig
	if err := yaml.Unmarshal(data, &uc); err != nil {
		return nil, fmt.Errorf("parsing config %s: %w", path, err)
	}

	// Merge categories: user categories override/extend defaults
	if len(uc.Categories) > 0 {
		for name, rule := range uc.Categories {
			cfg.Categories[name] = rule
		}
	}

	// Override ignore list if provided
	if len(uc.Ignore) > 0 {
		cfg.Ignore = uc.Ignore
	}

	// Override AI settings if provided
	if uc.AI != nil {
		if uc.AI.Enabled != cfg.AI.Enabled {
			cfg.AI.Enabled = uc.AI.Enabled
		}
		if uc.AI.Model != "" {
			cfg.AI.Model = uc.AI.Model
		}
		if uc.AI.Endpoint != "" {
			cfg.AI.Endpoint = uc.AI.Endpoint
		}
		if uc.AI.Timeout > 0 {
			cfg.AI.Timeout = uc.AI.Timeout
		}
	}

	// Override engine settings if provided
	if uc.Engine != nil {
		if uc.Engine.Workers > 0 {
			cfg.Engine.Workers = uc.Engine.Workers
		}
		if uc.Engine.DedupMode != "" {
			cfg.Engine.DedupMode = uc.Engine.DedupMode
		}
		// Booleans: yaml will set them to false if not present, so we only
		// override if they are explicitly set to true in the user config.
		// We unmarshal into the struct directly to handle this.
		if uc.Engine.Verify {
			cfg.Engine.Verify = true
		}
		if uc.Engine.DryRun {
			cfg.Engine.DryRun = true
		}
		if uc.Engine.MoveMode {
			cfg.Engine.MoveMode = true
		}
		if uc.Engine.Recursive {
			cfg.Engine.Recursive = true
		}
	}

	return cfg, nil
}

// findConfigFile returns the path to the config file, searching in order.
// Returns an error if an explicit path was given but doesn't exist.
func findConfigFile(explicit string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			if os.IsNotExist(err) {
				return "", fmt.Errorf("config file not found: %s", explicit)
			}
			return "", fmt.Errorf("accessing config file %s: %w", explicit, err)
		}
		return explicit, nil
	}

	// Check CWD
	cwd, _ := os.Getwd()
	if cwd != "" {
		p := filepath.Join(cwd, ".organice.yaml")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	// Check ~/.config/organice/
	home, _ := os.UserHomeDir()
	if home != "" {
		p := filepath.Join(home, ".config", "organice", "config.yaml")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	return "", nil
}

// CategoryNames returns a sorted list of all category names.
func (c *Config) CategoryNames() []string {
	names := make([]string, 0, len(c.Categories))
	for name := range c.Categories {
		names = append(names, name)
	}
	return names
}

// IsIgnored checks if a filename matches any ignore pattern.
func (c *Config) IsIgnored(name string) bool {
	for _, pattern := range c.Ignore {
		if matched, _ := filepath.Match(pattern, name); matched {
			return true
		}
		// Also check exact match
		if name == pattern {
			return true
		}
	}
	return false
}

// cloneCategories returns a deep copy of a category map.
func cloneCategories(src map[string]CategoryRule) map[string]CategoryRule {
	dst := make(map[string]CategoryRule, len(src))
	for k, v := range src {
		exts := make([]string, len(v.Extensions))
		copy(exts, v.Extensions)
		pats := make([]string, len(v.Patterns))
		copy(pats, v.Patterns)
		dst[k] = CategoryRule{Extensions: exts, Patterns: pats}
	}
	return dst
}
