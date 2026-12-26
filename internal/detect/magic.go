package detect

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
)

// Result describes a content-based file type detection.
type Result struct {
	Category string
	MIME     string
	Label    string // human-readable format label, e.g. "PDF document"
	Reason   string // human-readable explanation
}

const headerReadBytes = 4096

// Magic inspects the file's header bytes (and ZIP container contents when applicable)
// to identify the true format even when the filename has no extension or a wrong one.
func Magic(path string) (Result, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Result{}, false
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() == 0 {
		return Result{}, false
	}

	buf := make([]byte, headerReadBytes)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return Result{}, false
	}
	buf = buf[:n]

	// Binary signatures
	switch {
	case bytes.HasPrefix(buf, []byte("%PDF-")):
		return Result{Category: "PDF Documents", MIME: "application/pdf", Label: "PDF document", Reason: "magic bytes: %PDF header"}, true

	case bytes.HasPrefix(buf, []byte("\x89PNG\r\n\x1a\n")):
		return Result{Category: "Images", MIME: "image/png", Label: "PNG image", Reason: "magic bytes: PNG header"}, true

	case len(buf) >= 3 && buf[0] == 0xFF && buf[1] == 0xD8 && buf[2] == 0xFF:
		return Result{Category: "Images", MIME: "image/jpeg", Label: "JPEG image", Reason: "magic bytes: JPEG SOI"}, true

	case bytes.HasPrefix(buf, []byte("GIF87a")) || bytes.HasPrefix(buf, []byte("GIF89a")):
		return Result{Category: "Images", MIME: "image/gif", Label: "GIF image", Reason: "magic bytes: GIF header"}, true

	case bytes.HasPrefix(buf, []byte("RIFF")) && len(buf) >= 12:
		kind := string(buf[8:12])
		switch kind {
		case "WEBP":
			return Result{Category: "Images", MIME: "image/webp", Label: "WebP image", Reason: "magic bytes: RIFF/WEBP"}, true
		case "WAVE":
			return Result{Category: "Audio", MIME: "audio/wav", Label: "WAV audio", Reason: "magic bytes: RIFF/WAVE"}, true
		case "AVI ":
			return Result{Category: "Videos", MIME: "video/x-msvideo", Label: "AVI video", Reason: "magic bytes: RIFF/AVI"}, true
		}

	case bytes.HasPrefix(buf, []byte("FORM")) && len(buf) >= 12 && (string(buf[8:12]) == "AIFF" || string(buf[8:12]) == "AIFC"):
		return Result{Category: "Audio", MIME: "audio/aiff", Label: "AIFF audio", Reason: "magic bytes: FORM/AIFF"}, true

	case bytes.HasPrefix(buf, []byte("BM")) && len(buf) >= 14:
		// Guard against short text starting with "BM" by checking reserved zero bytes.
		if buf[6] == 0 && buf[7] == 0 && buf[8] == 0 && buf[9] == 0 {
			return Result{Category: "Images", MIME: "image/bmp", Label: "BMP image", Reason: "magic bytes: BMP header"}, true
		}

	case bytes.HasPrefix(buf, []byte("II*\x00")) || bytes.HasPrefix(buf, []byte("MM\x00*")):
		return Result{Category: "Images", MIME: "image/tiff", Label: "TIFF image", Reason: "magic bytes: TIFF header"}, true

	case bytes.HasPrefix(buf, []byte("\x00\x00\x01\x00")):
		return Result{Category: "Images", MIME: "image/x-icon", Label: "ICO icon", Reason: "magic bytes: ICO header"}, true

	case len(buf) >= 12 && string(buf[4:8]) == "ftyp":
		return detectFTYP(string(buf[8:12])), true

	case bytes.HasPrefix(buf, []byte("\x1a\x45\xdf\xa3")):
		if bytes.Contains(buf, []byte("webm")) {
			return Result{Category: "Videos", MIME: "video/webm", Label: "WebM video", Reason: "magic bytes: EBML/WebM"}, true
		}
		return Result{Category: "Videos", MIME: "video/x-matroska", Label: "Matroska video", Reason: "magic bytes: EBML/MKV"}, true

	case bytes.HasPrefix(buf, []byte("FLV\x01")):
		return Result{Category: "Videos", MIME: "video/x-flv", Label: "FLV video", Reason: "magic bytes: FLV header"}, true

	case bytes.HasPrefix(buf, []byte("ID3")):
		return Result{Category: "Audio", MIME: "audio/mpeg", Label: "MP3 audio", Reason: "magic bytes: ID3 tag"}, true

	case len(buf) >= 2 && buf[0] == 0xFF && (buf[1]&0xE0) == 0xE0 && (buf[1]&0x06) != 0:
		return Result{Category: "Audio", MIME: "audio/mpeg", Label: "MP3 audio", Reason: "magic bytes: MPEG audio frame"}, true

	case bytes.HasPrefix(buf, []byte("fLaC")):
		return Result{Category: "Audio", MIME: "audio/flac", Label: "FLAC audio", Reason: "magic bytes: fLaC header"}, true

	case bytes.HasPrefix(buf, []byte("OggS")):
		if bytes.Contains(buf, []byte("OpusHead")) {
			return Result{Category: "Audio", MIME: "audio/opus", Label: "Opus audio", Reason: "magic bytes: Ogg/Opus"}, true
		}
		if bytes.Contains(buf, []byte("theora")) {
			return Result{Category: "Videos", MIME: "video/ogg", Label: "Ogg video", Reason: "magic bytes: Ogg/Theora"}, true
		}
		return Result{Category: "Audio", MIME: "audio/ogg", Label: "Ogg audio", Reason: "magic bytes: OggS container"}, true

	case bytes.HasPrefix(buf, []byte("PK\x03\x04")) || bytes.HasPrefix(buf, []byte("PK\x05\x06")) || bytes.HasPrefix(buf, []byte("PK\x07\x08")):
		return inspectZIP(path), true

	case bytes.HasPrefix(buf, []byte("\x1f\x8b\x08")):
		return Result{Category: "Applications & Archives", MIME: "application/gzip", Label: "GZIP archive", Reason: "magic bytes: gzip header"}, true

	case bytes.HasPrefix(buf, []byte("BZh")):
		return Result{Category: "Applications & Archives", MIME: "application/x-bzip2", Label: "BZIP2 archive", Reason: "magic bytes: bzip2 header"}, true

	case bytes.HasPrefix(buf, []byte("\xfd7zXZ\x00")):
		return Result{Category: "Applications & Archives", MIME: "application/x-xz", Label: "XZ archive", Reason: "magic bytes: xz header"}, true

	case bytes.HasPrefix(buf, []byte("\x28\xb5\x2f\xfd")):
		return Result{Category: "Applications & Archives", MIME: "application/zstd", Label: "Zstandard archive", Reason: "magic bytes: zstd frame"}, true

	case bytes.HasPrefix(buf, []byte("7z\xbc\xaf\x27\x1c")):
		return Result{Category: "Applications & Archives", MIME: "application/x-7z-compressed", Label: "7-Zip archive", Reason: "magic bytes: 7z header"}, true

	case bytes.HasPrefix(buf, []byte("Rar!\x1a\x07")):
		return Result{Category: "Applications & Archives", MIME: "application/vnd.rar", Label: "RAR archive", Reason: "magic bytes: RAR header"}, true

	case len(buf) > 262 && string(buf[257:262]) == "ustar":
		return Result{Category: "Applications & Archives", MIME: "application/x-tar", Label: "TAR archive", Reason: "magic bytes: POSIX ustar"}, true

	case bytes.HasPrefix(buf, []byte("SQLite format 3\x00")):
		return Result{Category: "Databases", MIME: "application/vnd.sqlite3", Label: "SQLite database", Reason: "magic bytes: SQLite 3 header"}, true

	case bytes.HasPrefix(buf, []byte("\x7fELF")):
		return Result{Category: "Applications & Archives", MIME: "application/x-elf", Label: "ELF binary", Reason: "magic bytes: ELF executable"}, true

	case bytes.HasPrefix(buf, []byte("MZ")) && len(buf) >= 64:
		return Result{Category: "Applications & Archives", MIME: "application/vnd.microsoft.portable-executable", Label: "Windows executable", Reason: "magic bytes: PE/MZ header"}, true

	case bytes.HasPrefix(buf, []byte("\xca\xfe\xba\xbe")) ||
		bytes.HasPrefix(buf, []byte("\xfe\xed\xfa\xce")) ||
		bytes.HasPrefix(buf, []byte("\xfe\xed\xfa\xcf")) ||
		bytes.HasPrefix(buf, []byte("\xcf\xfa\xed\xfe")) ||
		bytes.HasPrefix(buf, []byte("\xce\xfa\xed\xfe")):
		return Result{Category: "Applications & Archives", MIME: "application/x-mach-binary", Label: "Mach-O / Java binary", Reason: "magic bytes: Mach-O/class header"}, true

	case bytes.HasPrefix(buf, []byte("\x00asm")):
		return Result{Category: "Code & Scripts", MIME: "application/wasm", Label: "WebAssembly module", Reason: "magic bytes: WASM header"}, true

	case bytes.HasPrefix(buf, []byte("wOFF")):
		return Result{Category: "Fonts", MIME: "font/woff", Label: "WOFF font", Reason: "magic bytes: wOFF header"}, true

	case bytes.HasPrefix(buf, []byte("wOF2")):
		return Result{Category: "Fonts", MIME: "font/woff2", Label: "WOFF2 font", Reason: "magic bytes: wOF2 header"}, true

	case bytes.HasPrefix(buf, []byte("OTTO")):
		return Result{Category: "Fonts", MIME: "font/otf", Label: "OpenType font", Reason: "magic bytes: OTTO header"}, true

	case bytes.HasPrefix(buf, []byte("\x00\x01\x00\x00\x00")):
		return Result{Category: "Fonts", MIME: "font/ttf", Label: "TrueType font", Reason: "magic bytes: TTF header"}, true

	case bytes.HasPrefix(buf, []byte("{\\rtf")):
		return Result{Category: "Word Documents", MIME: "application/rtf", Label: "RTF document", Reason: "magic bytes: RTF header"}, true

	case bytes.HasPrefix(buf, []byte("8BPS")):
		return Result{Category: "Design & 3D", MIME: "image/vnd.adobe.photoshop", Label: "Photoshop PSD", Reason: "magic bytes: 8BPS header"}, true

	case bytes.HasPrefix(buf, []byte("BLENDER")):
		return Result{Category: "Design & 3D", MIME: "application/x-blender", Label: "Blender scene", Reason: "magic bytes: BLENDER header"}, true
	}

	// Text-based signatures (shebangs, structured formats, web docs).
	if !IsLikelyBinary(buf) {
		return detectText(buf)
	}

	return Result{}, false
}

