package engine

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/state"
)

func writeTestFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDestinationRegistryConcurrentAndDotfiles(t *testing.T) {
	dir := t.TempDir()
	reg := NewDestinationRegistry()

	// Concurrent reservations for colliding filename must all be unique.
	const n = 40
	results := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			dst, _ := reg.Reserve(dir, "notes.txt")
			results[idx] = dst
		}(i)
	}
	wg.Wait()

	seen := make(map[string]bool)
	for _, r := range results {
		if seen[r] {
			t.Fatalf("duplicate reservation returned: %s", r)
		}
		seen[r] = true
	}

	// Dotfile & compound extension collision naming.
	d1, _ := reg.Reserve(dir, ".env")
	d2, renamed := reg.Reserve(dir, ".env")
	if !renamed || filepath.Base(d1) != ".env" || filepath.Base(d2) != ".env_1" {
		t.Errorf("unexpected dotfile collision names: %q, %q (renamed=%v)", d1, d2, renamed)
	}

	t1, _ := reg.Reserve(dir, "backup.tar.gz")
	t2, _ := reg.Reserve(dir, "backup.tar.gz")
	if filepath.Base(t1) != "backup.tar.gz" || filepath.Base(t2) != "backup_1.tar.gz" {
		t.Errorf("unexpected compound ext collision names: %q, %q", t1, t2)
	}
}

func TestScannerSkipsNestedOutputDir(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "Sorted")
	writeTestFile(t, filepath.Join(root, "a.txt"), "hello")
	writeTestFile(t, filepath.Join(out, "old.txt"), "already sorted")
	writeTestFile(t, filepath.Join(root, ".git", "config"), "vcs")

	cfg := config.Default()
	cfg.Engine.Recursive = true
	sc := NewScanner(cfg, root, out, true)
	items, _ := sc.ScanAll(context.Background(), nil)

	if len(items) != 1 || items[0].Name != "a.txt" {
		t.Fatalf("expected only a.txt, got %+v", items)
	}
}

func TestFindDuplicatesDeterministicWinner(t *testing.T) {
	dir := t.TempDir()
	orig := writeTestFile(t, filepath.Join(dir, "report.pdf"), "identical-pdf-content-bytes-123456")
	dup := writeTestFile(t, filepath.Join(dir, "report (1).pdf"), "identical-pdf-content-bytes-123456")
	unique := writeTestFile(t, filepath.Join(dir, "other.pdf"), "unique-content-999")

	// Make duplicate older so we verify clean-name preference still wins over "report (1).pdf".
	old := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(dup, old, old)

	items := []FileInfo{
		{Path: dup, Name: "report (1).pdf", Size: 34, ModTime: old},
		{Path: orig, Name: "report.pdf", Size: 34, ModTime: time.Now()},
		{Path: unique, Name: "other.pdf", Size: 18, ModTime: time.Now()},
	}

	dups, warns := FindDuplicates(context.Background(), items, "", false, 4, nil)
	if len(warns) != 0 {
		t.Fatalf("unexpected dedup warnings: %v", warns)
	}
	dm, ok := dups[dup]
	if !ok {
		t.Fatalf("expected %s to be flagged as duplicate, got %+v", dup, dups)
	}
	if dm.DuplicateOf != orig {
		t.Errorf("expected winner %s, got %s", orig, dm.DuplicateOf)
	}
}

func TestCopyDeleteOriginalsThenUndoRestoresFiles(t *testing.T) {
	srcDir := t.TempDir()
	histDir := t.TempDir()
	preExistingEmpty := filepath.Join(srcDir, "keep_empty")
	if err := os.MkdirAll(preExistingEmpty, 0o755); err != nil {
		t.Fatal(err)
	}

	orig := writeTestFile(t, filepath.Join(srcDir, "invoice.txt"), "important invoice data")
	dup := writeTestFile(t, filepath.Join(srcDir, "invoice_copy.txt"), "important invoice data")
	// Make empty dir NOT emitted as item: test non-recursive ignores keep_empty? No, top-level dirs are categorized.
	_ = os.Remove(preExistingEmpty)

	cfg := config.Default()
	cfg.AI.Enabled = false
	cfg.Engine.MoveMode = false
	cfg.Engine.Verify = true
	cfg.Engine.DedupMode = "move"

	hist, err := state.NewHistoryAt(histDir)
	if err != nil {
		t.Fatal(err)
	}

	plan, execRes := RunAll(context.Background(), cfg, srcDir, srcDir, nil, hist, nil)
	if plan.Summary.Duplicates != 1 {
		t.Fatalf("expected 1 duplicate in plan, got %+v", plan.Summary)
	}
	if execRes.Errors != 0 || execRes.VerifyFails != 0 {
		t.Fatalf("expected zero errors, got errors=%d list=%+v", execRes.Errors, execRes.ErrorList)
	}

	// Simulate user choosing "Yes" to delete originals after verified copy.
	delRes := DeleteOriginalsAfterCopy(execRes, hist)
	if delRes.Deleted != 1 || len(delRes.Errors) != 0 {
		t.Fatalf("expected 1 original deleted, got %+v", delRes)
	}
	if _, err := os.Stat(orig); !os.IsNotExist(err) {
		t.Fatalf("expected original to be deleted")
	}

	// CRITICAL REGRESSION TEST: undo MUST restore orig (move copy back) instead of deleting it!
	undoRes, err := state.UndoAt(histDir, state.UndoOptions{})
	if err != nil {
		t.Fatalf("UndoAt failed: %v", err)
	}
	if len(undoRes.Errors) != 0 {
		t.Fatalf("undo had errors: %v", undoRes.Errors)
	}
	if data, err := os.ReadFile(orig); err != nil || string(data) != "important invoice data" {
		t.Fatalf("original was NOT safely restored! err=%v data=%q", err, string(data))
	}
	if data, err := os.ReadFile(dup); err != nil || string(data) != "important invoice data" {
		t.Fatalf("duplicate was NOT restored from Duplicates/! err=%v data=%q", err, string(data))
	}
}

