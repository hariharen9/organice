package engine

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/hariharen9/organice/internal/config"
)

// Classifier provides the AI classification interface.
type Classifier interface {
	Classify(ctx context.Context, fi FileInfo) (category string, confidence float64, err error)
}

// Categorizer assigns categories to files using extension matching, pattern matching,
// and optionally an AI fallback.
type Categorizer struct {
	cfg        *config.Config
	classifier Classifier        // optional AI classifier
	extMap     map[string]string // extension -> category
	patternMap map[string]string // exact filename pattern -> category
}

// NewCategorizer creates a new categorizer from config.
func NewCategorizer(cfg *config.Config, classifier Classifier) *Categorizer {
	c := &Categorizer{
		cfg:        cfg,
		classifier: classifier,
		extMap:     make(map[string]string),
		patternMap: make(map[string]string),
	}

	// Build lookup maps for O(1) extension and pattern matching
	for category, rule := range cfg.Categories {
		for _, ext := range rule.Extensions {
			c.extMap[strings.ToLower(ext)] = category
		}
		for _, pattern := range rule.Patterns {
			c.patternMap[strings.ToLower(pattern)] = category
		}
	}

	return c
}

// Categorize determines the category for a file.
// Priority: directory → extension → filename pattern → AI → "Other"
func (c *Categorizer) Categorize(ctx context.Context, fi FileInfo) (CategorizedFile, error) {
	cf := CategorizedFile{FileInfo: fi}

	// Directories go to "Directories"
	if fi.IsDir {
		cf.Category = "Directories"
		cf.Method = "type"
		return cf, nil
	}

	// Stage 1: Extension-based matching (fastest, O(1))
	ext := strings.ToLower(filepath.Ext(fi.Name))
	if ext != "" {
		if cat, ok := c.extMap[ext]; ok {
			cf.Category = cat
			cf.Method = "extension"
			return cf, nil
		}
	}

	// Stage 2: Filename pattern matching (exact basename match, case-insensitive)
	baseName := strings.ToLower(fi.Name)
	// Also try basename without extension
	if idx := strings.LastIndex(baseName, "."); idx > 0 {
		baseNoExt := baseName[:idx]
		if cat, ok := c.patternMap[baseNoExt]; ok {
			cf.Category = cat
			cf.Method = "pattern"
			return cf, nil
		}
	}
	if cat, ok := c.patternMap[baseName]; ok {
		cf.Category = cat
		cf.Method = "pattern"
		return cf, nil
	}

	// Stage 3: AI classification (if available and enabled)
	if c.classifier != nil && c.cfg.AI.Enabled {
		cat, confidence, err := c.classifier.Classify(ctx, fi)
		if err == nil && confidence > 0.5 && cat != "" {
			cf.Category = cat
			cf.Method = "ai"
			return cf, nil
		}
		// If AI fails or low confidence, fall through to "Other"
	}

	// Stage 4: Fallback to "Other"
	cf.Category = "Other"
	cf.Method = "fallback"
	return cf, nil
}
