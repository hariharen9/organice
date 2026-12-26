package engine

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/hariharen9/organice/internal/ai"
	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/detect"
)

// Classifier is the optional AI classification interface consumed by Categorizer.
type Classifier interface {
	Classify(ctx context.Context, req ai.ClassifyRequest) (ai.ClassifyResult, error)
}

type compiledRule struct {
	rule   config.Rule
	exts   map[string]bool
	pats   map[string]bool
	regex  []*regexp.Regexp
}

type compiledCatPattern struct {
	category string
	priority int
	globs    []string
	regex    []*regexp.Regexp
}

// Categorizer implements the 5-stage transparent classification cascade:
//  1. Explicit user priority rules
//  2. Extension lookup (including compound extensions like .tar.gz) & category globs/regex
//  3. Pure-Go magic-byte / ZIP container / shebang sniffing
//  4. Exact filename patterns & filename heuristics (always active, even without AI)
//  5. Optional local AI (Ollama) for genuinely ambiguous files
type Categorizer struct {
	cfg          *config.Config
	classifier   Classifier
	rules        []compiledRule
	extMap       map[string]string
	patternMap   map[string]string
	catPatterns  []compiledCatPattern
}

// NewCategorizer compiles config rules and lookup maps once for fast concurrent classification.
func NewCategorizer(cfg *config.Config, classifier Classifier) *Categorizer {
	c := &Categorizer{
		cfg:        cfg,
		classifier: classifier,
		extMap:     make(map[string]string),
		patternMap: make(map[string]string),
	}

	// Compile explicit user priority rules.
	for _, r := range cfg.Rules {
		cr := compiledRule{
			rule: r,
			exts: make(map[string]bool, len(r.Extensions)),
			pats: make(map[string]bool, len(r.Patterns)),
		}
		for _, ext := range r.Extensions {
			cr.exts[strings.ToLower(ext)] = true
		}
		for _, pat := range r.Patterns {
			cr.pats[strings.ToLower(pat)] = true
		}
		for _, reStr := range r.Regex {
			if re, err := regexp.Compile(reStr); err == nil {
				cr.regex = append(cr.regex, re)
			}
		}
		c.rules = append(c.rules, cr)
	}

	// Sort category names for deterministic precedence on overlapping extensions/patterns.
	names := cfg.CategoryNames()
	sort.SliceStable(names, func(i, j int) bool {
		return cfg.Categories[names[i]].Priority > cfg.Categories[names[j]].Priority
	})

	for _, category := range names {
		rule := cfg.Categories[category]
		for _, ext := range rule.Extensions {
			key := strings.ToLower(ext)
			if _, exists := c.extMap[key]; !exists {
				c.extMap[key] = category
			}
		}
		for _, pattern := range rule.Patterns {
			key := strings.ToLower(pattern)
			if _, exists := c.patternMap[key]; !exists {
				c.patternMap[key] = category
			}
		}
		if len(rule.Globs) > 0 || len(rule.Regex) > 0 {
			cp := compiledCatPattern{
				category: category,
				priority: rule.Priority,
				globs:    rule.Globs,
			}
			for _, reStr := range rule.Regex {
				if re, err := regexp.Compile(reStr); err == nil {
					cp.regex = append(cp.regex, re)
				}
			}
			c.catPatterns = append(c.catPatterns, cp)
		}
	}

	return c
}

// Categorize classifies fi and returns a fully explained Decision.
func (c *Categorizer) Categorize(ctx context.Context, fi FileInfo) Decision {
	d, _ := c.evaluate(ctx, fi, false)
	return d
}

// Explain evaluates every stage without short-circuiting and returns the decision plus trace.
func (c *Categorizer) Explain(ctx context.Context, fi FileInfo) (Decision, []ExplainStep) {
	return c.evaluate(ctx, fi, true)
}

