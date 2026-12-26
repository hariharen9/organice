package engine

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/state"
)

// RunAll builds a Plan and immediately executes it (convenience helper for headless/test use).
func RunAll(
	ctx context.Context,
	cfg *config.Config,
	targetDir, outputDir string,
	classifier Classifier,
	history *state.History,
	emit func(ProgressEvent),
) (*Plan, *ExecResult) {
	planner := NewPlanner(cfg, targetDir, outputDir, classifier)
	plan := planner.Build(ctx, emit)
	exec := NewExecutor(cfg, history)
	res := exec.Execute(ctx, plan, emit)
	return plan, res
}

// ExportPlanJSON writes a Plan as pretty-printed JSON to path.
func ExportPlanJSON(plan *Plan, path string) error {
	data, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// ExportResultJSON writes an ExecResult as pretty-printed JSON to path.
func ExportResultJSON(res *ExecResult, path string) error {
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// ExportResultCSV writes an ExecResult report as CSV to path.
func ExportResultCSV(res *ExecResult, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	header := []string{"source", "destination", "category", "action", "method", "confidence", "reason", "size_bytes", "sha256", "collision_renamed", "duplicate_of", "executed", "verified", "verify_mode", "error"}
	if err := w.Write(header); err != nil {
		return err
	}
	for _, ir := range res.Items {
		errMsg := ""
		if ir.Error != nil {
			errMsg = ir.Error.Error()
		}
		row := []string{
			ir.Item.Path,
			ir.Item.Destination,
			ir.Item.Category,
			string(ir.Item.Action),
			ir.Item.Method,
			fmt.Sprintf("%.2f", ir.Item.Confidence),
			ir.Item.Reason,
			strconv.FormatInt(ir.Item.Size, 10),
			ir.Item.SHA256,
			strconv.FormatBool(ir.Item.CollisionRenamed),
			ir.Item.DuplicateOf,
			strconv.FormatBool(ir.Executed),
			strconv.FormatBool(ir.Verified),
			ir.VerifyMode,
			errMsg,
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return w.Error()
}
