package detect

import (
	"path/filepath"
	"strings"
)

// compoundExts lists multi-part extensions matched longest-first before filepath.Ext.
var compoundExts = []string{
	".env.development",
	".env.production",
	".env.staging",
	".env.example",
	".env.local",
	".env.test",
	".tar.bz2",
	".tar.gz",
	".tar.xz",
	".tar.zst",
	".tar.lz4",
	".tar.lz",
	".d.ts",
	".d.mts",
	".d.cts",
	".spec.ts",
	".spec.js",
	".test.ts",
	".test.js",
}

// CompoundExt returns the lowercase file extension, preserving known multi-part
// extensions such as ".tar.gz" or ".d.ts".
func CompoundExt(filename string) string {
	lower := strings.ToLower(filename)
	for _, ext := range compoundExts {
		if strings.HasSuffix(lower, ext) && len(lower) > len(ext) {
			return ext
		}
	}
	return strings.ToLower(filepath.Ext(filename))
}

// ClassifyByHeuristic classifies a file by filename conventions alone,
// independent of any LLM or external service.
// Returns (category, reason); empty category means no heuristic matched.
func ClassifyByHeuristic(filename string) (string, string) {
	lower := strings.ToLower(filename)

	// Screenshots and camera roll filenames.
	imagePrefixes := []string{"img_", "dsc_", "dscn", "pxl_", "photo_", "pic_", "mvimg_", "screenshot"}
	for _, p := range imagePrefixes {
		if strings.HasPrefix(lower, p) {
			return "Images", "heuristic: filename prefix \"" + p + "\""
		}
	}
	if strings.Contains(lower, "screenshot") || strings.Contains(lower, "screen shot") || strings.Contains(lower, "screen_shot") {
		return "Images", "heuristic: screenshot filename"
	}

	// Well-known documentation filenames (even without extension).
	docTokens := []string{
		"readme", "license", "licence", "changelog", "contributing",
		"authors", "copying", "notice", "todo", "notes", "manifest", "roadmap",
	}
	for _, t := range docTokens {
		if lower == t || strings.HasPrefix(lower, t+".") || strings.HasPrefix(lower, t+"_") || strings.HasPrefix(lower, t+"-") {
			return "Documents & Text", "heuristic: document name \"" + t + "\""
		}
	}

	// Developer build/project files without extensions.
	codePrefixes := []string{
		"makefile", "gnumakefile", "dockerfile", "containerfile", "vagrantfile",
		"rakefile", "gemfile", "brewfile", "procfile", "cmakelists",
		"justfile", "taskfile", "jenkinsfile",
	}
	for _, p := range codePrefixes {
		if lower == p || strings.HasPrefix(lower, p+".") || strings.HasPrefix(lower, p+"_") || strings.HasPrefix(lower, p+"-") {
			return "Code & Scripts", "heuristic: build/project file \"" + p + "\""
		}
	}

	// Dotfile/config names.
	configNames := []string{
		".env", ".gitignore", ".gitattributes", ".editorconfig", ".dockerignore",
		".eslintrc", ".prettierrc", ".babelrc", ".npmrc", ".yarnrc", ".htaccess",
		"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "go.sum", "go.mod",
		"gemfile.lock", "pipfile.lock", "composer.lock", "cargo.lock", "uv.lock",
	}
	for _, n := range configNames {
		if lower == n || (strings.HasPrefix(n, ".env") && strings.HasPrefix(lower, ".env.")) {
			return "Data & Config", "heuristic: config file \"" + n + "\""
		}
	}

	// Installer naming conventions.
	if strings.Contains(lower, "installer") || strings.Contains(lower, "setup_") || strings.Contains(lower, "_setup") || strings.HasPrefix(lower, "setup.") {
		return "Applications & Archives", "heuristic: installer naming"
	}

	return "", ""
}
