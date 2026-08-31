package engine

import (
	"context"
	"fmt"
	"os"
)

// Verifier checks that files were copied correctly.
// For copy mode: compares SHA-256 hashes of source and destination.
// For move mode: verifies the destination exists and has the expected size.
type Verifier struct {
	dryRun   bool
	moveMode bool
}

// NewVerifier creates a new verifier.
func NewVerifier(dryRun, moveMode bool) *Verifier {
	return &Verifier{dryRun: dryRun, moveMode: moveMode}
}

// Verify checks the integrity of a copy/move operation.
func (v *Verifier) Verify(ctx context.Context, result CopyResult) (VerifyResult, error) {
	vr := VerifyResult{
		Source:      result.Source,
		SourceName:  result.SourceName,
		Destination: result.Destination,
		Category:    result.Category,
	}

	// Nothing to verify for dry-runs or skipped files
	if v.dryRun || result.DryRun || result.Skipped {
		vr.Match = true
		return vr, nil
	}

	// Don't verify files that had copy errors
	if result.Error != nil {
		vr.Error = fmt.Errorf("skipping verification for failed copy: %w", result.Error)
		return vr, nil
	}

	// Check context cancellation
	select {
	case <-ctx.Done():
		vr.Error = ctx.Err()
		return vr, ctx.Err()
	default:
	}

	// Move mode: source is gone, verify destination exists with correct size
	if v.moveMode {
		info, err := os.Stat(result.Destination)
		if err != nil {
			vr.Error = fmt.Errorf("destination missing after move %s: %w", result.SourceName, err)
			return vr, nil
		}
		// Size check (only for files, not dirs)
		if result.Size > 0 && info.Size() != result.Size {
			vr.Error = fmt.Errorf("size mismatch after move %s: expected=%d got=%d",
				result.SourceName, result.Size, info.Size())
			return vr, nil
		}
		vr.Match = true
		return vr, nil
	}

	// Copy mode: full SHA-256 comparison
	srcHash, err := hashFile(result.Source)
	if err != nil {
		vr.Error = fmt.Errorf("hashing source %s: %w", result.SourceName, err)
		return vr, nil
	}

	dstHash, err := hashFile(result.Destination)
	if err != nil {
		vr.Error = fmt.Errorf("hashing destination %s: %w", result.SourceName, err)
		return vr, nil
	}

	vr.Match = srcHash == dstHash
	if !vr.Match {
		vr.Error = fmt.Errorf("hash mismatch for %s: src=%s dst=%s",
			result.SourceName, srcHash[:16], dstHash[:16])
	}

	return vr, nil
}
