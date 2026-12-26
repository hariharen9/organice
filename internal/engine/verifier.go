package engine

import (
	"context"
	"fmt"
	"os"
)

// Verifier validates integrity of executed operations and returns real errors on mismatch.
type Verifier struct {
	dryRun bool
}

// NewVerifier creates a new Verifier.
func NewVerifier(dryRun bool) *Verifier {
	return &Verifier{dryRun: dryRun}
}

// Verify checks one executed PlanItem and returns (verifyMode, error).
// verifyMode is one of "sha256", "size", "symlink", "none".
func (v *Verifier) Verify(ctx context.Context, item PlanItem) (string, error) {
	if v.dryRun || item.UserSkipped || item.Action == ActionSkip || item.Action == ActionDedupSkip {
		return "none", nil
	}

	select {
	case <-ctx.Done():
		return "none", ctx.Err()
	default:
	}

	switch item.Action {
	case ActionDedupSymlink:
		info, err := os.Lstat(item.Path)
		if err != nil {
			return "symlink", fmt.Errorf("stat symlink %s: %w", item.Name, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return "symlink", fmt.Errorf("%s is not a symlink after dedup_symlink", item.Name)
		}
		return "symlink", nil

	case ActionCopy:
		if item.IsDir {
			info, err := os.Stat(item.Destination)
			if err != nil || !info.IsDir() {
				return "size", fmt.Errorf("destination directory missing or invalid: %s", item.Destination)
			}
			gotSize := dirSize(ctx, item.Destination)
			if item.Size > 0 && gotSize != item.Size {
				return "size", fmt.Errorf("directory size mismatch for %s: expected=%d got=%d", item.Name, item.Size, gotSize)
			}
			return "size", nil
		}

		srcHash, err := HashFile(item.Path)
		if err != nil {
			return "sha256", fmt.Errorf("hashing source %s: %w", item.Name, err)
		}
		dstHash, err := HashFile(item.Destination)
		if err != nil {
			return "sha256", fmt.Errorf("hashing destination %s: %w", item.Name, err)
		}
		if srcHash != dstHash {
			return "sha256", fmt.Errorf("SHA-256 mismatch for %s: src=%s dst=%s",
				item.Name, srcHash[:minInt(12, len(srcHash))], dstHash[:minInt(12, len(dstHash))])
		}
		return "sha256", nil

	case ActionMove, ActionDedupMove:
		info, err := os.Stat(item.Destination)
		if err != nil {
			return "size", fmt.Errorf("destination missing after move %s: %w", item.Name, err)
		}
		if item.IsDir {
			if !info.IsDir() {
				return "size", fmt.Errorf("expected directory at %s", item.Destination)
			}
			gotSize := dirSize(ctx, item.Destination)
			if item.Size > 0 && gotSize != item.Size {
				return "size", fmt.Errorf("directory size mismatch after move %s: expected=%d got=%d", item.Name, item.Size, gotSize)
			}
			return "size", nil
		}
		if info.Size() != item.Size {
			return "size", fmt.Errorf("size mismatch after move %s: expected=%d got=%d", item.Name, item.Size, info.Size())
		}
		// If we already know the full SHA-256 (e.g. dedup_move), verify it directly!
		if item.SHA256 != "" {
			gotHash, err := HashFile(item.Destination)
			if err != nil {
				return "sha256", fmt.Errorf("hashing moved destination %s: %w", item.Name, err)
			}
			if gotHash != item.SHA256 {
				return "sha256", fmt.Errorf("SHA-256 mismatch after move %s", item.Name)
			}
			return "sha256", nil
		}
		return "size", nil
	}

	return "none", nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
