package ai

import "github.com/hariharen9/organice/internal/detect"

// ClassifyByHeuristic delegates to the shared engine-independent heuristics package.
func ClassifyByHeuristic(filename string) (string, string) {
	return detect.ClassifyByHeuristic(filename)
}
