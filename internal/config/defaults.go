package config

import "time"

// CategoryRule defines extensions, filename patterns, globs, and regexes for a category.
type CategoryRule struct {
	Extensions []string `yaml:"extensions,omitempty"`
	Patterns   []string `yaml:"patterns,omitempty"`
	Globs      []string `yaml:"globs,omitempty"`
	Regex      []string `yaml:"regex,omitempty"`
	Priority   int      `yaml:"priority,omitempty"`
}

// Rule defines an explicit priority classification rule evaluated before default lookup tables.
type Rule struct {
	Name         string        `yaml:"name"`
	Category     string        `yaml:"category"`
	Extensions   []string      `yaml:"extensions,omitempty"`
	Patterns     []string      `yaml:"patterns,omitempty"`
	Globs        []string      `yaml:"globs,omitempty"`
	Regex        []string      `yaml:"regex,omitempty"`
	PathContains string        `yaml:"path_contains,omitempty"`
	MinSize      int64         `yaml:"min_size,omitempty"`
	MaxSize      int64         `yaml:"max_size,omitempty"`
	MinAge       time.Duration `yaml:"min_age,omitempty"`
	MaxAge       time.Duration `yaml:"max_age,omitempty"`
}

// DefaultCategories maps built-in category names to their matching rules.
var DefaultCategories = map[string]CategoryRule{
	"Applications & Archives": {
		Extensions: []string{
			".dmg", ".zip", ".tar", ".gz", ".tgz", ".tbz2", ".txz", ".tzst",
			".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst", ".tar.lz",
			".app", ".exe", ".msi", ".msix", ".appx", ".deb", ".rpm",
			".appimage", ".flatpak", ".snap", ".pkg", ".apk", ".ipa",
			".jar", ".war", ".ear", ".whl", ".bin", ".rar", ".7z",
			".bz2", ".xz", ".zst", ".lz4", ".iso", ".img", ".vmdk",
		},
	},
	"PDF Documents": {
		Extensions: []string{".pdf"},
	},
	"Word Documents": {
		Extensions: []string{".docx", ".doc", ".docm", ".dotx", ".odt", ".rtf", ".pages"},
	},
	"Spreadsheets": {
		Extensions: []string{".xlsx", ".xls", ".xlsm", ".csv", ".tsv", ".ods", ".numbers", ".parquet", ".feather", ".arrow"},
	},
	"Presentations": {
		Extensions: []string{".pptx", ".ppt", ".pptm", ".odp", ".key"},
	},
	"Images": {
		Extensions: []string{
			".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp", ".tiff", ".tif",
			".ico", ".icns", ".heic", ".heif", ".avif", ".jxl", ".raw", ".cr2", ".cr3",
			".nef", ".arw", ".dng", ".orf", ".rw2", ".exr", ".hdr",
		},
	},
	"Videos": {
		Extensions: []string{
			".mp4", ".mov", ".avi", ".mkv", ".flv", ".wmv", ".webm", ".m4v",
			".mpg", ".mpeg", ".3gp", ".ogv", ".ts", ".m2ts", ".vob",
		},
	},
	"Audio": {
		Extensions: []string{
			".mp3", ".wav", ".flac", ".aac", ".ogg", ".opus", ".wma", ".m4a",
			".aiff", ".aif", ".alac", ".mid", ".midi", ".amr",
		},
	},
	"Code & Scripts": {
		Extensions: []string{
			".go", ".py", ".pyw", ".ipynb", ".js", ".mjs", ".cjs", ".jsx",
			".ts", ".mts", ".cts", ".tsx", ".d.ts",
			".java", ".scala", ".groovy", ".c", ".h", ".cpp", ".cc", ".cxx", ".hpp", ".hh",
			".cs", ".fs", ".rs", ".zig", ".nim", ".rb", ".php", ".pl", ".lua",
			".swift", ".kt", ".kts", ".dart", ".r", ".jl", ".ex", ".exs", ".erl",
			".hs", ".clj", ".ml", ".sh", ".bash", ".zsh", ".fish", ".ps1", ".psm1", ".bat", ".cmd",
			".vue", ".svelte", ".astro", ".proto", ".graphql", ".gql", ".tf", ".hcl",
			".asm", ".wasm",
		},
		Patterns: []string{
			"Makefile", "GNUmakefile", "Dockerfile", "Containerfile", "Vagrantfile",
			"Rakefile", "Gemfile", "Brewfile", "Procfile", "Justfile", "Taskfile",
			"CMakeLists.txt", "BUILD", "BUILD.bazel", "WORKSPACE", "Jenkinsfile",
		},
	},
	"Data & Config": {
		Extensions: []string{
			".json", ".jsonc", ".json5", ".yaml", ".yml", ".xml", ".toml",
			".ini", ".env", ".env.local", ".env.development", ".env.production", ".env.example",
			".cfg", ".conf", ".config", ".properties", ".lock", ".plist", ".reg",
			".editorconfig", ".gitignore", ".gitattributes", ".npmrc", ".yarnrc",
			".eslintrc", ".prettierrc", ".babelrc",
		},
		Patterns: []string{
			"go.mod", "go.sum", "package-lock.json", "yarn.lock", "pnpm-lock.yaml",
			"Cargo.lock", "Gemfile.lock", "Pipfile.lock", "poetry.lock", "composer.lock",
			"uv.lock", ".env", ".gitignore", ".gitattributes", ".editorconfig",
			".dockerignore", ".eslintrc", ".prettierrc", ".babelrc", ".npmrc", ".yarnrc",
		},
	},
	"Documents & Text": {
		Extensions: []string{".txt", ".md", ".markdown", ".mdx", ".rst", ".adoc", ".log", ".tex", ".bib", ".org", ".nfo"},
		Patterns:   []string{"README", "LICENSE", "LICENCE", "CHANGELOG", "CONTRIBUTING", "AUTHORS", "COPYING", "NOTICE", "CODEOWNERS", "TODO"},
	},
	"Web Files": {
		Extensions: []string{".html", ".htm", ".xhtml", ".css", ".scss", ".sass", ".less", ".styl", ".mhtml"},
	},
	"Fonts": {
		Extensions: []string{".ttf", ".otf", ".woff", ".woff2", ".eot", ".fon"},
	},
	"Databases": {
		Extensions: []string{".db", ".db3", ".sqlite", ".sqlite3", ".sql", ".mdb", ".accdb", ".duckdb", ".bak"},
	},
	"Design & 3D": {
		Extensions: []string{
			".psd", ".psb", ".ai", ".eps", ".sketch", ".fig", ".xd", ".indd", ".idml",
			".xcf", ".afdesign", ".afphoto", ".afpub", ".blend", ".stl", ".obj",
			".fbx", ".gltf", ".glb", ".step", ".stp", ".iges", ".gcode", ".3mf",
		},
	},
	"eBooks": {
		Extensions: []string{".epub", ".mobi", ".azw", ".azw3", ".fb2", ".djvu", ".cbz", ".cbr"},
	},
	"Calendar & Contacts": {
		Extensions: []string{".ics", ".ical", ".vcf", ".vcard"},
	},
}

// DefaultIgnorePatterns are files/dirs skipped during scanning by default.
var DefaultIgnorePatterns = []string{
	".DS_Store",
	"Thumbs.db",
	"desktop.ini",
	".localized",
	".git",
	".svn",
	".hg",
	"node_modules",
	"__pycache__",
	".venv",
	"venv",
	".vscode",
	".idea",
	".organice",
	".organice-tmp-*",
	".history-tmp-*",
}

// DefaultSensitivePatterns are file patterns whose content must NEVER be read
// for AI previews (to avoid leaking secrets even to a local model).
var DefaultSensitivePatterns = []string{
	".env",
	".env.*",
	"*.pem",
	"*.key",
	"*.p12",
	"*.pfx",
	"*.jks",
	"*.keystore",
	"*.kdbx",
	"id_rsa",
	"id_rsa.*",
	"id_ed25519",
	"id_ed25519.*",
	"id_ecdsa",
	"id_ecdsa.*",
	".netrc",
	".npmrc",
	".pypirc",
	"credentials",
	"credentials.*",
	"*credential*",
	"*private_key*",
	"*secret*",
	"*password*",
	"*token*",
}
