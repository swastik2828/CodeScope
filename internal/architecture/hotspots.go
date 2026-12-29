package architecture

import (
	"fmt"
	"sort"
)

// ComputeHotspots calculates a normalized static architectural risk score (0..100)
// per analyzed source file by combining normalized complexity, coupling, cycle
// participation, and architectural violations.
//
// Formula (each component normalized to 0..1 before applying weights summing to 1.0):
//
//	RiskScore = 100 * (0.35 * ComplexityNorm + 0.30 * CouplingNorm + 0.20 * CycleNorm + 0.15 * ViolationNorm)
//
// This is a static structural risk indicator, NOT a bug or production-failure prediction.
func ComputeHotspots(rg *ResolvedGraphs, fileCycles, modCycles []CycleFinding, violations []Violation) []Hotspot {
	inFileCycle := make(map[string]bool)
	for _, c := range fileCycles {
		for _, n := range c.AffectedNodes {
			inFileCycle[n] = true
		}
	}
	inModCycle := make(map[string]bool)
	for _, c := range modCycles {
		for _, n := range c.AffectedNodes {
			inModCycle[n] = true
		}
	}

	violByMod := make(map[string]int)
	violByFile := make(map[string]int)
	for _, v := range violations {
		if v.SourceFile != "" {
			violByFile[v.SourceFile]++
		}
		if v.AffectedModule != "" {
			violByMod[v.AffectedModule]++
		}
	}

	paths := make([]string, 0, len(rg.FileByPath))
	for p := range rg.FileByPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	hotspots := make([]Hotspot, 0, len(paths))
	for _, p := range paths {
		f := rg.FileByPath[p]
		mod := rg.FileToModule[p]
		fanIn := rg.FileGraph.FanIn(p)
		fanOut := rg.FileGraph.FanOut(p)

		maxFuncComp := 0
		maxFuncLines := 0
		for _, s := range f.Symbols {
			if s.Complexity > maxFuncComp {
				maxFuncComp = s.Complexity
			}
			lines := s.Location.EndLine - s.Location.StartLine
			if lines > maxFuncLines {
				maxFuncLines = lines
			}
		}

		inCycle := inFileCycle[p] || inModCycle[mod]
		violCount := violByFile[p] + violByMod[mod]

		// Normalize each dimension to 0..1 using practical saturation caps.
		compNorm := clamp01(
			0.45*clamp01(float64(f.Complexity)/40.0) +
				0.30*clamp01(float64(maxFuncComp)/20.0) +
				0.15*clamp01(float64(f.Lines.Total)/500.0) +
				0.10*clamp01(float64(maxFuncLines)/100.0),
		)
		couplingNorm := clamp01(float64(fanIn+fanOut) / 16.0)
		cycleNorm := 0.0
		if inCycle {
			cycleNorm = 1.0
		}
		violNorm := clamp01(float64(violCount) / 4.0)

		cComp := round3(35.0 * compNorm)
		cCoup := round3(30.0 * couplingNorm)
		cCycle := round3(20.0 * cycleNorm)
		cViol := round3(15.0 * violNorm)
		score := round3(clamp100(cComp + cCoup + cCycle + cViol))

		category := riskCategory(score)
		explanation := fmt.Sprintf("Static risk %.1f/100 (%s): complexity=%.1f, coupling=%.1f, cycle=%.1f, violations=%.1f.", score, category, cComp, cCoup, cCycle, cViol)
		nextAction := "Monitor; no immediate structural change needed."
		switch {
		case inCycle:
			nextAction = "Break the dependency cycle involving this file first to reduce change amplification."
		case violCount > 0:
			nextAction = "Resolve the architectural boundary/layer violations affecting this module."
		case maxFuncComp > 20 || f.Lines.Total > 500:
			nextAction = "Decompose the largest/most complex functions into focused cohesive units."
		case fanIn+fanOut >= 10:
			nextAction = "Reduce fan-in/fan-out by introducing narrower interfaces or splitting responsibilities."
		}

		hotspots = append(hotspots, Hotspot{
			ID:           "hotspot-" + stableHash(p),
			Path:         p,
			Module:       mod,
			Language:     f.Language,
			RiskScore:    score,
			RiskCategory: category,
			Contributions: map[string]float64{
				"complexity": cComp,
				"coupling":   cCoup,
				"cycles":     cCycle,
				"violations": cViol,
			},
			Metrics: HotspotMetrics{
				CyclomaticComplexity: f.Complexity,
				MaxFuncComplexity:    maxFuncComp,
				Lines:                f.Lines.Total,
				MaxFuncLines:         maxFuncLines,
				FanIn:                fanIn,
				FanOut:               fanOut,
				InCycle:              inCycle,
				ViolationCount:       violCount,
			},
			Explanation: explanation,
			NextAction:  nextAction,
		})
	}

	sort.Slice(hotspots, func(i, j int) bool {
		if hotspots[i].RiskScore != hotspots[j].RiskScore {
			return hotspots[i].RiskScore > hotspots[j].RiskScore
		}
		return hotspots[i].Path < hotspots[j].Path
	})

	return hotspots
}

func riskCategory(score float64) string {
	switch {
	case score >= 75:
		return "Critical"
	case score >= 50:
		return "High"
	case score >= 25:
		return "Medium"
	default:
		return "Low"
	}
}
