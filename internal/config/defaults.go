package config

// DefaultCategories maps category names to their file extensions.
var DefaultCategories = map[string]CategoryRule{
	"Applications & Archives": {
		Extensions: []string{".dmg", ".zip", ".tar", ".gz", ".tgz", ".app", ".exe", ".deb", ".rpm", ".jar", ".bin", ".rar", ".7z", ".bz2", ".xz", ".iso"},
	},
	"PDF Documents": {
		Extensions: []string{".pdf"},
	},
	"Word Documents": {
		Extensions: []string{".docx", ".doc", ".odt", ".rtf"},
	},
	"Spreadsheets": {
		Extensions: []string{".xlsx", ".xls", ".csv", ".ods"},
	},
	"Presentations": {
		Extensions: []string{".pptx", ".ppt", ".odp", ".key"},
	},
	"Images": {
		Extensions: []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp", ".tiff", ".ico", ".heic", ".heif", ".raw", ".cr2", ".nef"},
	},
	"Videos": {
		Extensions: []string{".mp4", ".mov", ".avi", ".mkv", ".flv", ".wmv", ".webm", ".m4v"},
	},
	"Audio": {
		Extensions: []string{".mp3", ".wav", ".flac", ".aac", ".ogg", ".wma", ".m4a", ".aiff"},
	},
	"Code & Scripts": {
		Extensions: []string{".go", ".py", ".js", ".ts", ".java", ".c", ".cpp", ".h", ".rs", ".rb", ".php", ".swift", ".kt", ".sh", ".bash", ".zsh", ".ps1", ".bat"},
		Patterns:   []string{"Makefile", "Dockerfile", "Vagrantfile", "Rakefile", "Gemfile", "Brewfile"},
	},
	"Data & Config": {
		Extensions: []string{".json", ".yaml", ".yml", ".xml", ".toml", ".ini", ".env", ".cfg", ".conf", ".properties"},
	},
	"Documents & Text": {
		Extensions: []string{".txt", ".md", ".rst", ".log", ".tex", ".org"},
		Patterns:   []string{"README", "LICENSE", "CHANGELOG", "CONTRIBUTING", "AUTHORS"},
	},
	"Web Files": {
		Extensions: []string{".html", ".htm", ".css", ".scss", ".sass", ".less"},
	},
	"Fonts": {
		Extensions: []string{".ttf", ".otf", ".woff", ".woff2", ".eot"},
	},
	"Databases": {
		Extensions: []string{".db", ".sqlite", ".sqlite3", ".sql", ".mdb"},
	},
	"Design Files": {
		Extensions: []string{".psd", ".ai", ".sketch", ".fig", ".xd", ".indd"},
	},
	"eBooks": {
		Extensions: []string{".epub", ".mobi", ".azw", ".azw3", ".fb2"},
	},
	"Calendar & Contacts": {
		Extensions: []string{".ics", ".vcf", ".vcard"},
	},
}

// DefaultIgnorePatterns are files/dirs to skip during scanning.
var DefaultIgnorePatterns = []string{
	".DS_Store",
	"Thumbs.db",
	"desktop.ini",
	".git",
	".svn",
	"node_modules",
	"__pycache__",
	".vscode",
	".idea",
}

// CategoryRule defines extensions and filename patterns for a category.
type CategoryRule struct {
	Extensions []string `yaml:"extensions"`
	Patterns   []string `yaml:"patterns,omitempty"`
}
