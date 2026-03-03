<p align="center">
  <img src=".github/banner.png" alt="Organice" width="600" />
</p>

<p align="center">
  <strong>⚡ Hyper-fast, AI-powered file organizer for your terminal</strong>
</p>

<p align="center">
  <a href="#installation"><img src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" alt="Platform" /></a>
  <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.21+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" /></a>
  <a href="https://github.com/hariharen9/organice/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-green?style=flat-square" alt="License" /></a>
  <a href="#offline-ai"><img src="https://img.shields.io/badge/AI-100%25%20Offline-purple?style=flat-square" alt="AI Offline" /></a>
</p>

<br/>

<p align="center">
  <em>Tame thousands of chaotic files in seconds. No cloud. No subscriptions. Just pure local intelligence.</em>
</p>

---

## ✨ Why Organice?

Your `~/Downloads` folder is a warzone. You've got `IMG_4382.jpg` living next to `Q4_Report_FINAL_v3.pdf`, a Dockerfile, three unnamed `.zip` archives, and a file called `untitled` that could be literally anything.

**Organice** doesn't just sort by extension — it *understands* your files.

```
~/Downloads (chaos)                    ~/Downloads (organiced ⚡)
├── IMG_4382.jpg                       ├── 🖼️ Images/
├── Q4_Report_FINAL_v3.pdf             │   └── IMG_4382.jpg
├── setup.dmg                          ├── 📕 PDF Documents/
├── data.csv                           │   └── Q4_Report_FINAL_v3.pdf
├── Dockerfile                         ├── 📦 Applications & Archives/
├── resume_backup                      │   └── setup.dmg
├── untitled                           ├── 📊 Spreadsheets/
├── notes.md                           │   └── data.csv
├── song.mp3                           ├── 💻 Code & Scripts/
├── meeting.ics                        │   └── Dockerfile
└── ... 200 more files                 ├── 📄 Documents & Text/
                                       │   ├── resume_backup  ← AI classified
                                       │   ├── untitled       ← AI classified
                                       │   └── notes.md
                                       ├── 🎵 Audio/
                                       │   └── song.mp3
                                       └── 📅 Calendar & Contacts/
                                           └── meeting.ics
```

---

## 🚀 Features

<table>
<tr>
<td width="50%">

### ⚡ Blazing Fast
Concurrent worker pools process files in parallel. Organize **tens of thousands of files** without breaking a sweat.

### 🧠 AI-Powered Classification
Files with no extension? Ambiguous names? Organice uses a **local LLM via Ollama** to intelligently classify them — completely offline.

