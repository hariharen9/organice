package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/hariharen9/organice/internal/ai"
	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/engine"
	"github.com/hariharen9/organice/internal/state"
	"github.com/hariharen9/organice/internal/tui"
	"github.com/hariharen9/organice/internal/tui/styles"
)

var (
	version = "v3.0.0"

	cfgFile         string
	dryRun          bool
	noAI            bool
	workers         int
	moveMode        bool
	verbose         bool
	recursive       bool
	outputDir       string
	dedupMode       string
	dedupExisting   bool
	noVerify        bool
	includeHidden   bool
	destTemplate    string
	includePatterns []string
	excludePatterns []string
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "organice",
		Short: "Organice v3 — Fast, Transparent, AI-Ready File Organizer",
		Long: `Organice is a fast, reliable, plan-first file organizer with
magic-byte detection, deterministic SHA-256 deduplication, atomic writes,
full undo journaling, optional offline Ollama AI, and an interactive TUI.`,
		Version: version,
	}

	pf := rootCmd.PersistentFlags()
	pf.StringVar(&cfgFile, "config", "", "path to custom YAML config file")
	pf.BoolVar(&dryRun, "dry-run", false, "preview changes without modifying files")
	pf.BoolVar(&noAI, "no-ai", false, "disable local AI classification")
	pf.IntVar(&workers, "workers", 0, "number of concurrent workers (0 = CPU count)")
	pf.BoolVarP(&moveMode, "move", "m", false, "move files instead of copying")
	pf.BoolVarP(&verbose, "verbose", "v", false, "enable verbose debug logging")
	pf.BoolVarP(&recursive, "recursive", "r", false, "scan subdirectories recursively")
	pf.StringVar(&outputDir, "output-dir", "", "organize files into a separate destination directory")
	pf.StringVar(&dedupMode, "dedup", "", "duplicate handling: move | symlink | skip")
	pf.BoolVar(&dedupExisting, "dedup-existing", false, "also deduplicate against existing files in output dir")
	pf.BoolVar(&noVerify, "no-verify", false, "skip post-operation integrity verification")
	pf.BoolVar(&includeHidden, "include-hidden", false, "include dotfiles (still respects ignore list)")
	pf.StringVar(&destTemplate, "template", "", `destination folder template (e.g. "{category}/{year}/{month}")`)
	pf.StringSliceVar(&includePatterns, "include", nil, "only include filenames matching these glob patterns")
	pf.StringSliceVar(&excludePatterns, "exclude", nil, "exclude filenames matching these glob patterns")

	rootCmd.AddCommand(runCmd())
	rootCmd.AddCommand(undoCmd())
	rootCmd.AddCommand(sessionsCmd())
	rootCmd.AddCommand(explainCmd())
	rootCmd.AddCommand(configCmd())

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func setupLogger() {
	level := slog.LevelWarn
	if verbose {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
}

func loadAndApplyConfig(cmd *cobra.Command) (*config.Config, error) {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return nil, err
	}
	if cmd.Flags().Changed("dry-run") || dryRun {
		cfg.Engine.DryRun = dryRun
	}
	if cmd.Flags().Changed("no-ai") || noAI {
		cfg.AI.Enabled = !noAI
	}
	if workers > 0 {
		cfg.Engine.Workers = workers
	}
	if cmd.Flags().Changed("move") || moveMode {
		cfg.Engine.MoveMode = moveMode
	}
	if cmd.Flags().Changed("recursive") || recursive {
		cfg.Engine.Recursive = recursive
	}
	if dedupMode != "" {
		cfg.Engine.DedupMode = strings.ToLower(strings.TrimSpace(dedupMode))
	}
	if cmd.Flags().Changed("dedup-existing") || dedupExisting {
		cfg.Engine.DedupExisting = dedupExisting
	}
	if cmd.Flags().Changed("no-verify") || noVerify {
		cfg.Engine.Verify = !noVerify
	}
	if cmd.Flags().Changed("include-hidden") || includeHidden {
		cfg.Engine.IncludeHidden = includeHidden
	}
	if destTemplate != "" {
		cfg.Engine.Template = destTemplate
	}
	if len(includePatterns) > 0 {
		cfg.Include = append(cfg.Include, includePatterns...)
	}
	if len(excludePatterns) > 0 {
		cfg.Exclude = append(cfg.Exclude, excludePatterns...)
	}
	if cfg.Engine.Workers < 1 {
		cfg.Engine.Workers = runtime.NumCPU()
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

func runCmd() *cobra.Command {
	var (
		yes        bool
		noTUI      bool
		jsonOutput bool
		planOnly   bool
		reportPath string
	)

	cmd := &cobra.Command{
		Use:   "run [directory]",
		Short: "Scan, plan, review, and organize files in a directory",
		Long: `Builds an inspectable organization plan using rules, extensions,
magic-byte content sniffing, filename heuristics, optional local Ollama AI,
and two-phase SHA-256 deduplication.

By default opens an interactive Plan Review TUI before touching any files.
Use --yes to execute immediately, --plan to preview and exit, or --no-tui / --json
for scripting and automation.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			setupLogger()

			cfg, err := loadAndApplyConfig(cmd)
			if err != nil {
				return err
			}

			targetDir, err := resolveDirectory(args)
			if err != nil {
				return err
			}

			resolvedOut := targetDir
			if outputDir != "" {
				resolvedOut, err = filepath.Abs(outputDir)
				if err != nil {
					return fmt.Errorf("resolving output-dir: %w", err)
				}
				if !cfg.Engine.DryRun && !planOnly {
					if err := os.MkdirAll(resolvedOut, 0o755); err != nil {
						return fmt.Errorf("creating output-dir %s: %w", resolvedOut, err)
					}
				}
			}

			var aiClient *ai.Client
			if cfg.AI.Enabled {
				aiClient = ai.NewClient(cfg.AI.Endpoint, cfg.AI.Model, cfg.AI.Timeout)
			}

			history, err := state.NewHistory()
			if err != nil {
				slog.Warn("history disabled", "err", err)
			}

			// Headless / scriptable mode.
			if noTUI || jsonOutput || planOnly {
				return runHeadless(cfg, targetDir, resolvedOut, aiClient, history, planOnly, jsonOutput, reportPath)
			}

			// Interactive Bubbletea TUI.
			app := tui.NewApp(cfg, targetDir, resolvedOut, aiClient, tui.AppOptions{
				AutoYes: yes,
				History: history,
			})
			p := tea.NewProgram(app, tea.WithAltScreen())
			if _, err := p.Run(); err != nil {
				return fmt.Errorf("running TUI: %w", err)
			}
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip plan review and execute immediately")
	cmd.Flags().BoolVar(&noTUI, "no-tui", false, "run without interactive TUI")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "emit plan/result as JSON to stdout")
	cmd.Flags().BoolVar(&planOnly, "plan", false, "build and display the plan without executing")
	cmd.Flags().StringVar(&reportPath, "report", "", "write JSON or CSV report to path")

	return cmd
}

func runHeadless(
	cfg *config.Config,
	targetDir, outputDir string,
	aiClient *ai.Client,
	history *state.History,
	planOnly, jsonOutput bool,
	reportPath string,
) error {
	ctx := context.Background()

	var cls engine.Classifier
	aiActive := false
	aiStatus := "disabled"
	if cfg.AI.Enabled && aiClient != nil {
		st := aiClient.Probe(ctx)
		if st.Available && st.ModelFound {
			aiActive = true
			aiStatus = st.Reason
			var opts []ai.ClassifierOption
			opts = append(opts,
				ai.WithRedactSensitive(cfg.AI.RedactSensitive),
				ai.WithMaxPreviewBytes(cfg.AI.MaxPreviewBytes),
				ai.WithMaxConcurrent(cfg.AI.MaxConcurrent),
			)
			if cfg.AI.CacheEnabled {
				if cache, err := ai.NewCache(); err == nil {
					opts = append(opts, ai.WithCache(cache))
				}
			}
			cls = ai.NewAIClassifier(aiClient, cfg.CategoryNames(), opts...)
		} else {
			aiStatus = "offline: " + st.Reason
		}
	}

	planner := engine.NewPlanner(cfg, targetDir, outputDir, cls, engine.WithAIStatus(aiActive, aiStatus))
	plan := planner.Build(ctx, nil)

	if planOnly {
		if reportPath != "" {
			if err := engine.ExportPlanJSON(plan, reportPath); err != nil {
				return err
			}
		}
		if jsonOutput {
			return printJSON(plan)
		}
		printPlanTable(plan)
		return nil
	}

	exec := engine.NewExecutor(cfg, history)
	res := exec.Execute(ctx, plan, nil)

	if reportPath != "" {
		if strings.HasSuffix(strings.ToLower(reportPath), ".csv") {
			if err := engine.ExportResultCSV(res, reportPath); err != nil {
				return err
			}
		} else {
			if err := engine.ExportResultJSON(res, reportPath); err != nil {
				return err
			}
		}
	}

	if jsonOutput {
		return printJSON(res)
	}

	printExecSummary(plan, res)
	if res.Errors > 0 {
		return fmt.Errorf("%d error(s) occurred during organization", res.Errors)
	}
	return nil
}

func undoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "undo [session-id]",
		Short: "Undo the most recent (or specified) organize session",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			setupLogger()
			sid := ""
			if len(args) > 0 {
				sid = args[0]
			}

			res, err := state.UndoWithOptions(state.UndoOptions{
				SessionID: sid,
				DryRun:    dryRun,
			})
			if err != nil {
				return fmt.Errorf("undo failed: %w", err)
			}

			if dryRun {
				fmt.Printf("DRY RUN — Would undo %d item(s) from session %s (%d skipped):\n",
					res.Restored, shortSessionID(res.Session.ID), res.Skipped)
				for _, a := range res.Actions {
					fmt.Printf("  - %s\n", a)
				}
				return nil
			}

			fmt.Printf("✓ Undid session %s: %d restored", shortSessionID(res.Session.ID), res.Restored)
			if res.Removed > 0 {
				fmt.Printf(" (%d copies/symlinks removed)", res.Removed)
			}
			if res.Skipped > 0 {
				fmt.Printf(", %d skipped", res.Skipped)
			}
			if res.RemovedDirs > 0 {
				fmt.Printf(", %d empty dir(s) cleaned", res.RemovedDirs)
			}
			fmt.Println()

			if len(res.Errors) > 0 {
				fmt.Printf("⚠ %d error(s) occurred:\n", len(res.Errors))
				for _, e := range res.Errors {
					fmt.Printf("  - %v\n", e)
				}
				if res.SessionKept {
					fmt.Println("  Session kept in history so you can fix issues and re-run 'organice undo'.")
				}
				return fmt.Errorf("undo completed with %d error(s)", len(res.Errors))
			}
			return nil
		},
	}
}

func sessionsCmd() *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "sessions",
		Short: "List recorded organize sessions",
		RunE: func(cmd *cobra.Command, args []string) error {
			history, err := state.NewHistory()
			if err != nil {
				return fmt.Errorf("loading history: %w", err)
			}
			sessions := history.AllSessions()
			if jsonOut {
				return printJSON(sessions)
			}
			if len(sessions) == 0 {
				fmt.Println("No organize sessions recorded yet. Run 'organice run' to get started.")
				return nil
			}

			fmt.Printf("Organize History (%d session(s), newest first)\n\n", len(sessions))
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintf(w, "  ID\tDate\tStatus\tMode\tFiles\tDups\tErrs\tDirectory\n")
			fmt.Fprintf(w, "  ──\t────\t──────\t────\t─────\t────\t────\t─────────\n")
			for i, s := range sessions {
				mode := "copy"
				if s.MoveMode {
					mode = "move"
				}
				status := s.Status
				if status == "" {
					status = "completed"
				}
				marker := "  "
				if i == 0 {
					marker = "→ "
				}
				dir := s.TargetDir
				if s.OutputDir != "" && s.OutputDir != s.TargetDir {
					dir += " → " + s.OutputDir
				}
				fmt.Fprintf(w, "%s%s\t%s\t%s\t%s\t%d\t%d\t%d\t%s\n",
					marker,
					shortSessionID(s.ID),
					s.Timestamp.Format("2006-01-02 15:04"),
					status,
					mode,
					len(s.Entries),
					s.Summary.Duplicates,
					s.Summary.Errors,
					dir,
				)
			}
			_ = w.Flush()
			fmt.Println("\n  Undo latest: organice undo   |   Undo specific: organice undo <ID>")
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit sessions as JSON")
	return cmd
}

func explainCmd() *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "explain <file>",
		Short: "Explain step-by-step how Organice classifies a file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			setupLogger()
			cfg, err := loadAndApplyConfig(cmd)
			if err != nil {
				return err
			}
			absPath, err := filepath.Abs(args[0])
			if err != nil {
				return err
			}
			info, err := os.Stat(absPath)
			if err != nil {
				return err
			}

			fi := engine.FileInfo{
				Path:    absPath,
				Name:    filepath.Base(absPath),
				RelPath: filepath.Base(absPath),
				Size:    info.Size(),
				ModTime: info.ModTime(),
				IsDir:   info.IsDir(),
				Mode:    info.Mode(),
			}

			ctx := context.Background()
			var cls engine.Classifier
			if cfg.AI.Enabled {
				client := ai.NewClient(cfg.AI.Endpoint, cfg.AI.Model, cfg.AI.Timeout)
				st := client.Probe(ctx)
				if st.Available && st.ModelFound {
					cls = ai.NewAIClassifier(client, cfg.CategoryNames(),
						ai.WithRedactSensitive(cfg.AI.RedactSensitive),
						ai.WithMaxPreviewBytes(cfg.AI.MaxPreviewBytes),
					)
				}
			}

			cat := engine.NewCategorizer(cfg, cls)
			dec, steps := cat.Explain(ctx, fi)

			if jsonOut {
				return printJSON(map[string]any{
					"file":     fi,
					"decision": dec,
					"steps":    steps,
				})
			}

			fmt.Printf("File:     %s (%s)\n", fi.Name, styles.FormatSize(fi.Size))
			fmt.Printf("Category: %s\n", dec.Category)
			fmt.Printf("Method:   %s (confidence: %.0f%%)\n", dec.Method, dec.Confidence*100)
			fmt.Printf("Reason:   %s\n", dec.Reason)
			if dec.MIME != "" {
				fmt.Printf("MIME:     %s (%s)\n", dec.MIME, dec.Label)
			}
			fmt.Println("\nStage Trace:")
			for _, s := range steps {
				mark := "·"
				if s.Matched {
					mark = "✓"
				}
				fmt.Printf("  %s %-26s %s\n", mark, s.Stage, s.Detail)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit explanation as JSON")
	return cmd
}

func configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Generate, validate, or inspect Organice configuration",
	}

	initCmd := &cobra.Command{
		Use:   "init [path]",
		Short: "Write a starter .organice.yaml config file",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := ".organice.yaml"
			if len(args) > 0 {
				target = args[0]
			}
			if _, err := os.Stat(target); err == nil {
				return fmt.Errorf("%s already exists (remove it first or pass a different path)", target)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil && filepath.Dir(target) != "." {
				return err
			}
			if err := os.WriteFile(target, []byte(config.DefaultYAML()), 0o644); err != nil {
				return err
			}
			fmt.Printf("✓ Created config file: %s\n", target)
			return nil
		},
	}

	checkCmd := &cobra.Command{
		Use:   "check",
		Short: "Validate the active configuration file",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndApplyConfig(cmd)
			if err != nil {
				return err
			}
			src := cfg.SourcePath
			if src == "" {
				src = "(built-in defaults)"
			}
			fmt.Printf("✓ Config OK: %s (%d categories, %d custom rules, dedup=%s, verify=%v)\n",
				src, len(cfg.Categories), len(cfg.Rules), cfg.Engine.DedupMode, cfg.Engine.Verify)
			return nil
		},
	}

	showCmd := &cobra.Command{
		Use:   "show",
		Short: "Print the effective merged configuration as YAML",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndApplyConfig(cmd)
			if err != nil {
				return err
			}
			y, err := cfg.MarshalYAMLString()
			if err != nil {
				return err
			}
			fmt.Print(y)
			return nil
		},
	}

	cmd.AddCommand(initCmd, checkCmd, showCmd)
	return cmd
}

func printPlanTable(plan *engine.Plan) {
	fmt.Printf("Plan for %s -> %s (%s)\n", plan.TargetDir, plan.OutputDir, map[bool]string{true: "MOVE", false: "COPY"}[plan.MoveMode])
	fmt.Printf("AI: %s | Items: %d | To organize: %d (%s) | Dups: %d | Collisions: %d | Skipped: %d\n\n",
		plan.AIStatus, plan.Summary.TotalItems, plan.Summary.ToOrganize, styles.FormatSize(plan.Summary.TotalBytes),
		plan.Summary.Duplicates, plan.Summary.Collisions, plan.Summary.Skipped)

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "ACTION\tMETHOD\tFILE\tCATEGORY\tREASON\n")
	for _, it := range plan.Items {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", it.Action, it.Method, it.Name, it.Category, it.Reason)
	}
	_ = w.Flush()
}

func printExecSummary(plan *engine.Plan, res *engine.ExecResult) {
	fmt.Printf("Status: %s | AI: %s | Time: %s\n", res.Status, plan.AIStatus, res.Duration.Round(time.Millisecond))
	fmt.Printf("Organized: %d (%s) | Duplicates: %d (%s) | Collisions: %d | Verified (%s): %d | Skipped: %d | Errors: %d\n",
		res.Organized, styles.FormatSize(res.TotalBytes),
		res.Duplicates, styles.FormatSize(res.SavedBytes),
		res.Collisions, res.VerifyMode, res.Verified, res.Skipped, res.Errors)
	if res.SessionID != "" {
		fmt.Printf("Session ID: %s\n", shortSessionID(res.SessionID))
	}
	for _, e := range res.ErrorList {
		fmt.Printf("  ✗ %s\n", e.Error())
	}
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func shortSessionID(id string) string {
	if len(id) > 10 {
		return id[len(id)-10:]
	}
	return id
}

func resolveDirectory(args []string) (string, error) {
	if len(args) == 0 {
		return os.Getwd()
	}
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
