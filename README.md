<div align="center">

  <img src=".github/banner.png" alt="Organice Banner" width="720" style="max-width: 100%; border-radius: 12px; box-shadow: 0 10px 30px rgba(0,0,0,0.3);" />

  # ⚡ O R G A N I C E

  ### **The Hyper-Fast, AI-Powered Terminal File Organizer**
  *Turn digital chaos into pristine structure in seconds. 100% Offline. Zero telemetry. Bulletproof safety.*

  <p align="center">
    <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.21+-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go Version" /></a>
    <a href="#-installation"><img src="https://img.shields.io/badge/Platform-Windows%20%7C%20macOS%20%7C%20Linux-6366F1?style=for-the-badge&logo=linux&logoColor=white" alt="Cross-Platform" /></a>
    <a href="#-4-stage-intelligence-cascade"><img src="https://img.shields.io/badge/AI-100%25%20Offline%20(Ollama)-8B5CF6?style=for-the-badge&logo=ollama&logoColor=white" alt="Offline AI" /></a>
    <a href="https://charm.sh"><img src="https://img.shields.io/badge/UI-Charm%20Bubbletea-EC4899?style=for-the-badge&logo=terminal&logoColor=white" alt="TUI" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-10B981?style=for-the-badge" alt="MIT License" /></a>
  </p>

  <p align="center">
    <a href="#-why-organice">Why Organice</a> •
    <a href="#-key-features">Features</a> •
    <a href="#-installation">Installation</a> •
    <a href="#-quick-start">Quick Start</a> •
    <a href="#-4-stage-intelligence-cascade">How AI Works</a> •
    <a href="#-cli-reference">CLI Reference</a> •
    <a href="#-configuration">Configuration</a>
  </p>

</div>

---

## 🌪️ The Problem: Your Files Are a Warzone

Let’s be honest: your `~/Downloads` and `~/Desktop` folders look like a digital explosion.

Thousands of loose files pile up with confusing names:
- `IMG_4821.jpg` sitting next to `Q4_Financial_Report_FINAL_v3.pdf`
- An extensionless file named `resume_backup` that you can't open
- 15 duplicate `.zip` downloads eating tens of gigabytes of SSD storage
- `Makefile`, `Dockerfile`, `.env.production`, and random python scripts scattered everywhere

Traditional file organizers rely on **crude shell scripts** that blindly check extensions, crash on filename collisions, break on symlinks, and offer **zero undo protection**.

**Organice changes everything.** It combines concurrent Go worker pipelines, SHA-256 deduplication, atomic file operations, and **local AI intelligence** into a single, gorgeous terminal experience.

---

## ⚡ The Organice Transformation

```
📂 ~/Downloads (Before: Chaos)             ✨ ~/Downloads (After: Pristine Order)
├── IMG_4821.jpg                          ├── 🖼️ Images/
├── screenshot_2026_08_31.png             │   ├── IMG_4821.jpg
├── Q4_Financial_Report_FINAL_v3.pdf       │   └── screenshot_2026_08_31.png
├── contract_draft.docx                   ├── 📕 PDF Documents/
├── backup.tar.gz                         │   └── Q4_Financial_Report_FINAL_v3.pdf
├── Dockerfile                            ├── 📝 Word Documents/
├── revenue_data.csv                      │   └── contract_draft.docx
├── song_master.wav                       ├── 📦 Applications & Archives/
├── resume_backup        [No extension]   │   └── backup.tar.gz
├── invoice_copy.pdf     [Duplicate]      ├── 💻 Code & Scripts/
└── notes.md                              │   └── Dockerfile
                                          ├── 📊 Spreadsheets/
                                          │   └── revenue_data.csv
                                          ├── 🎵 Audio/
                                          │   └── song_master.wav
                                          ├── 📄 Documents & Text/
                                          │   ├── resume_backup     🧠 (AI classified)
                                          │   └── notes.md
                                          └── ♻️ Duplicates/
                                              └── invoice_copy.pdf  🛡️ (SHA-256 deduped)
```

---

## 💎 Why Organice? (Feature Matrix)

