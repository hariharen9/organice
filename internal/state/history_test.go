package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryCorruptRecoveryAndCreatedDirsOnly(t *testing.T) {
	histDir := t.TempDir()
	workDir := t.TempDir()

	// Write corrupt JSON history; NewHistoryAt should back it up and start clean.
	if err := os.WriteFile(filepath.Join(histDir, "history.json"), []byte("{not valid json"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := NewHistoryAt(histDir)
	if err != nil {
		t.Fatalf("NewHistoryAt failed on corrupt file: %v", err)
	}
	if h.SessionCount() != 0 {
		t.Fatalf("expected 0 sessions after corrupt recovery, got %d", h.SessionCount())
	}

	preExistingEmpty := filepath.Join(workDir, "user_empty")
	createdCat := filepath.Join(workDir, "PDF Documents")
	if err := os.MkdirAll(preExistingEmpty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(createdCat, 0o755); err != nil {
		t.Fatal(err)
	}

	dstFile := filepath.Join(createdCat, "doc.pdf")
	if err := os.WriteFile(dstFile, []byte("pdf"), 0o644); err != nil {
		t.Fatal(err)
	}

	sess := h.NewSession(workDir, workDir, false, false, false, "move")
	sess.CreatedDirs = []string{createdCat}
	sess.Entries = []HistoryEntry{
		{
			Source:      filepath.Join(workDir, "doc.pdf"),
			Destination: dstFile,
			Category:    "PDF Documents",
			Operation:   "copy",
			Status:      "done",
		},
	}
	if err := h.SaveSession(sess); err != nil {
		t.Fatal(err)
	}

	res, err := UndoAt(histDir, UndoOptions{})
	if err != nil {
		t.Fatalf("UndoAt failed: %v", err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("unexpected undo errors: %v", res.Errors)
	}
	if _, err := os.Stat(createdCat); !os.IsNotExist(err) {
		t.Errorf("expected created empty dir to be removed")
	}
	if _, err := os.Stat(preExistingEmpty); err != nil {
		t.Errorf("pre-existing empty dir should NOT have been removed: %v", err)
	}
}

func TestUndoDryRunDoesNotMutate(t *testing.T) {
	histDir := t.TempDir()
	workDir := t.TempDir()

	src := filepath.Join(workDir, "a.txt")
	dst := filepath.Join(workDir, "Documents & Text", "a.txt")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	h, err := NewHistoryAt(histDir)
	if err != nil {
		t.Fatal(err)
	}
	sess := h.NewSession(workDir, workDir, false, true, false, "move")
	sess.Entries = []HistoryEntry{{
		Source:      src,
		Destination: dst,
		Category:    "Documents & Text",
		Operation:   "move",
		Status:      "done",
	}}
	if err := h.SaveSession(sess); err != nil {
		t.Fatal(err)
	}

	res, err := UndoAt(histDir, UndoOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Restored != 1 || len(res.Actions) != 1 {
		t.Fatalf("unexpected dry-run undo result: %+v", res)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Errorf("dry-run undo must not move file: %v", err)
	}
	if h2, _ := NewHistoryAt(histDir); h2.SessionCount() != 1 {
		t.Errorf("dry-run undo must keep session in history")
	}
}
