package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/organice/internal/ai"
	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/state"
	"github.com/hariharen9/organice/internal/tui"
)

var (
	version   = "dev"
	cfgFile   string
	dryRun    bool
	noAI      bool
	workers   int
	moveMode  bool
	verbose   bool
	recursive bool
	outputDir string
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "organice",
		Short: "⚡ Organice — Smart File Organizer with AI",
		Long: `Organice is a production-grade, concurrent file organizer with
local AI capabilities and a stunning Terminal UI.

It categorizes, deduplicates, and organizes your files intelligently
using extension matching, filename heuristics, and an optional
local LLM via Ollama — all offline, all private.`,
		Version: version,
	}

	// Global flags
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default: .organice.yaml)")
	rootCmd.PersistentFlags().BoolVar(&dryRun, "dry-run", false, "preview changes without modifying files")
	rootCmd.PersistentFlags().BoolVar(&noAI, "no-ai", false, "disable AI classification")
	rootCmd.PersistentFlags().IntVar(&workers, "workers", 0, "number of concurrent workers (default: CPU count)")
	rootCmd.PersistentFlags().BoolVar(&moveMode, "move", false, "move files instead of copying")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable verbose/debug output")
	rootCmd.PersistentFlags().BoolVarP(&recursive, "recursive", "r", false, "scan subdirectories recursively")
	rootCmd.PersistentFlags().StringVar(&outputDir, "output-dir", "", "organize files into a separate output directory")

	// Subcommands
	rootCmd.AddCommand(runCmd())
	rootCmd.AddCommand(undoCmd())
	rootCmd.AddCommand(listSessionsCmd())

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func setupLogger() {
	level := slog.LevelWarn
	if verbose {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: level,
	})))
}

func runCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "run [directory]",
		Short: "Organize files in the target directory",
		Long: `Scan, categorize, and organize files into category folders.

By default, operates on the current directory. Pass a path to target
a different directory.

Examples:
  organice run                        # organize current directory
  organice run ~/Downloads            # organize Downloads
  organice run --dry-run              # preview without changes
  organice run --move                 # move instead of copy
  organice run --no-ai                # disable AI classification
  organice run --recursive            # include subdirectories
  organice run --output-dir ~/Sorted  # organize into separate folder`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			setupLogger()

			// Load config
			cfg, err := config.Load(cfgFile)
			if err != nil {
				return fmt.Errorf("loading config: %w", err)
			}

			// Apply CLI flag overrides
			if dryRun {
				cfg.Engine.DryRun = true
			}
			if noAI {
				cfg.AI.Enabled = false
			}
			if workers > 0 {
				cfg.Engine.Workers = workers
			}
			if moveMode {
				cfg.Engine.MoveMode = true
			}
			if recursive {
				cfg.Engine.Recursive = true
			}
			// Validate worker count
			if cfg.Engine.Workers < 1 {
				cfg.Engine.Workers = runtime.NumCPU()
			}

			// Determine target directory
			targetDir, err := resolveDirectory(args)
			if err != nil {
				return err
			}

			// Determine output directory
			resolvedOutputDir := targetDir
			if outputDir != "" {
				resolvedOutputDir, err = filepath.Abs(outputDir)
				if err != nil {
					return fmt.Errorf("resolving output-dir: %w", err)
				}
				if err := os.MkdirAll(resolvedOutputDir, 0o755); err != nil {
					return fmt.Errorf("creating output-dir %s: %w", resolvedOutputDir, err)
				}
			}

			// Set up AI client
			var aiClient *ai.Client
			if cfg.AI.Enabled {
				aiClient = ai.NewClient(cfg.AI.Endpoint, cfg.AI.Model, cfg.AI.Timeout)
			}

			// Launch TUI
			app := tui.NewApp(cfg, targetDir, resolvedOutputDir, aiClient)
			p := tea.NewProgram(app, tea.WithAltScreen())
			if _, err := p.Run(); err != nil {
				return fmt.Errorf("running TUI: %w", err)
			}

			return nil
		},
	}
}

func undoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "undo",
		Short: "Undo the last organize operation",
		Long: `Reverses the most recent organize operation by restoring files
to their original locations. Supports --dry-run to preview.

Examples:
  organice undo                   # undo last operation
  organice undo --dry-run         # preview undo`,
		RunE: func(cmd *cobra.Command, args []string) error {
			setupLogger()

			result, err := state.Undo(dryRun)
			if err != nil {
				return fmt.Errorf("undo failed: %w", err)
			}

			if dryRun {
				fmt.Printf("🔍 DRY RUN — Would restore %d files\n", result.Restored)
			} else {
				fmt.Printf("✓ Restored %d files to their original locations\n", result.Restored)
				if result.Skipped > 0 {
					fmt.Printf("  ↷ %d files were already missing (skipped)\n", result.Skipped)
				}
			}

			if len(result.Errors) > 0 {
				fmt.Printf("⚠ %d errors occurred:\n", len(result.Errors))
				for _, e := range result.Errors {
					fmt.Printf("  - %v\n", e)
				}
			}

			return nil
		},
	}
}

func listSessionsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "sessions",
		Short: "List all recorded organize sessions",
		Long: `Displays a list of all organize sessions recorded in history,
including timestamps, target directories, and file counts.

Only the most recent session can be undone with 'organice undo'.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			history, err := state.NewHistory()
			if err != nil {
				return fmt.Errorf("loading history: %w", err)
			}

			sessions := history.AllSessions()
			if len(sessions) == 0 {
				fmt.Println("No organize sessions recorded yet.")
				fmt.Println("Run 'organice run' to get started.")
				return nil
			}

			fmt.Printf("📋 Organize History (%d sessions, newest first)\n\n", len(sessions))

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintf(w, "  #\tDate\t\tMode\tFiles\tDirectory\n")
			fmt.Fprintf(w, "  ─\t────\t\t────\t─────\t─────────\n")

			for i, s := range sessions {
				mode := "copy"
				if s.MoveMode {
					mode = "move"
				}
				marker := "  "
				if i == 0 {
					marker = "→ " // latest (undoable)
				}
				fmt.Fprintf(w, "%s%d\t%s\t%s\t%d\t%s\n",
					marker,
					len(sessions)-i,
					s.Timestamp.Format(time.RFC822),
					mode,
					len(s.Entries),
					s.TargetDir,
				)
			}
			w.Flush()

			fmt.Println()
			fmt.Println("  → = most recent (can be undone with 'organice undo')")
			return nil
		},
	}
}

// resolveDirectory resolves the target directory from CLI args.
func resolveDirectory(args []string) (string, error) {
	if len(args) == 0 {
		dir, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("getting current directory: %w", err)
		}
		return dir, nil
	}

	// Use filepath.Abs to properly resolve relative and absolute paths on all platforms
	dir, err := filepath.Abs(args[0])
	if err != nil {
		return "", fmt.Errorf("resolving path %s: %w", args[0], err)
	}

	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("target directory %s: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}

	return dir, nil
}