| Feature | ⚡ Organice | 🐚 Dumb Bash Scripts | 🐍 Generic Python Scripts | ☁️ Cloud Tools |
| :--- | :---: | :---: | :---: | :---: |
| **Speed** | **Instant** (Parallel Go Goroutines) | Slow (Sequential) | Moderate (GIL bottleneck) | Laggy (Network bound) |
| **AI Classification** | **100% Local & Private** (Ollama) | ❌ None | ⚠️ Paid API keys required | ⚠️ Sends data to cloud |
| **Terminal UI** | **Stunning Live TUI** (Bubbletea) | ❌ Raw stdout | ❌ Basic text logs | ❌ Browser GUI only |
| **Safety & Atomic Writes**| **Temp file + Atomic Rename** | ❌ Fragile `mv` | ❌ Partial file risk | ⚠️ Sync conflicts |
| **Integrity Check** | **SHA-256 Hash Verification** | ❌ None | ❌ None | ❌ Unknown |
| **Duplicate Handling** | **Hash-Based Auto-Dedup** | ❌ Overwrites files | ⚠️ Basic filename check | ❌ Manual |
| **One-Command Undo** | **Time-Travel JSON Ledger** | ❌ Destructive / Irreversible | ❌ None | ⚠️ Complex trash bins |
| **Collision Safe** | **Auto-Renames** (`file_1.pdf`) | ❌ Overwrites silently | ⚠️ Often errors | ⚠️ Appends numbers |

---

## 🚀 Key Highlights

<table width="100%">
<tr>
<td width="50%" valign="top">

### ⚡ Blazing Concurrent Pipeline
Powered by Go worker pools and non-blocking streaming channels. Organize **tens of thousands of files** in under two seconds without memory bloat or pipeline stalls.

### 🧠 100% Local Offline AI
Ambiguous file? Missing extension? Organice connects to your local **Ollama** instance (`llama3.2`, `mistral`, `deepseek`, etc.) to classify content previews. **Zero cloud calls. Zero telemetry.**

### 🎨 State-of-the-Art Terminal UI
Live multi-stage progress bars, real-time dynamic width adaptation, animated spinners, category summary breakdowns, and interactive confirm prompts built on **Charmbracelet Lipgloss & Bubbletea**.

</td>
<td width="50%" valign="top">

### 🛡️ Bulletproof Zero-Data-Loss Safety
Atomic copy-then-rename guarantees that power cuts or process kills never leave corrupt files. Every operation is verified with **SHA-256 integrity checksums**.

### 🔁 Smart SHA-256 Deduplication
Identical files with different names are detected instantly. Automatically isolate duplicates into a dedicated folder, symlink them, or skip them to reclaim precious SSD space.

### 🕒 Time-Travel Transaction Ledger
Every organize run is recorded in a persistent, atomic JSON ledger (`~/.organice/history.json`). Regret a move? Run `organice undo` to instantly restore everything to its exact original location.

</td>
</tr>
</table>

---

## 🖥️ Live Terminal Interface

```text
 ╔═══════════════════════════════════════╗
 ║   ⚡ O R G A N I C E  v2            ║
 ║   Smart File Organizer               ║
 ╚═══════════════════════════════════════╝

  📂 Source: /Users/alex/Downloads
  📁 Output: /Users/alex/Downloads
  ⚠ DRY RUN  ⇄ MOVE  🧠 AI  ↻ RECURSIVE

  Scanned      ████████████████████████████████████████ 100% (1,482/1,482)
  Categorized  ████████████████████████████████████████ 100% (1,482/1,482)
  Copied       ████████████████████████████████████████ 100% (1,482/1,482)
  Verified     ████████████████████████████████████████ 100% (1,482/1,482)

  ► data_export_final.csv  →  Spreadsheets

  ╭────────────────────────────────────────────────────────────╮
  │                                                            │
  │  ✓ Files organized successfully                            │
  │                                                            │
  │  Category                          Files        Size       │
  │  ────────────────────────────────────────────────────────  │
  │  🖼️ Images                            542      2.4 GB       │
  │  📕 PDF Documents                     314      1.1 GB       │
  │  📦 Applications & Archives           210      4.8 GB       │
  │  💻 Code & Scripts                    184     32.4 MB       │
  │  📄 Documents & Text                  112     18.2 MB       │
  │  📊 Spreadsheets                       64     84.1 MB       │
  │  🎬 Videos                             38      9.2 GB       │
  │  🎵 Audio                              18    142.0 MB       │
  │  ────────────────────────────────────────────────────────  │
  │  TOTAL                              1,482     17.7 GB       │
  │                                                            │
  │  ⚠ 23 duplicates found and handled                         │
  │                                                            │
  ╰────────────────────────────────────────────────────────────╯

  Press any key to exit
```

