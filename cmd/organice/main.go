package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/organice/internal/ai"
	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/state"
	"github.com/hariharen9/organice/internal/tui"
)

var (
	version  = "dev"
	cfgFile  string
	dryRun   bool
	noAI     bool
	workers  int
	moveMode bool
	verbose  bool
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
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "enable verbose output")

	// Subcommands
	rootCmd.AddCommand(runCmd())
	rootCmd.AddCommand(undoCmd())

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "run [directory]",
		Short: "Organize files in the target directory",
		Long: `Scan, categorize, and organize files into category folders.

By default, operates on the current directory. Pass a path to target
a different directory.

Examples:
  organice run                    # organize current directory
  organice run ~/Downloads        # organize Downloads
  organice run --dry-run          # preview without changes
  organice run --move             # move instead of copy
  organice run --no-ai            # disable AI classification`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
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

			// Determine target directory
			targetDir, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("getting current directory: %w", err)
			}
			if len(args) > 0 {
				targetDir = args[0]
				// Resolve relative paths
				if !isAbsolute(targetDir) {
					cwd, _ := os.Getwd()
					targetDir = cwd + "/" + targetDir
				}
			}

			// Validate target directory
			info, err := os.Stat(targetDir)
			if err != nil {
				return fmt.Errorf("target directory %s: %w", targetDir, err)
			}
			if !info.IsDir() {
				return fmt.Errorf("%s is not a directory", targetDir)
			}

			// Set up AI client
			var aiClient *ai.Client
			if cfg.AI.Enabled {
				aiClient = ai.NewClient(cfg.AI.Endpoint, cfg.AI.Model, cfg.AI.Timeout)
			}

			// Launch TUI
			app := tui.NewApp(cfg, targetDir, aiClient)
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
			result, err := state.Undo(dryRun)
			if err != nil {
				return fmt.Errorf("undo failed: %w", err)
			}

			if dryRun {
				fmt.Printf("🔍 DRY RUN — Would restore %d files\n", result.Restored)
			} else {
				fmt.Printf("✓ Restored %d files to their original locations\n", result.Restored)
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

func isAbsolute(path string) bool {
	return len(path) > 0 && (path[0] == '/' || (len(path) > 1 && path[1] == ':'))
}