### 🎨 Stunning Terminal UI
Live progress bars, animated spinners, keyboard-navigable prompts, and a beautiful summary table. Powered by [Charmbracelet](https://charm.sh).

</td>
<td width="50%">

### 🛡️ Safe by Default
`--dry-run` to preview, SHA-256 verification on every copy, collision-safe renaming (`file.pdf` → `file_1.pdf`), and a full **undo engine**.

### 🔁 Smart Deduplication
SHA-256 hash-based duplicate detection. Choose to move dupes, symlink them, or skip entirely — reclaim disk space instantly.

### ⚙️ Fully Configurable
Drop a `.organice.yaml` in any directory. Define custom categories, regex patterns, ignore lists, AI models, and worker counts.

</td>
</tr>
</table>

---

## 📦 Installation

### From Source

```bash
git clone https://github.com/hariharen9/organice.git
cd organice
go build -o organice ./cmd/organice
sudo mv organice /usr/local/bin/  # optional: install globally
```

### Prerequisites

- **Go 1.21+** — [install](https://go.dev/dl/)
- **Ollama** *(optional, for AI features)* — [install](https://ollama.com)

```bash
# Pull a model for AI classification (optional)
ollama pull llama3.2
```

---

## 🎯 Quick Start

```bash
# Organize your Downloads folder (dry run first!)
organice run ~/Downloads --dry-run

# Happy with the preview? Do it for real
organice run ~/Downloads

# Move files instead of copying
organice run ~/Downloads --move

# Undo everything instantly
organice undo
```

---

## 🖥️ Terminal UI Preview

```
 ╔═══════════════════════════════════════╗
 ║   ⚡ O R G A N I C E                ║
 ║   Smart File Organizer               ║
 ╚═══════════════════════════════════════╝

  Target: /Users/you/Downloads
  ⚠ DRY RUN MODE — no files will be modified

  Scanned      ████████████████████████████████████████ 100%  (847/847)
  Categorized  ████████████████████████████████████████ 100%  (847/847)
  Copied       ████████████████████████████████████████ 100%  (847/847)
  Verified     ████████████████████████████████████████ 100%  (847/847)

  ╭──────────────────────────────────────────────────────────╮
  │                                                          │
  │   🔍 DRY RUN — No files were modified                   │
  │                                                          │
  │   Category                        Files        Size      │
  │   ─────────────────────────────────────────────────      │
  │   🖼️ Images                         312      1.2 GB      │
  │   📕 PDF Documents                  156    890.4 MB      │
  │   📦 Applications & Archives        134      2.1 GB      │
  │   💻 Code & Scripts                  89     12.3 MB      │
  │   📄 Documents & Text                67      4.5 MB      │
  │   🎬 Videos                          43      8.7 GB      │
  │   🎵 Audio                           22    156.2 MB      │
  │   ❓ Other                           24      1.1 MB      │
  │   ──────────────────────────────────────────────────     │
  │   TOTAL                             847     13.1 GB      │
  │                                                          │
  │   ⚠ 12 duplicates found                                 │
  │                                                          │
  ╰──────────────────────────────────────────────────────────╯

  Press any key to exit
```

---

## 🧠 Offline AI — How It Works

Organice uses a **4-stage classification cascade**. Your data never leaves your machine.

```
File arrives
    │
    ▼
┌─────────────────────┐
│ 1. Extension Match  │──→ .pdf → "PDF Documents"     ✓ instant
└─────────┬───────────┘
          │ no match
          ▼
┌─────────────────────┐
│ 2. Pattern Match    │──→ "Makefile" → "Code"         ✓ instant
└─────────┬───────────┘
          │ no match
          ▼
┌─────────────────────┐
│ 3. Heuristic        │──→ "README" → "Documents"      ✓ instant
└─────────┬───────────┘
          │ no match
          ▼
┌─────────────────────┐
│ 4. Local LLM        │──→ reads 512 bytes + filename   ~1s
│    (Ollama)          │   returns JSON classification
└─────────────────────┘
```

> **No Ollama? No problem.** Organice works perfectly without AI — it just falls back to the "Other" category for truly ambiguous files. Use `--no-ai` to explicitly disable.

---

## ⚙️ Configuration

Drop a `.organice.yaml` in your project or `~/.config/organice/config.yaml` globally:

```yaml
categories:
  # Define your own categories
  "Design Assets":
    extensions: [.fig, .sketch, .psd, .ai, .xd]
  
  # Override defaults
  Documents:
    extensions: [.pdf, .docx, .doc, .txt, .md]
    patterns: ["README", "LICENSE", "CHANGELOG"]

ignore:
  - ".DS_Store"
  - "node_modules"
  - ".git"

ai:
  enabled: true
  model: "llama3.2"           # any Ollama model
  endpoint: "http://localhost:11434"
  timeout: 15s

engine:
  workers: 8                  # concurrent workers
  dedup: "move"               # "move" | "symlink" | "skip"
  verify: true                # SHA-256 post-copy check
```

---

## 🔧 CLI Reference

```
Usage:
  organice [command]

Available Commands:
  run         Organize files in the target directory
  undo        Undo the last organize operation
  help        Help about any command

Flags:
      --config string   Config file (default: .organice.yaml)
      --dry-run         Preview changes without modifying files
      --move            Move files instead of copying
      --no-ai           Disable AI classification
      --workers int     Number of concurrent workers (default: CPU count)
      --verbose         Enable verbose output
  -h, --help            Help for organice
  -v, --version         Version for organice
```

### Examples

```bash
# Basic organize (copies files, asks before deleting originals)
organice run

# Target a specific messy folder
organice run ~/Downloads

# See exactly what would happen first
organice run ~/Desktop --dry-run

# Move files (faster, no duplicates) 
organice run ~/Downloads --move

# Max performance with 16 workers
organice run ~/Downloads --workers 16

# No AI, just extension-based sorting
organice run --no-ai

# Regret everything? One command to undo
organice undo

# Preview undo before executing
organice undo --dry-run
```

---

## 🏗️ Architecture

```
                    ┌─────────────┐
                    │   CLI       │  cobra commands, flag parsing
                    │  cmd/       │  config loading
                    └──────┬──────┘
                           │
              ┌────────────┼────────────┐
              │            │            │
        ┌─────▼─────┐ ┌───▼────┐ ┌─────▼─────┐
        │   TUI     │ │ Config │ │   State   │
        │ bubbletea │ │  yaml  │ │  history  │
        │ lipgloss  │ │        │ │   undo    │
        └─────┬─────┘ └────────┘ └───────────┘
              │
        ┌─────▼──────────────────────────────┐
        │           Engine Pipeline          │
        │                                    │
        │  Scanner ──► Categorizer ──► Copier ──► Verifier
        │     │            │                 │
        │     │      ┌─────▼─────┐           │
        │     │      │    AI     │           │
        │     │      │  Ollama   │           │
        │     │      │ Heuristic │           │
        │     │      └───────────┘           │
        │     │                              │
        │  WorkerPool[T] — goroutines + channels
        └────────────────────────────────────┘
```

---

## 🛡️ Safety Features

| Feature | Description |
|---------|-------------|
| **Dry Run** | `--dry-run` previews all changes — zero bytes touched |
| **SHA-256 Verify** | Every copied file is hash-verified against the source |
| **Collision Safe** | `invoice.pdf` already exists? Auto-renamed to `invoice_1.pdf` |
| **Undo Engine** | Full operation ledger at `~/.organice/history.json` |
| **Smart Skip** | Ignores hidden files, system files, and category folders |
| **Dedup Control** | Choose: move dupes, symlink them, or skip entirely |

---

## 📂 Default Categories

Organice ships with **18 pre-configured categories** covering 100+ file extensions:

| Category | Extensions |
|----------|-----------|
| 📦 Applications & Archives | `.dmg` `.zip` `.tar` `.gz` `.rar` `.7z` `.iso` `.exe` `.deb` |
| 📕 PDF Documents | `.pdf` |
| 📝 Word Documents | `.docx` `.doc` `.odt` `.rtf` |
| 📊 Spreadsheets | `.xlsx` `.xls` `.csv` `.ods` |
| 📽️ Presentations | `.pptx` `.ppt` `.key` |
| 🖼️ Images | `.png` `.jpg` `.jpeg` `.webp` `.gif` `.svg` `.heic` `.raw` |
| 🎬 Videos | `.mp4` `.mov` `.avi` `.mkv` `.webm` |
| 🎵 Audio | `.mp3` `.wav` `.flac` `.aac` `.ogg` `.m4a` |
| 💻 Code & Scripts | `.go` `.py` `.js` `.ts` `.rs` `.sh` + `Makefile` `Dockerfile` |
| ⚙️ Data & Config | `.json` `.yaml` `.xml` `.toml` `.env` `.ini` |
| 📄 Documents & Text | `.txt` `.md` `.log` `.tex` + `README` `LICENSE` |
| 🌐 Web Files | `.html` `.css` `.scss` |
| 🔤 Fonts | `.ttf` `.otf` `.woff` `.woff2` |
| 🗄️ Databases | `.db` `.sqlite` `.sql` |
| 🎨 Design Files | `.psd` `.ai` `.sketch` `.fig` `.xd` |
| 📚 eBooks | `.epub` `.mobi` `.azw3` |
| 📅 Calendar & Contacts | `.ics` `.vcf` |

> All categories are fully customizable via `.organice.yaml`.

---

## 🤝 Contributing

Contributions are welcome! Whether it's a bug fix, new feature, or improved documentation.

```bash
git clone https://github.com/hariharen9/organice.git
cd organice
go build ./cmd/organice
go test ./...
```

---

## 📜 License

MIT © [Hariharen](https://github.com/hariharen9)

---

<p align="center">
  <strong>⚡ Stop organizing files manually. Let Organice think for you.</strong>
</p>