---

## 🧠 4-Stage Intelligence Cascade

Organice categorizes files through a tiered classification cascade designed for extreme speed and precision:

```mermaid
flowchart TD
    A["Discovered File"] --> B{"1. Extension Match?"}
    B -->|"Yes: .pdf, .png, .mp4, etc."| Z1["Instant Category Match"]
    B -->|No| C{"2. Filename Pattern?"}
    C -->|"Yes: Makefile, Dockerfile"| Z2["Instant Pattern Match"]
    C -->|No| D{"3. Built-in Heuristics?"}
    D -->|"Yes: README, license, screenshots"| Z3["Instant Heuristic Match"]
    D -->|No| E{"4. Local LLM / Ollama?"}
    E -->|"Enabled & Available"| F["Inspect First 512 Bytes + Filename"]
    F --> G["Local LLM Classification"]
    G --> Z4["AI Categorized"]
    E -->|"Disabled or Offline"| H["Fallback to 'Other' Category"]

    style A fill:#1E293B,stroke:#6366F1,stroke-width:2px,color:#F8FAFC
    style Z1 fill:#064E3B,stroke:#10B981,stroke-width:2px,color:#F8FAFC
    style Z2 fill:#064E3B,stroke:#10B981,stroke-width:2px,color:#F8FAFC
    style Z3 fill:#064E3B,stroke:#10B981,stroke-width:2px,color:#F8FAFC
    style Z4 fill:#4C1D95,stroke:#8B5CF6,stroke-width:2px,color:#F8FAFC
    style H fill:#374151,stroke:#6B7280,stroke-width:2px,color:#F8FAFC
```

1. **Extension Matching (O(1))** — Sub-millisecond lookup against 100+ built-in file formats.
2. **Filename Patterns** — Matches exact developer conventions like `Dockerfile`, `Makefile`, `Gemfile`, `Pipfile`.
3. **Smart Heuristics** — Regex & token heuristics detect screenshots (`screen shot *`, `img_*`), licenses, and configs.
4. **Local LLM via Ollama** — Reads file headers and metadata safely to classify ambiguous files offline with zero data leakage.

---

## 📦 Installation

Organice is distributed as a single standalone, high-performance binary with zero external runtime dependencies.

### 🌟 Quick Automated Install (Recommended)

#### Windows (PowerShell)
```powershell
# Installs to ~/.organice/bin, builds from source, and adds to User PATH
.\install.ps1
```

#### macOS & Linux (Makefile or Shell Script)
```bash
# Using Makefile
make install

# Or using standalone bash script
chmod +x ./install.sh && ./install.sh
```

---

### 🔨 Manual Build / Go Install

```bash
# Go Install directly from repository
go install github.com/hariharen9/organice/cmd/organice@latest

# Or build manually from source
git clone https://github.com/hariharen9/organice.git
cd organice
go build -ldflags "-s -w" -o organice ./cmd/organice
```

---

### 🦙 Optional: Enable Local AI with Ollama

Organice works out of the box without AI. To enable intelligent deep classification for extensionless files:

1. Install [Ollama](https://ollama.com)
2. Pull any compact model (e.g., Llama 3.2 or Mistral):
   ```bash
   ollama pull llama3.2
   ```
3. That’s it! Organice will automatically detect Ollama when running.

---

## 🎯 Quick Start Guide

### 1. Preview Without Modifying Anything (`--dry-run`)
Always test safely first! Dry-run simulates the entire scan, categorization, and deduplication with zero disk writes:
```bash
organice run ~/Downloads --dry-run
```

### 2. Organize with Move Mode (Fast & Clean)
Moves files directly into their respective category folders instead of copying:
```bash
organice run ~/Downloads --move
```

### 3. Organize Subdirectories Recursively (`-r`)
Organize files throughout deep nested directory trees:
```bash
organice run ~/Projects/MessyFolder --recursive --move
```

### 4. Organize Into a Separate Destination (`--output-dir`)
Keep your source folder untouched or organize directly into an external SSD:
```bash
organice run ~/Downloads --output-dir ~/OrganizedVault --move
```

### 5. Browse Session History & Time Travel
View all previous operations with timestamps and file tallies:
```bash
organice sessions
```

### 6. Undo Everything Instantly
One command rolls back the last organize session, moving every file back to its exact origin:
```bash
organice undo
```

---

## 🔧 CLI Command & Flag Reference

```text
Usage:
  organice [command]

Available Commands:
  run [directory]   Scan, categorize, and organize target directory (default: current dir)
  sessions          List all recorded organize sessions in history
  undo              Reverse the most recent organize operation
  help              Help about any command

Global Flags:
      --config string       Path to custom YAML config file (default: .organice.yaml)
      --dry-run             Preview all actions without modifying or moving files
  -m, --move                Move files instead of copying (faster, no leftover originals)
      --no-ai               Disable local AI classification entirely
      --output-dir string   Organize files into a distinct destination directory
  -r, --recursive           Scan subdirectories recursively
  -v, --verbose             Enable detailed debug logs via slog
      --workers int         Number of concurrent worker goroutines (default: CPU core count)
      --version             Display version and build information
```

---

## ⚙️ Configuration (`.organice.yaml`)

Organice uses a smart **merge configuration engine**. Custom rules defined in `.organice.yaml` (in current working directory) or `~/.config/organice/config.yaml` (global) **extend** the built-in defaults rather than wiping them out.

```yaml
# ~/.config/organice/config.yaml or ./.organice.yaml

# 1. Custom Categories (Merged with built-in defaults)
categories:
  "Design Assets":
    extensions: [.fig, .sketch, .psd, .ai, .xd, .blend]
    patterns: ["Wireframe", "Mockup"]
    
  "3D & CAD":
    extensions: [.stl, .obj, .step, .gcode, .fbx]

  # Override or extend existing categories:
  Images:
    extensions: [.png, .jpg, .jpeg, .webp, .gif, .svg, .heic, .avif, .raw]

# 2. Ignored Files & Directories
ignore:
  - ".DS_Store"
  - "Thumbs.db"
  - "desktop.ini"
  - ".git"
  - "node_modules"
  - "__pycache__"
  - ".venv"

# 3. Offline Local AI Settings
ai:
  enabled: true
  model: "llama3.2"                  # Any Ollama model: llama3.2, mistral, qwen2.5
  endpoint: "http://localhost:11434"
  timeout: 15s

# 4. Engine Tuning
engine:
  workers: 0                         # 0 = Auto-detect CPU cores
  dedup: "move"                      # "move" | "skip"
  verify: true                       # SHA-256 post-operation validation
  dry_run: false
  move: false                        # Default to safe copy mode
  recursive: false                   # Scan subfolders recursively
```

---

## 📂 18 Built-In Categories & 100+ Formats

Organice recognizes virtually every standard file type out of the box:

| Category | Representative Extensions & Patterns |
| :--- | :--- |
| 📦 **Applications & Archives** | `.zip` `.tar` `.gz` `.tgz` `.rar` `.7z` `.dmg` `.exe` `.deb` `.rpm` `.iso` `.jar` |
| 📕 **PDF Documents** | `.pdf` |
| 📝 **Word Documents** | `.docx` `.doc` `.odt` `.rtf` |
| 📊 **Spreadsheets** | `.xlsx` `.xls` `.csv` `.ods` `.tsv` |
| 📽️ **Presentations** | `.pptx` `.ppt` `.key` `.odp` |
| 🖼️ **Images** | `.png` `.jpg` `.jpeg` `.webp` `.gif` `.svg` `.heic` `.avif` `.tiff` `.bmp` `.raw` |
| 🎬 **Videos** | `.mp4` `.mov` `.avi` `.mkv` `.webm` `.flv` `.m4v` `.wmv` |
| 🎵 **Audio** | `.mp3` `.wav` `.flac` `.aac` `.ogg` `.m4a` `.wma` `.aiff` |
| 💻 **Code & Scripts** | `.go` `.py` `.js` `.ts` `.rs` `.c` `.cpp` `.java` `.sh` `.ps1` + `Makefile` `Dockerfile` |
| ⚙️ **Data & Config** | `.json` `.yaml` `.yml` `.xml` `.toml` `.env` `.ini` `.conf` `.sql` |
| 📄 **Documents & Text** | `.txt` `.md` `.log` `.tex` `.rst` + `README` `LICENSE` `CHANGELOG` |
| 🌐 **Web Files** | `.html` `.htm` `.css` `.scss` `.sass` `.less` |
| 🔤 **Fonts** | `.ttf` `.otf` `.woff` `.woff2` `.eot` |
| 🗄️ **Databases** | `.db` `.sqlite` `.sqlite3` `.sql` `.mdb` |
| 🎨 **Design Files** | `.psd` `.ai` `.sketch` `.fig` `.xd` `.indd` |
| 📚 **eBooks** | `.epub` `.mobi` `.azw` `.azw3` `.fb2` |
| 📅 **Calendar & Contacts**| `.ics` `.vcf` `.vcard` |
| 📁 **Directories** | Uncategorized subfolders (when non-recursive) |

---

## 🛡️ Safety & Architecture Blueprint

```text
┌────────────────────────────────────────────────────────────────────────┐
│                          ORGANICE CLI ENGINE                           │
└──────────────────────────────────┬─────────────────────────────────────┘
                                   │
                                   ▼
                   ┌───────────────────────────────┐
                   │        Directory Scanner      │ ◄── Respects .ignore & skips category folders
                   └───────────────┬───────────────┘
                                   │
                                   ▼
                   ┌───────────────────────────────┐
                   │    SHA-256 Deduplication      │ ◄── Detects exact byte-for-byte duplicates
                   └───────────────┬───────────────┘
                                   │
                                   ▼
                   ┌───────────────────────────────┐
                   │  4-Stage Intelligence Cascade │ ◄── Extension ➔ Pattern ➔ Heuristic ➔ AI
                   └───────────────┬───────────────┘
                                   │
                                   ▼
                   ┌───────────────────────────────┐
                   │   Atomic WorkerPool (Copy/Move)│ ◄── Safe temp file write + atomic rename
                   └───────────────┬───────────────┘
                                   │
                                   ▼
                   ┌───────────────────────────────┐
                   │   SHA-256 Post-Verification   │ ◄── Byte-match check before finalizing
                   └───────────────┬───────────────┘
                                   │
                                   ▼
                   ┌───────────────────────────────┐
                   │  Atomic Transaction Ledger    │ ◄── Writes undo session to history.json
                   └───────────────────────────────┘
```

- **Atomic File Operations**: Organice never writes directly to a destination file. It streams into a temporary hidden file first, checks buffer flush integrity, and atomically renames.
- **Context Cancellation**: Pressing `q` or `Ctrl+C` immediately halts all background goroutines cleanly without leaving dangling temp files.
- **Safety Collision Resolver**: If `invoice.pdf` already exists in the destination, Organice seamlessly resolves it to `invoice_1.pdf`, `invoice_2.pdf`, preventing silent overwrites.

---

## 🤝 Contributing

Contributions make open-source magical! We welcome pull requests, bug reports, and suggestions.

```bash
# 1. Fork & clone repository
git clone https://github.com/hariharen9/organice.git
cd organice

# 2. Run tests and static analysis
make test
make vet

# 3. Test build
make build
```

---

## 📜 License

Distributed under the **MIT License**. See [`LICENSE`](LICENSE) for more details.

<div align="center">
  <br/>
  <strong>⚡ Stop drowning in messy files. Let Organice organize your digital world.</strong>
  <br/><br/>
  Crafted with ❤️ by <a href="https://github.com/hariharen9">Hariharen</a>
</div>
