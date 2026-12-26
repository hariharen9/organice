<div align="center">

  <img src=".github/banner.png" alt="Organice Banner" width="720" style="max-width: 100%; border-radius: 12px;" />

  # ⚡ ORGANICE v1

  ### **Plan-First, Magic-Byte Accurate, AI-Ready Terminal File Organizer**
  *100% offline. Zero telemetry. Inspect every decision before a single file moves.*

  <p align="center">
    <img src="https://img.shields.io/badge/Go-1.24+-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go Version" />
    <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20macOS%20%7C%20Linux-6366F1?style=for-the-badge" alt="Cross-Platform" />
    <img src="https://img.shields.io/badge/AI-Offline%20Ollama%20%2B%20Cache-8B5CF6?style=for-the-badge" alt="Offline AI" />
    <img src="https://img.shields.io/badge/UI-Charm%20Bubbletea-EC4899?style=for-the-badge" alt="TUI" />
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-10B981?style=for-the-badge" alt="MIT License" /></a>
  </p>

</div>

---

## Why Organice v1?

Organice separates **planning** from **execution**:

1. **Zero-mutation Plan first** — scan, classify, deduplicate, and reserve collision-free destinations *without touching disk*.
2. **Interactive Plan Review TUI** — inspect every file's exact destination, method badge (`RULE`, `EXT`, `GLOB`, `REGX`, `MIME`, `PAT`, `HEUR`, `AI`), confidence, reason, SHA-256, duplicates, and collision renames. Filter, search, skip, reassign categories, or toggle Copy/Move before executing.
3. **Bulletproof Safety & Real Verification** — atomic temp-file + fsync + rename writes, race-free destination reservation, strict SHA-256 verification (copy) and size/hash verification (move), plus crash-safe incremental undo journaling (`~/.organice/history.json`).
4. **Honest AI Telemetry** — async Ollama probe with clear status (never fails silently), persistent content-hash classification cache, and automatic secret/credential redaction (`.env`, `*.key`, `*.pem`, `id_rsa`, `*credential*`, `*secret*`, `*token*`).

---

## 5-Stage Classification Cascade

```mermaid
flowchart TD
    A["Discovered File"] --> S1{"1. Custom Rules"}
    S1 -->|"match"| D["Decision + Exact Reason"]
    S1 -->|"no"| S2{"2. Compound Extension / Glob / Regex"}
    S2 -->|"match (.tar.gz, .d.ts, .pdf, ...)"| D
    S2 -->|"no"| S3{"3. Magic Bytes / Container / Shebang"}
    S3 -->|"match (%PDF, PNG, DOCX/XLSX ZIP, #!...)"| D
    S3 -->|"no"| S4{"4. Patterns & Filename Heuristics"}
    S4 -->|"always active (even offline)"| D
    S4 -->|"no"| S5{"5. Local AI (Ollama + SHA-256 Cache)"}
    S5 -->|"confident"| D
    S5 -->|"offline / low confidence"| O["Other"]
```

- **Always accurate even without AI**: Stages 1–4 (including ZIP container inspection for `.docx`/`.xlsx`/`.pptx`/`.epub`/`.jar`/`.apk` and shebang detection) run completely offline with zero LLM required.
- **Full transparency**: Run `organice explain <file>` to inspect every stage step-by-step.

---

## Fast Two-Phase Deterministic Deduplication

1. **Group by exact byte size** — unique-sized files are never hashed.
2. **Optional existing-output comparison** (`--dedup-existing`).
3. **Parallel partial hash** (size + head 64 KiB + tail 64 KiB) for same-size buckets.
4. **Parallel full streaming SHA-256** only for partial-hash collisions.
5. **Deterministic winner selection** — pre-existing output file > clean name (prefers `report.pdf` over `report (1).pdf`) > oldest modified time > shortest path.

Duplicate modes:
- `move` (default): moves duplicates into `Duplicates/` (fully undoable).
- `symlink`: replaces duplicates with symlinks pointing to the *final* destination of the kept original (Unix/macOS).
- `skip`: leaves duplicates untouched and skips copying/moving them.

