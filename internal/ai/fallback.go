package ai

import (
	"strings"
)

// classifyByHeuristic attempts to classify a file by its filename alone,
// without the need for an LLM. Returns empty string if no heuristic matches.
func classifyByHeuristic(filename string) string {
	upper := strings.ToUpper(filename)
	lower := strings.ToLower(filename)

	// Documents by name pattern
	docPatterns := []string{"readme", "license", "licence", "changelog", "contributing",
		"authors", "copying", "notice", "todo", "notes", "manifest"}
	for _, p := range docPatterns {
		if strings.Contains(lower, p) {
			return "Documents & Text"
		}
	}

	// Code-related files (no extension)
	codePatterns := []string{"makefile", "dockerfile", "vagrantfile", "rakefile",
		"gemfile", "brewfile", "procfile", "cmakelists", "justfile", "taskfile"}
	for _, p := range codePatterns {
		if strings.EqualFold(filename, p) || strings.HasPrefix(lower, p) {
			return "Code & Scripts"
		}
	}

	// Config files (no extension but known names)
	configPatterns := []string{".env", ".gitignore", ".gitattributes", ".editorconfig",
		".eslintrc", ".prettierrc", ".babelrc", ".npmrc", ".yarnrc"}
	for _, p := range configPatterns {
		if strings.EqualFold(filename, p) {
			return "Data & Config"
		}
	}

	// Lock files
	lockPatterns := []string{"package-lock.json", "yarn.lock", "go.sum",
		"Gemfile.lock", "Pipfile.lock", "composer.lock", "Cargo.lock"}
	for _, p := range lockPatterns {
		if strings.EqualFold(filename, p) {
			return "Data & Config"
		}
	}

	// Archive/installer detection by naming convention
	if strings.Contains(upper, "INSTALL") || strings.Contains(upper, "SETUP") {
		return "Applications & Archives"
	}

	// Screenshot detection
	if strings.Contains(lower, "screenshot") || strings.Contains(lower, "screen shot") ||
		strings.HasPrefix(lower, "img_") || strings.HasPrefix(lower, "photo_") {
		return "Images"
	}

	return ""
}
