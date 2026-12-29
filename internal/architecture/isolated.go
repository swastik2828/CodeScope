package architecture

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/swastik2828/CodeScope/internal/config"
)

// DetectIsolatedComponents identifies modules with no incoming dependencies, isolated
// modules, and modules unreachable from configured/conventional entry points.
// Carefully distinguishes entry points, tests, and uncertain cases to avoid false "dead code" claims.
func DetectIsolatedComponents(rg *ResolvedGraphs, cfg config.ArchitectureConfig) ([]IsolatedComponent, map[string]bool) {
	mods := make([]string, 0, len(rg.ModuleFiles))
	for m := range rg.ModuleFiles {
		mods = append(mods, m)
	}
	sort.Strings(mods)

	entryMods := make(map[string]bool)
	for _, mod := range mods {
		if isConfiguredEntryPoint(mod, rg, cfg.EntryPoints) || isConventionalEntryPoint(mod, rg) {
			entryMods[mod] = true
		}
	}

	// Compute reachability from identified entry points over the module dependency graph.
	reachable := make(map[string]bool)
	var queue []string
	for _, m := range mods {
		if entryMods[m] {
			reachable[m] = true
			queue = append(queue, m)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		n, ok := rg.ModuleGraph.Nodes[cur]
		if !ok {
			continue
		}
		for _, dep := range n.Dependencies {
			if !reachable[dep.ID] {
				reachable[dep.ID] = true
				queue = append(queue, dep.ID)
			}
		}
	}

	var results []IsolatedComponent
	for _, mod := range mods {
		fanIn := rg.ModuleGraph.FanIn(mod)
		fanOut := rg.ModuleGraph.FanOut(mod)
		extOut := len(rg.ModuleExternalDeps[mod])
		isEntry := entryMods[mod]
		isReach := reachable[mod]

		// Skip test-only modules from unused warnings.
		allTest := true
		for _, f := range rg.ModuleFiles[mod] {
			if !isTestFile(f.Path) {
				allTest = false
				break
			}
		}
		if allTest {
			continue
		}

		var label, explanation, confidence string
		switch {
		case isEntry:
			label = "entry_point"
			explanation = fmt.Sprintf("Module %q matches entry-point configuration or convention (fanIn=%d, fanOut=%d).", mod, fanIn, fanOut)
			confidence = ConfidenceHigh
		case fanIn == 0 && fanOut == 0 && extOut == 0:
			label = "isolated"
			explanation = fmt.Sprintf("Module %q has no internal or external dependencies detected; may be standalone, dynamically loaded, or unused.", mod)
			confidence = ConfidenceMedium
		case fanIn == 0 && len(entryMods) > 0 && !isReach:
			label = "potentially_unused"
			explanation = fmt.Sprintf("Module %q has no incoming internal dependencies and is unreachable from detected entry points; verify if it is a public API, plugin, or dynamic module before removal.", mod)
			confidence = ConfidenceLow
		case fanIn == 0:
			label = "uncertain"
			explanation = fmt.Sprintf("Module %q has no incoming internal dependencies (no entry points configured to confirm reachability); could be a library API or CLI entry point.", mod)
			confidence = ConfidenceLow
		default:
			continue
		}

		results = append(results, IsolatedComponent{
			ID:          "iso-" + stableHash(mod),
			Module:      mod,
			Language:    rg.ModuleLang[mod],
			Label:       label,
			FanIn:       fanIn,
			FanOut:      fanOut,
			Reachable:   isReach,
			Explanation: explanation,
			Confidence:  confidence,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Module < results[j].Module
	})
	return results, entryMods
}

func isConfiguredEntryPoint(mod string, rg *ResolvedGraphs, patterns []string) bool {
	for _, pat := range patterns {
		if matchGlob(pat, mod) {
			return true
		}
		for _, f := range rg.ModuleFiles[mod] {
			if matchGlob(pat, f.Path) {
				return true
			}
		}
	}
	return false
}

func isConventionalEntryPoint(mod string, rg *ResolvedGraphs) bool {
	low := strings.ToLower(mod)
	if low == "cmd" || strings.HasPrefix(low, "cmd/") {
		return true
	}
	for _, f := range rg.ModuleFiles[mod] {
		base := strings.ToLower(path.Base(f.Path))
		if base == "main.go" && f.Package == "main" {
			return true
		}
		if base == "__main__.py" || base == "manage.py" || base == "wsgi.py" || base == "asgi.py" {
			return true
		}
		if (base == "index.js" || base == "index.ts" || base == "main.js" || base == "main.ts" || base == "app.js" || base == "app.ts" || base == "server.js" || base == "server.ts") && (mod == "root" || mod == "src") {
			return true
		}
	}
	return false
}