func TestDedupSkipModeSkipsDuplicates(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	writeTestFile(t, filepath.Join(srcDir, "a.txt"), "same-bytes-xyz")
	writeTestFile(t, filepath.Join(srcDir, "b_copy.txt"), "same-bytes-xyz")

	cfg := config.Default()
	cfg.AI.Enabled = false
	cfg.Engine.DedupMode = "skip"
	cfg.Engine.Verify = true

	plan, res := RunAll(context.Background(), cfg, srcDir, outDir, nil, nil, nil)
	if plan.Summary.Duplicates != 1 {
		t.Fatalf("expected 1 duplicate, got %+v", plan.Summary)
	}
	if res.Organized != 1 || res.Duplicates != 1 || res.Skipped != 1 {
		t.Fatalf("unexpected dedup skip counts: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(outDir, "Documents & Text", "a.txt")); err != nil {
		t.Errorf("expected original copied to output dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "Documents & Text", "b_copy.txt")); !os.IsNotExist(err) {
		t.Errorf("duplicate should have been skipped, not copied")
	}
}

func TestVerifierDetectsCorruption(t *testing.T) {
	dir := t.TempDir()
	src := writeTestFile(t, filepath.Join(dir, "src.bin"), "original-bytes")
	dst := writeTestFile(t, filepath.Join(dir, "dst.bin"), "corrupted-byte")

	v := NewVerifier(false)
	mode, err := v.Verify(context.Background(), PlanItem{
		FileInfo:    FileInfo{Path: src, Name: "src.bin", Size: 14},
		Action:      ActionCopy,
		Destination: dst,
	})
	if mode != "sha256" || err == nil {
		t.Fatalf("expected sha256 mismatch error, got mode=%q err=%v", mode, err)
	}
}

func TestUndoKeepsSessionOnPartialError(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	histDir := t.TempDir()

	orig := writeTestFile(t, filepath.Join(srcDir, "doc.txt"), "hello world")

	cfg := config.Default()
	cfg.AI.Enabled = false
	cfg.Engine.MoveMode = true
	cfg.Engine.Verify = true

	hist, err := state.NewHistoryAt(histDir)
	if err != nil {
		t.Fatal(err)
	}

	_, res := RunAll(context.Background(), cfg, srcDir, outDir, nil, hist, nil)
	if res.Errors != 0 {
		t.Fatalf("unexpected errors: %+v", res.ErrorList)
	}

	// Occupy original path so undo hits a conflict.
	writeTestFile(t, orig, "new conflicting file")

	undoRes, err := state.UndoAt(histDir, state.UndoOptions{})
	if err != nil {
		t.Fatalf("unexpected fatal undo error: %v", err)
	}
	if len(undoRes.Errors) == 0 || !undoRes.SessionKept {
		t.Fatalf("expected error and SessionKept=true, got %+v", undoRes)
	}
	if hist2, _ := state.NewHistoryAt(histDir); hist2.SessionCount() != 1 {
		t.Fatalf("expected session to remain in history for retry, got %d", hist2.SessionCount())
	}
}

func TestCategorizerRulesAndExplain(t *testing.T) {
	dir := t.TempDir()
	f := writeTestFile(t, filepath.Join(dir, "2026_invoice_acme"), "%PDF-1.7\ncontent")

	cfg := config.Default()
	cfg.AI.Enabled = false
	cfg.Rules = []config.Rule{
		{Name: "Invoices", Category: "Finance", Globs: []string{"*invoice*"}},
	}

	cat := NewCategorizer(cfg, nil)
	dec, steps := cat.Explain(context.Background(), FileInfo{
		Path: f, Name: "2026_invoice_acme", Size: 16, ModTime: time.Now(),
	})
	if dec.Category != "Finance" || dec.Method != "rule" {
		t.Fatalf("expected custom rule match Finance, got %+v", dec)
	}
	if len(steps) < 5 {
		t.Fatalf("expected full multi-stage explain trace, got %d steps", len(steps))
	}
}
