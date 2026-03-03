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
	DedupMode string `yaml:"dedup"` // "move" | "symlink" | "skip"
	Verify    bool   `yaml:"verify"`
	DryRun    bool   `yaml:"dry_run"`
	MoveMode  bool   `yaml:"move"` // true = move, false = copy
}

// Default returns a Config populated with sensible defaults.
func Default() *Config {
	return &Config{
		Categories: DefaultCategories,
		Ignore:     DefaultIgnorePatterns,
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
		},
	}
}

// Load reads the configuration from a YAML file, merging with defaults.
// It searches in this order: explicit path > CWD/.organice.yaml > ~/.config/organice/config.yaml
func Load(explicitPath string) (*Config, error) {
	cfg := Default()

	path := findConfigFile(explicitPath)
	if path == "" {
		return cfg, nil // No config file found; use defaults
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config %s: %w", path, err)
	}

	// Unmarshal into the default config so unset fields keep defaults
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config %s: %w", path, err)
	}

	return cfg, nil
}

// findConfigFile returns the path to the config file, searching in order.
func findConfigFile(explicit string) string {
	if explicit != "" {
		if _, err := os.Stat(explicit); err == nil {
			return explicit
		}
	}

	// Check CWD
	cwd, _ := os.Getwd()
	if cwd != "" {
		p := filepath.Join(cwd, ".organice.yaml")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}

	// Check ~/.config/organice/
	home, _ := os.UserHomeDir()
	if home != "" {
		p := filepath.Join(home, ".config", "organice", "config.yaml")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}

	return ""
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
