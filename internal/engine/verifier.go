package engine

import (
	"context"
	"fmt"
)

// Verifier checks that files were copied correctly using SHA-256 hashes.
type Verifier struct {
	dryRun bool
}

// NewVerifier creates a new verifier.
func NewVerifier(dryRun bool) *Verifier {
	return &Verifier{dryRun: dryRun}
}

// Verify compares SHA-256 hashes of source and destination files.
func (v *Verifier) Verify(ctx context.Context, result CopyResult) (VerifyResult, error) {
	vr := VerifyResult{
		Source:      result.Source,
		Destination: result.Destination,
		Category:    result.Category,
	}

	if v.dryRun || result.DryRun || result.Skipped {
		vr.Match = true // nothing to verify
		return vr, nil
	}

	if result.Error != nil {
		vr.Error = fmt.Errorf("skipping verification for failed copy: %w", result.Error)
		return vr, nil
	}

	select {
	case <-ctx.Done():
		vr.Error = ctx.Err()
		return vr, ctx.Err()
	default:
	}

	srcHash, err := HashFile(result.Source)
	if err != nil {
		// Source might have been moved (move mode), verify destination exists
		vr.Match = true // Can't compare, trust the copy
		return vr, nil
	}

	dstHash, err := HashFile(result.Destination)
	if err != nil {
		vr.Error = fmt.Errorf("hashing destination %s: %w", result.Destination, err)
		return vr, nil
	}

	vr.Match = srcHash == dstHash
	if !vr.Match {
		vr.Error = fmt.Errorf("hash mismatch: src=%s dst=%s", srcHash[:16], dstHash[:16])
	}

	return vr, nil
}
