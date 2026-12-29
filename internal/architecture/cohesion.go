package architecture

import (
	"fmt"
	"sort"

	"github.com/swastik2828/CodeScope/internal/config"
)

// ComputeCohesion produces structural cohesion indicators per module using internal
// file relationships, shared dependency pairs, and internal-vs-external reference ratios.
// Explicitly reports confidence because import-level analysis cannot prove semantic cohesion.
func ComputeCohesion(rg *ResolvedGraphs, thresholds config.CouplingThresholds) []CohesionMetrics {
	lowThreshold := thresholds.LowCohesion
	if lowThreshold <= 0 {
		lowThreshold = 0.30
	}

	// Build internal adjacency within each module and external target sets per file.
	internalEdgeSet := make(map[string]map[string]struct{})
	fileDeps := make(map[string]map[string]struct{})
	for _, e := range rg.ModuleAllRawEdges {
		if e.Resolution == ResolutionInternal {
			fm := rg.FileToModule[e.From]
			tm := rg.FileToModule[e.To]
			if fm != "" && fm == tm {
				if internalEdgeSet[fm] == nil {
					internalEdgeSet[fm] = make(map[string]struct{})
				}
				internalEdgeSet[fm][e.From+"->"+e.To] = struct{}{}
			}
			if fileDeps[e.From] == nil {
				fileDeps[e.From] = make(map[string]struct{})
			}
			fileDeps[e.From][e.To] = struct{}{}
		}
	}

	mods := make([]string, 0, len(rg.ModuleFiles))
	for m := range rg.ModuleFiles {
		mods = append(mods, m)
	}
	sort.Strings(mods)

	results := make([]CohesionMetrics, 0, len(mods))
	for _, mod := range mods {
		mfiles := rg.ModuleFiles[mod]
		n := len(mfiles)
		internalRel := len(internalEdgeSet[mod])
		extCount := len(rg.ModuleExternalDeps[mod])
		ceInternal := rg.ModuleGraph.FanOut(mod)

		// Count unordered pairs of files in the module that share at least one dependency target.
		sharedPairs := 0
		if n >= 2 {
			for i := 0; i < n; i++ {
				di := fileDeps[mfiles[i].Path]
				if len(di) == 0 {
					continue
				}
				for j := i + 1; j < n; j++ {
					dj := fileDeps[mfiles[j].Path]
					if hasOverlap(di, dj) {
						sharedPairs++
					}
				}
			}
		}

		// Go files inside the same directory share package scope even without explicit file imports.
		isGoPackage := rg.ModuleLang[mod] == "go" && n > 1

		var indicator float64
		var confidence string
		var explanation string

		if n <= 1 {
			// Single-file module: structural cohesion from inter-file relationships cannot be meaningfully scored low.
			symbolCount := 0
			if n == 1 {
				symbolCount = len(mfiles[0].Symbols)
			}
			extDenom := extCount + ceInternal + 1
			indicator = round3(clamp01(0.70 + 0.30*(1.0/float64(extDenom))))
			if symbolCount == 0 {
				indicator = 0.50
			}
			confidence = ConfidenceLow
			explanation = fmt.Sprintf("Single-file module (%d symbols, %d external deps); structural cohesion relies on internal imports and cannot measure intra-file semantic cohesion.", symbolCount, extCount)
		} else {
			possiblePairs := n * (n - 1) / 2
			internalDensity := clamp01(float64(internalRel) / float64(possiblePairs))
			sharedRatio := clamp01(float64(sharedPairs) / float64(possiblePairs))
			totalDeps := internalRel + ceInternal + extCount
			internalRatio := 0.5
			if totalDeps > 0 {
				internalRatio = float64(internalRel) / float64(totalDeps)
			}
			if isGoPackage {
				// Go files in one package compile together; reflect shared package membership conservatively.
				indicator = round3(clamp01(0.45 + 0.30*sharedRatio + 0.25*internalRatio))
				confidence = ConfidenceLow
				explanation = fmt.Sprintf("Go package with %d files (%d shared-dependency pairs, %d external deps). Go intra-package calls are not tracked as file imports, so cohesion confidence is Low.", n, sharedPairs, extCount)
			} else {
				indicator = round3(clamp01(0.40*internalDensity + 0.35*sharedRatio + 0.25*internalRatio))
				if totalDeps >= 3 {
					confidence = ConfidenceMedium
				} else {
					confidence = ConfidenceLow
				}
				explanation = fmt.Sprintf("Module has %d files, %d internal file imports, %d shared-dependency pairs, and %d external deps (indicator=%.2f; import-based proxy, not semantic truth).", n, internalRel, sharedPairs, extCount, indicator)
			}
		}

		low := n >= 3 && indicator < lowThreshold && confidence != ConfidenceLow
		if !low && n >= 3 && indicator < lowThreshold && !isGoPackage && (ceInternal+extCount) >= 3 {
			low = true
		}

		results = append(results, CohesionMetrics{
			Module:             mod,
			Language:           rg.ModuleLang[mod],
			CohesionIndicator:  indicator,
			InternalComponents: n,
			InternalRelations:  internalRel,
			SharedDepPairs:     sharedPairs,
			ExternalDepCount:   extCount,
			LowCohesion:        low,
			Confidence:         confidence,
			Explanation:        explanation,
		})
	}
	return results
}

func hasOverlap(a, b map[string]struct{}) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	for k := range a {
		if _, ok := b[k]; ok {
			return true
		}
	}
	return false
}