func detectFTYP(brand string) Result {
	switch brand {
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs", "mif1", "msf1":
		return Result{Category: "Images", MIME: "image/heic", Label: "HEIC/HEIF image", Reason: "magic bytes: ftyp/" + strings.TrimSpace(brand)}
	case "avif", "avis":
		return Result{Category: "Images", MIME: "image/avif", Label: "AVIF image", Reason: "magic bytes: ftyp/" + strings.TrimSpace(brand)}
	case "M4A ", "M4B ", "M4P ":
		return Result{Category: "Audio", MIME: "audio/mp4", Label: "M4A audio", Reason: "magic bytes: ftyp/" + strings.TrimSpace(brand)}
	case "qt  ":
		return Result{Category: "Videos", MIME: "video/quicktime", Label: "QuickTime MOV", Reason: "magic bytes: ftyp/qt"}
	default:
		return Result{Category: "Videos", MIME: "video/mp4", Label: "MP4 video", Reason: "magic bytes: ftyp/" + strings.TrimSpace(brand)}
	}
}

func inspectZIP(path string) Result {
	r, err := zip.OpenReader(path)
	if err != nil {
		return Result{Category: "Applications & Archives", MIME: "application/zip", Label: "ZIP archive", Reason: "magic bytes: PK ZIP header"}
	}
	defer r.Close()

	hasWord, hasXL, hasPPT, hasManifest, hasAndroid, hasEPUB := false, false, false, false, false, false
	for _, f := range r.File {
		name := f.Name
		switch {
		case strings.HasPrefix(name, "word/"):
			hasWord = true
		case strings.HasPrefix(name, "xl/"):
			hasXL = true
		case strings.HasPrefix(name, "ppt/"):
			hasPPT = true
		case name == "META-INF/MANIFEST.MF":
			hasManifest = true
		case name == "AndroidManifest.xml":
			hasAndroid = true
		case name == "mimetype":
			if rc, err := f.Open(); err == nil {
				mt, _ := io.ReadAll(io.LimitReader(rc, 128))
				_ = rc.Close()
				mts := strings.TrimSpace(string(mt))
				switch {
				case mts == "application/epub+zip":
					hasEPUB = true
				case strings.Contains(mts, "opendocument.text"):
					return Result{Category: "Word Documents", MIME: mts, Label: "ODT document", Reason: "ZIP container: OpenDocument text"}
				case strings.Contains(mts, "opendocument.spreadsheet"):
					return Result{Category: "Spreadsheets", MIME: mts, Label: "ODS spreadsheet", Reason: "ZIP container: OpenDocument spreadsheet"}
				case strings.Contains(mts, "opendocument.presentation"):
					return Result{Category: "Presentations", MIME: mts, Label: "ODP presentation", Reason: "ZIP container: OpenDocument presentation"}
				}
			}
		}
	}

	switch {
	case hasWord:
		return Result{Category: "Word Documents", MIME: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Label: "Word DOCX", Reason: "ZIP container: word/ entries"}
	case hasXL:
		return Result{Category: "Spreadsheets", MIME: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", Label: "Excel XLSX", Reason: "ZIP container: xl/ entries"}
	case hasPPT:
		return Result{Category: "Presentations", MIME: "application/vnd.openxmlformats-officedocument.presentationml.presentation", Label: "PowerPoint PPTX", Reason: "ZIP container: ppt/ entries"}
	case hasEPUB:
		return Result{Category: "eBooks", MIME: "application/epub+zip", Label: "EPUB eBook", Reason: "ZIP container: epub mimetype"}
	case hasAndroid:
		return Result{Category: "Applications & Archives", MIME: "application/vnd.android.package-archive", Label: "Android APK", Reason: "ZIP container: AndroidManifest.xml"}
	case hasManifest:
		return Result{Category: "Applications & Archives", MIME: "application/java-archive", Label: "Java JAR", Reason: "ZIP container: META-INF/MANIFEST.MF"}
	default:
		return Result{Category: "Applications & Archives", MIME: "application/zip", Label: "ZIP archive", Reason: "magic bytes: PK ZIP header"}
	}
}

func detectText(buf []byte) (Result, bool) {
	// Strip UTF-8 BOM if present.
	buf = bytes.TrimPrefix(buf, []byte("\xef\xbb\xbf"))
	trimmed := strings.TrimSpace(string(buf))
	if trimmed == "" {
		return Result{}, false
	}

	lower := strings.ToLower(trimmed)

	// Shebang detection for extensionless scripts.
	if strings.HasPrefix(trimmed, "#!") {
		firstLine := trimmed
		if idx := strings.IndexAny(trimmed, "\r\n"); idx > 0 {
			firstLine = trimmed[:idx]
		}
		if len(firstLine) > 48 {
			firstLine = firstLine[:48]
		}
		return Result{Category: "Code & Scripts", MIME: "text/x-script", Label: "Executable script", Reason: "shebang: " + firstLine}, true
	}

	if strings.HasPrefix(lower, "<!doctype html") || strings.HasPrefix(lower, "<html") {
		return Result{Category: "Web Files", MIME: "text/html", Label: "HTML document", Reason: "content: HTML doctype/root"}, true
	}
	if strings.HasPrefix(lower, "<svg") || (strings.HasPrefix(lower, "<?xml") && strings.Contains(lower, "<svg")) {
		return Result{Category: "Images", MIME: "image/svg+xml", Label: "SVG vector image", Reason: "content: <svg> root"}, true
	}
	if strings.HasPrefix(lower, "<?xml") {
		return Result{Category: "Data & Config", MIME: "application/xml", Label: "XML document", Reason: "content: <?xml header"}, true
	}
	if strings.HasPrefix(trimmed, "BEGIN:VCALENDAR") {
		return Result{Category: "Calendar & Contacts", MIME: "text/calendar", Label: "iCalendar", Reason: "content: BEGIN:VCALENDAR"}, true
	}
	if strings.HasPrefix(trimmed, "BEGIN:VCARD") {
		return Result{Category: "Calendar & Contacts", MIME: "text/vcard", Label: "vCard contact", Reason: "content: BEGIN:VCARD"}, true
	}
	if (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) && json.Valid([]byte(trimmed)) {
		return Result{Category: "Data & Config", MIME: "application/json", Label: "JSON data", Reason: "content: valid JSON"}, true
	}
	if strings.HasPrefix(trimmed, "---\n") || strings.HasPrefix(trimmed, "---\r\n") {
		return Result{Category: "Data & Config", MIME: "application/yaml", Label: "YAML document", Reason: "content: YAML frontmatter"}, true
	}

	return Result{}, false
}

// IsLikelyBinary reports whether buf looks like binary content rather than UTF-8 text.
func IsLikelyBinary(buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	nonPrint := 0
	for _, b := range buf {
		if b == 0 {
			return true
		}
		if b < 0x09 || (b >= 0x0e && b <= 0x1f) || b == 0x7f {
			nonPrint++
		}
	}
	return float64(nonPrint)/float64(len(buf)) > 0.30
}
