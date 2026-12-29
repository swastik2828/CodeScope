package architecture

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/swastik2828/CodeScope/internal/config"
)

// ComputeCoupling calculates Robert C. Martin coupling metrics (Ca, Ce, Instability),
// fan-in/fan-out, cross-module dependencies, and concentration per internal module.
func ComputeCoupling(rg *ResolvedGraphs, thresholds config.CouplingThresholds) ([]CouplingMetrics, []string) {
	if thresholds.MaxFanOut <= 0 {
		thresholds.MaxFanOut = 12
	}
	if thresholds.MaxFanIn <= 0 {
		thresholds.MaxFanIn = 15
	}
	if thresholds.MaxCrossModule <= 0 {
		thresholds.MaxCrossModule = 10
	}
	if thresholds.HighInstability <= 0 {
		thresholds.HighInstability = 0.80
	}
	if thresholds.HighConcentration <= 0 {
		thresholds.HighConcentration = 0.50
	}
	if thresholds.MinCouplingForHotspot <= 0 {
		thresholds.MinCouplingForHotspot = 5
	}

	// Count unique (fromFile, toModule) production import pairs so multi-file Go target packages
	// do not artificially inflate cross-module edge counts or dependency concentration.
	modOutWeights := make(map[string]map[string]int)
	seenFileToMod := make(map[string]struct{})
	for _, e := range rg.ModuleAllRawEdges {
		if e.Resolution != ResolutionInternal || isTestFile(e.From) || isTestFile(e.To) {
			continue
		}
		fm := rg.FileToModule[e.From]
		tm := rg.FileToModule[e.To]
		if fm == "" || tm == "" || fm == tm {
			continue
		}
		pairKey := e.From + "->" + tm
		if _, dup := seenFileToMod[pairKey]; dup {
			continue
		}
		seenFileToMod[pairKey] = struct{}{}
		if modOutWeights[fm] == nil {
			modOutWeights[fm] = make(map[string]int)
		}
		modOutWeights[fm][tm]++
	}

	mods := make([]string, 0, len(rg.ModuleFiles))
	for m := range rg.ModuleFiles {
		mods = append(mods, m)
	}
	sort.Strings(mods)

	results := make([]CouplingMetrics, 0, len(mods))
	var hotspots []string

	for _, mod := range mods {
		ca := rg.ModuleGraph.FanIn(mod)
		ce := rg.ModuleGraph.FanOut(mod)
		extCount := len(rg.ModuleExternalDeps[mod])

		var instPtr *float64
		instStatus := "undefined"
		if ca+ce > 0 {
			val := round3(float64(ce) / float64(ca+ce))
			instPtr = &val
			instStatus = "computed"
		}

		// Compute dependency concentration (share of outgoing cross-module edges targeting the single top module).
		totalOutW := 0
		topW := 0
		topDep := ""
		crossMod := 0
		for tgt, w := range modOutWeights[mod] {
			totalOutW += w
			crossMod += w
			if w > topW || (w == topW && tgt < topDep) {
				topW = w
				topDep = tgt
			}
		}
		concentration := 0.0
		if totalOutW > 0 {
			concentration = round3(float64(topW) / float64(totalOutW))
		}

		var flags []string
		var reasons []string

		if ce > thresholds.MaxFanOut {
			flags = append(flags, "excessive_fan_out")
			reasons = append(reasons, fmt.Sprintf("outgoing module dependencies (%d) exceed threshold (%d)", ce, thresholds.MaxFanOut))
		}
		if ca > thresholds.MaxFanIn {
			flags = append(flags, "excessive_fan_in")
			reasons = append(reasons, fmt.Sprintf("incoming module dependencies (%d) exceed threshold (%d)", ca, thresholds.MaxFanIn))
		}
		if crossMod > thresholds.MaxCrossModule {
			flags = append(flags, "high_cross_module")
			reasons = append(reasons, fmt.Sprintf("cross-module edge count (%d) exceeds threshold (%d)", crossMod, thresholds.MaxCrossModule))
		}
		if instPtr != nil && *instPtr >= thresholds.HighInstability && ce >= thresholds.MinCouplingForHotspot {
			flags = append(flags, "high_instability")
			reasons = append(reasons, fmt.Sprintf("instability (%.2f) is >= %.2f with Ce=%d", *instPtr, thresholds.HighInstability, ce))
		}
		if concentration >= thresholds.HighConcentration && totalOutW >= thresholds.MinCouplingForHotspot && ce >= 2 {
			flags = append(flags, "dependency_concentration")
			reasons = append(reasons, fmt.Sprintf("%.0f%% of outgoing edges concentrate on module %q", concentration*100, topDep))
		}
		if ca+ce >= thresholds.MinCouplingForHotspot*2 && ca > 0 && ce > 0 {
			flags = append(flags, "fragile_boundary")
			reasons = append(reasons, fmt.Sprintf("high combined coupling (Ca=%d, Ce=%d) creates change-propagation risk", ca, ce))
		}

		explanation := "Balanced module coupling within configured thresholds."
		if len(reasons) > 0 {
			explanation = strings.Join(reasons, "; ") + "."
			hotspots = append(hotspots, mod)
		} else if ca+ce == 0 {
			explanation = "No internal module dependencies detected; instability is undefined (Ca=0, Ce=0)."
		}

		results = append(results, CouplingMetrics{
			Module:               mod,
			Language:             rg.ModuleLang[mod],
			AfferentCoupling:     ca,
			EfferentCoupling:     ce,
			Instability:          instPtr,
			InstabilityStatus:    instStatus,
			FanIn:                ca,
			FanOut:               ce,
			CrossModuleDeps:      crossMod,
			Concentration:        concentration,
			TopDependency:        topDep,
			ExternalDependencies: extCount,
			Flags:                flags,
			Explanation:          explanation,
		})
	}

	sort.Strings(hotspots)
	return results, hotspots
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}