---

## Quick Start

```bash
# Download a pre-built binary from GitHub Releases:
# https://github.com/hariharen9/organice/releases/latest

# Or build from source
go build -ldflags "-s -w -X main.version=v1.0.0" -o organice ./cmd/organice

# Or install via scripts
.\install.ps1      # Windows (PowerShell)
./install.sh       # macOS / Linux
make install       # Makefile
```

### Common Commands

```bash
# Interactive Plan Review (safe copy mode by default)
organice run ~/Downloads

# Skip review prompt & move recursively
organice run ~/Downloads --recursive --move --yes

# Preview plan only without modifying anything
organice run ~/Downloads --plan
organice run ~/Downloads --plan --json

# Headless / scriptable execution with CSV or JSON report
organice run ~/Downloads --no-tui --move --report report.csv
organice run ~/Downloads --no-tui --json

# Date-based destination folders
organice run ~/Photos --template "{category}/{year}/{month}" --move

# Explain step-by-step how a file is classified
organice explain ~/Downloads/mystery_backup

# Manage configuration
organice config init
organice config check
organice config show

# History & Undo (latest or specific session ID)
organice sessions
organice undo --dry-run
organice undo
organice undo <session-id>
```

### Interactive Plan Review Keys

| Key | Action |
| :--- | :--- |
| `↑` / `↓` or `j` / `k` | Navigate files & inspect details |
| `1`–`6` | Filter: All / AI / Dups / Collisions / Other / Skipped |
| `/` | Live search by filename, category, method, or reason |
| `Space` | Toggle skip/include for highlighted file |
| `c` | Cycle target category for highlighted file |
| `m` | Toggle `COPY` ↔ `MOVE` mode live (recomputes paths) |
| `Enter` | Approve & execute plan |
| `q` / `Esc` | Cancel safely (zero files touched) |

### Post-Run Summary Keys

| Key | Action |
| :--- | :--- |
| `e` | Export timestamped JSON + CSV reports |
| `l` | Toggle scrollable log/warning/error viewer |
| `u` | Undo this session immediately |
| `q` / `Enter` | Exit |

---

## CLI Reference

```text
Commands:
  run [directory]   Scan, plan, review, and organize files
  explain <file>    Trace all 5 classification stages for a file
  config init       Write a starter .organice.yaml
  config check      Validate active config
  config show       Print effective merged config as YAML
  sessions          List recorded sessions (supports --json)
  undo [id]         Reverse latest or specified session (supports --dry-run)
  completion        Generate shell completions (bash, zsh, fish, powershell)

Global Flags:
      --config string       Path to custom YAML config file
      --dedup string        Duplicate handling: move | symlink | skip
      --dedup-existing      Also deduplicate against existing files in output dir
      --dry-run             Preview changes without modifying files
      --exclude strings     Exclude filenames matching glob patterns
      --include strings     Only include filenames matching glob patterns
      --include-hidden      Include dotfiles (still respects ignore list)
  -m, --move                Move files instead of copying
      --no-ai               Disable local AI classification
      --no-verify           Skip post-operation integrity verification
      --output-dir string   Organize into a separate destination directory
  -r, --recursive           Scan subdirectories recursively
      --template string     Destination template (e.g. "{category}/{year}/{month}")
  -v, --verbose             Enable debug logging
      --workers int         Concurrent worker count (0 = CPU count)
```

---

## Configuration (`.organice.yaml`)

See [`.organice.yaml.example`](.organice.yaml.example) for a full documented template. Config lookup order: `--config` > `./.organice.yaml` > `~/.config/organice/config.yaml`.

Built-in defaults include **17 categories** (plus `Directories`, `Duplicates`, and `Other`), compound extensions (`.tar.gz`, `.d.ts`, `.env.local`, etc.), priority custom rules, pointer-safe boolean overrides (`verify: false` works as expected), and strict validation.

---

## Development

```bash
go vet ./...
go test -v ./...        # add -race on Linux/macOS
go build -o organice ./cmd/organice
```

## License

MIT — see [`LICENSE`](LICENSE).