func (c *Categorizer) evaluate(ctx context.Context, fi FileInfo, trace bool) (Decision, []ExplainStep) {
	var steps []ExplainStep
	record := func(stage string, matched bool, detail string) {
		if trace {
			steps = append(steps, ExplainStep{Stage: stage, Matched: matched, Detail: detail})
		}
	}

	if fi.IsDir {
		d := Decision{
			Category:   "Directories",
			Method:     "type",
			Confidence: 1.0,
			Reason:     "directory item (non-recursive mode)",
		}
		record("Type", true, d.Reason)
		return d, steps
	}

	lowerName := strings.ToLower(fi.Name)
	ext := detect.CompoundExt(fi.Name)
	baseNoExt := strings.TrimSuffix(lowerName, ext)

	var decided Decision
	hasDecision := false
	setDecision := func(d Decision) {
		if !hasDecision {
			decided = d
			hasDecision = true
		}
	}

	// Stage 1: Explicit user priority rules.
	ruleMatched := false
	for _, cr := range c.rules {
		if reason, ok := matchRule(cr, fi, lowerName, ext); ok {
			ruleMatched = true
			d := Decision{
				Category:   cr.rule.Category,
				Method:     "rule",
				Confidence: 1.0,
				Reason:     reason,
			}
			record("1. Custom Rules", true, fmt.Sprintf("%s -> %s", reason, d.Category))
			setDecision(d)
			if !trace {
				return decided, nil
			}
			break
		}
	}
	if !ruleMatched {
		record("1. Custom Rules", false, "no custom rule matched")
	}

	// Stage 2a: Extension lookup (supports compound extensions like .tar.gz).
	if ext != "" {
		if cat, ok := c.extMap[ext]; ok {
			d := Decision{
				Category:   cat,
				Method:     "extension",
				Confidence: 1.0,
				Reason:     fmt.Sprintf("extension %q", ext),
			}
			record("2. Extension", true, fmt.Sprintf("%q -> %s", ext, cat))
			setDecision(d)
			if !trace {
				return decided, nil
			}
		} else {
			record("2. Extension", false, fmt.Sprintf("%q not in category map", ext))
		}
	} else {
		record("2. Extension", false, "no extension")
	}

	// Stage 2b: Category globs / regex.
	patHit := false
	for _, cp := range c.catPatterns {
		for _, g := range cp.globs {
			if m, _ := filepath.Match(strings.ToLower(g), lowerName); m {
				patHit = true
				d := Decision{Category: cp.category, Method: "glob", Confidence: 0.98, Reason: fmt.Sprintf("glob %q", g)}
				record("2b. Category Glob/Regex", true, fmt.Sprintf("%s -> %s", d.Reason, d.Category))
				setDecision(d)
				if !trace {
					return decided, nil
				}
				break
			}
		}
		if patHit {
			break
		}
		for _, re := range cp.regex {
			if re.MatchString(fi.Name) {
				patHit = true
				d := Decision{Category: cp.category, Method: "regex", Confidence: 0.98, Reason: fmt.Sprintf("regex /%s/", re.String())}
				record("2b. Category Glob/Regex", true, fmt.Sprintf("%s -> %s", d.Reason, d.Category))
				setDecision(d)
				if !trace {
					return decided, nil
				}
				break
			}
		}
		if patHit {
			break
		}
	}
	if !patHit {
		record("2b. Category Glob/Regex", false, "no category glob/regex matched")
	}

	// Stage 3: Magic-byte / ZIP container / shebang sniffing.
	var mimeHint, labelHint string
	if res, ok := detect.Magic(fi.Path); ok {
		mimeHint = res.MIME
		labelHint = res.Label
		d := Decision{
			Category:   res.Category,
			Method:     "magic_bytes",
			Confidence: 0.95,
			Reason:     res.Reason,
			MIME:       res.MIME,
			Label:      res.Label,
		}
		record("3. Magic Bytes / Content", true, fmt.Sprintf("%s (%s) -> %s", res.Reason, res.Label, res.Category))
		setDecision(d)
		if !trace {
			return decided, nil
		}
	} else {
		record("3. Magic Bytes / Content", false, "no recognized binary or text signature")
	}

	// Stage 4a: Exact filename pattern map (always active).
	if cat, ok := c.patternMap[lowerName]; ok {
		d := Decision{
			Category:   cat,
			Method:     "pattern",
			Confidence: 0.95,
			Reason:     fmt.Sprintf("filename pattern %q", fi.Name),
			MIME:       mimeHint,
			Label:      labelHint,
		}
		record("4a. Filename Pattern", true, fmt.Sprintf("%q -> %s", fi.Name, cat))
		setDecision(d)
		if !trace {
			return decided, nil
		}
	} else if baseNoExt != "" && baseNoExt != lowerName {
		if cat, ok := c.patternMap[baseNoExt]; ok {
			d := Decision{
				Category:   cat,
				Method:     "pattern",
				Confidence: 0.95,
				Reason:     fmt.Sprintf("base filename pattern %q", baseNoExt),
				MIME:       mimeHint,
				Label:      labelHint,
			}
			record("4a. Filename Pattern", true, fmt.Sprintf("%q -> %s", baseNoExt, cat))
			setDecision(d)
			if !trace {
				return decided, nil
			}
		} else {
			record("4a. Filename Pattern", false, "no exact filename pattern matched")
		}
	} else {
		record("4a. Filename Pattern", false, "no exact filename pattern matched")
	}

	// Stage 4b: Smart filename heuristics (always active, even without AI!).
	if cat, reason := detect.ClassifyByHeuristic(fi.Name); cat != "" {
		d := Decision{
			Category:   cat,
			Method:     "heuristic",
			Confidence: 0.85,
			Reason:     reason,
			MIME:       mimeHint,
			Label:      labelHint,
		}
		record("4b. Heuristics", true, fmt.Sprintf("%s -> %s", reason, cat))
		setDecision(d)
		if !trace {
			return decided, nil
		}
	} else {
		record("4b. Heuristics", false, "no filename heuristic matched")
	}

	// Stage 5: Optional local AI classification (Ollama).
	if c.classifier != nil && c.cfg.AI.Enabled && (!hasDecision || trace) {
		res, err := c.classifier.Classify(ctx, ai.ClassifyRequest{
			Path:      fi.Path,
			Name:      fi.Name,
			Size:      fi.Size,
			MIMEHint:  mimeHint,
			LabelHint: labelHint,
		})
		if err != nil {
			record("5. Local AI (Ollama)", false, fmt.Sprintf("error: %v", err))
		} else if res.Confidence < c.cfg.AI.MinConfidence {
			record("5. Local AI (Ollama)", false, fmt.Sprintf("low confidence %.2f < %.2f for %s (%s)", res.Confidence, c.cfg.AI.MinConfidence, res.Category, res.Reason))
		} else if res.Category != "" {
			tag := res.Model
			if res.Cached {
				tag += ", cached"
			}
			d := Decision{
				Category:   res.Category,
				Method:     "ai",
				Confidence: res.Confidence,
				Reason:     fmt.Sprintf("AI (%s, %.0f%%): %s", tag, res.Confidence*100, res.Reason),
				MIME:       mimeHint,
				Label:      labelHint,
				Cached:     res.Cached,
			}
			record("5. Local AI (Ollama)", true, fmt.Sprintf("%s -> %s", d.Reason, d.Category))
			setDecision(d)
			if !trace {
				return decided, nil
			}
		}
	} else if !c.cfg.AI.Enabled {
		record("5. Local AI (Ollama)", false, "disabled")
	} else if c.classifier == nil {
		record("5. Local AI (Ollama)", false, "unavailable (Ollama offline or model missing)")
	}

	if hasDecision {
		return decided, steps
	}

	// Stage 6: Honest fallback.
	fallback := Decision{
		Category:   "Other",
		Method:     "fallback",
		Confidence: 0.0,
		Reason:     "no rule, extension, signature, heuristic, or confident AI match",
		MIME:       mimeHint,
		Label:      labelHint,
	}
	record("6. Fallback", true, "assigned to Other")
	return fallback, steps
}

