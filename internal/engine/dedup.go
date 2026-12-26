package engine

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// DupMatch records a confirmed byte-identical duplicate relationship.
type DupMatch struct {
	DuplicateOf string // absolute path of the winning original file
	SHA256      string
	IsExisting  bool // true if matched a pre-existing file in outputDir
}

var copySuffixRe = regexp.MustCompile(`(?i)(\(\d+\)|[\s_-]copy(\s*\d*)?|_dup\d*|[\s_-]\d+)$`)

// FindDuplicates performs fast, deterministic, two-phase deduplication with zero disk writes:
//  1. Group files by exact byte size (unique sizes are never hashed!).
//  2. Optionally index existing files in outputDir matching any candidate size.
//  3. Compute PartialHash (head 64 KiB + tail 64 KiB) in parallel for same-size groups.
//  4. Compute full streaming SHA-256 in parallel only for partial-hash collisions.
//  5. Pick the winning original deterministically (existing > cleanest name > oldest > shortest path).
func FindDuplicates(
	ctx context.Context,
	items []FileInfo,
	outputDir string,
	dedupExisting bool,
	workers int,
	emit func(ProgressEvent),
) (map[string]DupMatch, []OpError) {
	if workers < 1 {
		workers = 1
	}

	type candidate struct {
		fi       FileInfo
		existing bool
	}

	// Phase 1: group non-empty, non-dir files by exact byte size.
	bySize := make(map[int64][]candidate)
	for _, fi := range items {
		if fi.IsDir || fi.Size == 0 {
			continue
		}
		bySize[fi.Size] = append(bySize[fi.Size], candidate{fi: fi})
	}

	// Optionally compare against existing files already inside outputDir.
	var warnings []OpError
	if dedupExisting && outputDir != "" {
		cleanOut := filepath.Clean(outputDir)
		sourceSet := make(map[string]bool, len(items))
		for _, fi := range items {
			sourceSet[filepath.Clean(fi.Path)] = true
		}
		_ = filepath.WalkDir(cleanOut, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			cleanPath := filepath.Clean(path)
			if sourceSet[cleanPath] {
				return nil
			}
			info, err := d.Info()
			if err != nil || info.Size() == 0 {
				return nil
			}
			if _, wanted := bySize[info.Size()]; wanted {
				bySize[info.Size()] = append(bySize[info.Size()], candidate{
					fi: FileInfo{
						Path:    cleanPath,
						Name:    d.Name(),
						Size:    info.Size(),
						ModTime: info.ModTime(),
						Mode:    info.Mode(),
					},
					existing: true,
				})
			}
			return nil
		})
	}

	// Collect only candidates belonging to size buckets with 2+ files.
	var partialCandidates []candidate
	for _, group := range bySize {
		if len(group) >= 2 {
			partialCandidates = append(partialCandidates, group...)
		}
	}

	result := make(map[string]DupMatch)
	if len(partialCandidates) == 0 {
		if emit != nil {
			emit(ProgressEvent{
				Phase:      PhaseDeduping,
				TotalFiles: len(items),
				Done:       len(items),
				Detail:     "no same-size candidates",
				Important:  true,
				Timestamp:  time.Now(),
			})
		}
		return result, warnings
	}

	// Phase 2: parallel partial hash.
	type hashedCandidate struct {
		candidate
		hash string
	}
	var warnMu sync.Mutex
	addWarn := func(err OpError) {
		warnMu.Lock()
		warnings = append(warnings, err)
		warnMu.Unlock()
	}

	totalCandidates := len(partialCandidates)
	partialDone := 0
	var doneMu sync.Mutex

	partialIn := make(chan candidate, workers*2)
	partialPool := NewWorkerPool[candidate, hashedCandidate](
		"partial-hash",
		workers,
		func(ctx context.Context, c candidate) (hashedCandidate, error) {
			h, err := PartialHash(c.fi.Path, c.fi.Size)
			if err != nil {
				return hashedCandidate{}, err
			}
			doneMu.Lock()
			partialDone++
			d := partialDone
			doneMu.Unlock()
			if emit != nil {
				emit(ProgressEvent{
					Phase:      PhaseDeduping,
					FileName:   c.fi.Name,
					TotalFiles: totalCandidates,
					Done:       d,
					Detail:     "partial hash",
					Timestamp:  time.Now(),
				})
			}
			return hashedCandidate{candidate: c, hash: h}, nil
		},
		func(c candidate, err error) {
			addWarn(newOpError("dedup", c.fi.Path, "partial_hash", err))
		},
	)

	partialOut := partialPool.Run(ctx, partialIn)
	go func() {
		defer close(partialIn)
		for _, c := range partialCandidates {
			select {
			case partialIn <- c:
			case <-ctx.Done():
				return
			}
		}
	}()

	byPartial := make(map[string][]candidate)
	for hc := range partialOut {
		byPartial[hc.hash] = append(byPartial[hc.hash], hc.candidate)
	}

	// Collect only candidates with colliding partial hashes for full SHA-256.
	var fullCandidates []candidate
	for _, group := range byPartial {
		if len(group) >= 2 {
			fullCandidates = append(fullCandidates, group...)
		}
	}

	if len(fullCandidates) == 0 {
		if emit != nil {
			emit(ProgressEvent{
				Phase:      PhaseDeduping,
				TotalFiles: totalCandidates,
				Done:       totalCandidates,
				Detail:     "0 duplicates",
				Important:  true,
				Timestamp:  time.Now(),
			})
		}
		return result, warnings
	}

	// Phase 3: parallel full SHA-256.
	fullDone := 0
	fullTotal := len(fullCandidates)
	fullIn := make(chan candidate, workers*2)
	fullPool := NewWorkerPool[candidate, hashedCandidate](
		"full-hash",
		workers,
		func(ctx context.Context, c candidate) (hashedCandidate, error) {
			h, err := HashFile(c.fi.Path)
			if err != nil {
				return hashedCandidate{}, err
			}
			doneMu.Lock()
			fullDone++
			d := fullDone
			doneMu.Unlock()
			if emit != nil {
				emit(ProgressEvent{
					Phase:      PhaseDeduping,
					FileName:   c.fi.Name,
					TotalFiles: fullTotal,
					Done:       d,
					Detail:     "SHA-256",
					Timestamp:  time.Now(),
				})
			}
			return hashedCandidate{candidate: c, hash: h}, nil
		},
		func(c candidate, err error) {
			addWarn(newOpError("dedup", c.fi.Path, "sha256", err))
		},
	)

	fullOut := fullPool.Run(ctx, fullIn)
	go func() {
		defer close(fullIn)
		for _, c := range fullCandidates {
			select {
			case fullIn <- c:
			case <-ctx.Done():
				return
			}
		}
	}()

	byFull := make(map[string][]candidate)
	for hc := range fullOut {
		byFull[hc.hash] = append(byFull[hc.hash], hc.candidate)
	}

	// Phase 4: deterministically choose the winning original in each exact-hash group.
	for fullHash, group := range byFull {
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool {
			a, b := group[i], group[j]
			if a.existing != b.existing {
				return a.existing // pre-existing file in outputDir wins
			}
			aCopy := looksLikeCopyName(a.fi.Name)
			bCopy := looksLikeCopyName(b.fi.Name)
			if aCopy != bCopy {
				return !aCopy // prefer clean name over "file (1)" / "file_copy"
			}
			if !a.fi.ModTime.Equal(b.fi.ModTime) {
				return a.fi.ModTime.Before(b.fi.ModTime) // oldest modified wins
			}
			if len(a.fi.Path) != len(b.fi.Path) {
				return len(a.fi.Path) < len(b.fi.Path)
			}
			return a.fi.Path < b.fi.Path
		})

		winner := group[0]
		for _, dup := range group[1:] {
			if dup.existing {
				continue // never touch pre-existing files in outputDir
			}
			result[dup.fi.Path] = DupMatch{
				DuplicateOf: winner.fi.Path,
				SHA256:      fullHash,
				IsExisting:  winner.existing,
			}
		}
	}

	if emit != nil {
		emit(ProgressEvent{
			Phase:      PhaseDeduping,
			TotalFiles: fullTotal,
			Done:       fullTotal,
			Detail:     "complete",
			Important:  true,
			Timestamp:  time.Now(),
		})
	}

	return result, warnings
}

func looksLikeCopyName(name string) bool {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" {
		return false
	}
	return copySuffixRe.MatchString(base)
}