func matchRule(cr compiledRule, fi FileInfo, lowerName, ext string) (string, bool) {
	r := cr.rule
	name := r.Name
	if name == "" {
		name = r.Category
	}

	// If any filter constraint is set, all specified constraints must match.
	hasMatcher := len(cr.exts) > 0 || len(cr.pats) > 0 || len(r.Globs) > 0 || len(cr.regex) > 0 ||
		r.PathContains != "" || r.MinSize > 0 || r.MaxSize > 0 || r.MinAge > 0 || r.MaxAge > 0
	if !hasMatcher {
		return "", false
	}

	if len(cr.exts) > 0 && !cr.exts[ext] {
		return "", false
	}
	if len(cr.pats) > 0 && !cr.pats[lowerName] {
		return "", false
	}
	if len(r.Globs) > 0 {
		matched := false
		for _, g := range r.Globs {
			if ok, _ := filepath.Match(strings.ToLower(g), lowerName); ok {
				matched = true
				break
			}
		}
		if !matched {
			return "", false
		}
	}
	if len(cr.regex) > 0 {
		matched := false
		for _, re := range cr.regex {
			if re.MatchString(fi.Name) {
				matched = true
				break
			}
		}
		if !matched {
			return "", false
		}
	}
	if r.PathContains != "" && !strings.Contains(strings.ToLower(fi.Path), strings.ToLower(r.PathContains)) {
		return "", false
	}
	if r.MinSize > 0 && fi.Size < r.MinSize {
		return "", false
	}
	if r.MaxSize > 0 && fi.Size > r.MaxSize {
		return "", false
	}
	age := time.Since(fi.ModTime)
	if r.MinAge > 0 && age < r.MinAge {
		return "", false
	}
	if r.MaxAge > 0 && age > r.MaxAge {
		return "", false
	}

	return fmt.Sprintf("custom rule %q", name), true
}
