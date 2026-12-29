package architecture

import (
	"fmt"
	"sort"
	"strings"

	"github.com/swastik2828/CodeScope/internal/config"
)

// defaultLayerRank encodes standard Clean/Layered Architecture dependency direction.
// Lower rank may depend on higher rank (e.g., presentation -> api -> application -> domain).
// Reverse edges are flagged ONLY when both endpoint layers have confidence >= MinLayerConfidence.
var defaultLayerRank = map[string]int{
	"presentation":   1,
	"api":            2,
	"application":    3,
	"infrastructure": 4,
	"data":           4,
	"domain":         5,
}

// DetectViolations evaluates configured dependency rules, forbidden imports, boundary
// rules, excessive fan-out, and high-confidence layer direction/cycle rules.
func DetectViolations(
	rg *ResolvedGraphs,
	layerMap map[string]LayerAssignment,
	modCycles []CycleFinding,
	coupling []CouplingMetrics,
	cfg config.ArchitectureConfig,
) []Violation {
	minConf := cfg.MinLayerConfidence
	if minConf <= 0 {
		minConf = 0.65
	}
	maxFanOut := cfg.CouplingThresholds.MaxFanOut
	if maxFanOut <= 0 {
		maxFanOut = 12
	}

	applyOverride := func(ruleID, defSev string) string {
		if ov, ok := cfg.SeverityOverrides[ruleID]; ok && ov != "" {
			return normalizeSeverity(ov)
		}
		return normalizeSeverity(defSev)
	}

	var violations []Violation
	seen := make(map[string]struct{})
	add := func(v Violation) {
		if _, dup := seen[v.ID]; dup {
			return
		}
		seen[v.ID] = struct{}{}
		v.Severity = applyOverride(v.RuleID, v.Severity)
		violations = append(violations, v)
	}

	hasUserRules := len(cfg.DependencyRules) > 0
	userAllowed := make(map[string]map[string]bool, len(cfg.DependencyRules))
	userRuleSev := make(map[string]string, len(cfg.DependencyRules))
	for _, r := range cfg.DependencyRules {
		from := strings.ToLower(strings.TrimSpace(r.From))
		allowed := make(map[string]bool, len(r.MayDependOn))
		for _, tgt := range r.MayDependOn {
			allowed[strings.ToLower(strings.TrimSpace(tgt))] = true
		}
		// Always allow same-layer dependencies unless explicitly modeled otherwise.
		allowed[from] = true
		userAllowed[from] = allowed
		sev := r.Severity
		if sev == "" {
			sev = SeverityHigh
		}
		userRuleSev[from] = sev
	}

	// Build module boundary lookup.
	modBoundary := make(map[string]config.ModuleBoundary)
	for _, b := range cfg.ModuleBoundaries {
		for mod := range rg.ModuleFiles {
			for _, pat := range b.Patterns {
				if matchGlob(pat, mod) {
					modBoundary[mod] = b
					break
				}
			}
		}
	}

	// Pre-index raw internal edges by (fromModule, toModule) to keep boundary checks O(E_raw).
	rawByModPair := make(map[string][]ArchEdge)
	for _, re := range rg.ModuleAllRawEdges {
		if re.Resolution != ResolutionInternal || isTestFile(re.From) {
			continue
		}
		fm := rg.FileToModule[re.From]
		tm := rg.FileToModule[re.To]
		if fm != "" && tm != "" && fm != tm {
			key := fm + "->" + tm
			rawByModPair[key] = append(rawByModPair[key], re)
		}
	}

	// 1. Evaluate module-level dependency edges against user rules & high-confidence defaults.
	for _, e := range rg.ModuleArchGraph.Edges {
		if e.Resolution != ResolutionInternal {
			continue
		}
		fromLayer := layerMap[e.From]
		toLayer := layerMap[e.To]

		// Explicit user-defined dependency rules.
		if hasUserRules {
			if allowed, ok := userAllowed[fromLayer.Layer]; ok && !allowed[toLayer.Layer] {
				ruleID := "ARCH-DEP-RULE"
				id := "viol-" + stableHash(ruleID, e.From, e.To)
				expected := fmt.Sprintf("layer %q may only depend on %s", fromLayer.Layer, formatAllowedList(allowed, fromLayer.Layer))
				add(Violation{
					ID:             id,
					RuleID:         ruleID,
					RuleName:       "Disallowed Layer Dependency",
					Severity:       userRuleSev[fromLayer.Layer],
					AffectedModule: e.From,
					TargetModule:   e.To,
					DependencyPath: []string{e.From, e.To},
					Explanation:    fmt.Sprintf("Module %q (layer %q) depends on module %q (layer %q), which is forbidden by dependency_rules.", e.From, fromLayer.Layer, e.To, toLayer.Layer),
					ExpectedRule:   expected,
					ActualRelation: fmt.Sprintf("%s (%s) -> %s (%s)", e.From, fromLayer.Layer, e.To, toLayer.Layer),
					Remediation:    fmt.Sprintf("Invert the dependency using an interface in %q or move the shared contract to an allowed layer.", fromLayer.Layer),
					Confidence:     ConfidenceHigh,
				})
				continue
			}
		} else {
			// Conservative inferred-layer checks only when BOTH endpoints meet min layer confidence.
			if fromLayer.Confidence >= minConf && toLayer.Confidence >= minConf && fromLayer.Layer != "unknown" && toLayer.Layer != "unknown" {
				if fromLayer.Layer == "domain" && (toLayer.Layer == "presentation" || toLayer.Layer == "api" || toLayer.Layer == "infrastructure" || toLayer.Layer == "data") {
					ruleID := "ARCH-DOMAIN-LEAK"
					id := "viol-" + stableHash(ruleID, e.From, e.To)
					sev := SeverityHigh
					if toLayer.Layer == "infrastructure" || toLayer.Layer == "data" {
						sev = SeverityMedium
					}
					add(Violation{
						ID:             id,
						RuleID:         ruleID,
						RuleName:       "Domain Layer Reverse Dependency",
						Severity:       sev,
						AffectedModule: e.From,
						TargetModule:   e.To,
						DependencyPath: []string{e.From, e.To},
						Explanation:    fmt.Sprintf("Domain module %q depends on %s module %q (inferred with confidence %.2f/%.2f).", e.From, toLayer.Layer, e.To, fromLayer.Confidence, toLayer.Confidence),
						ExpectedRule:   "domain layer should not depend on presentation, api, infrastructure, or data layers",
						ActualRelation: fmt.Sprintf("%s (domain) -> %s (%s)", e.From, e.To, toLayer.Layer),
						Remediation:    "Define an interface/port inside domain and implement it in infrastructure/data via dependency inversion.",
						Confidence:     ConfidenceMedium,
					})
				} else if fromLayer.Layer == "presentation" && (toLayer.Layer == "data" || toLayer.Layer == "infrastructure") {
					ruleID := "ARCH-PRESENTATION-INFRA"
					id := "viol-" + stableHash(ruleID, e.From, e.To)
					add(Violation{
						ID:             id,
						RuleID:         ruleID,
						RuleName:       "Presentation Depends Directly on Data/Infrastructure",
						Severity:       SeverityMedium,
						AffectedModule: e.From,
						TargetModule:   e.To,
						DependencyPath: []string{e.From, e.To},
						Explanation:    fmt.Sprintf("Presentation module %q directly depends on %s module %q.", e.From, toLayer.Layer, e.To),
						ExpectedRule:   "presentation should communicate through application/service layers rather than directly accessing data/infrastructure",
						ActualRelation: fmt.Sprintf("%s (presentation) -> %s (%s)", e.From, e.To, toLayer.Layer),
						Remediation:    "Route access through an application service or use-case interface.",
						Confidence:     ConfidenceMedium,
					})
				} else if fr, fok := defaultLayerRank[fromLayer.Layer]; fok {
					if tr, tok := defaultLayerRank[toLayer.Layer]; tok && fr > tr && fromLayer.Layer != "infrastructure" && fromLayer.Layer != "data" {
						ruleID := "ARCH-REVERSE-DEP"
						id := "viol-" + stableHash(ruleID, e.From, e.To)
						add(Violation{
							ID:             id,
							RuleID:         ruleID,
							RuleName:       "Reverse Layer Dependency",
							Severity:       SeverityMedium,
							AffectedModule: e.From,
							TargetModule:   e.To,
							DependencyPath: []string{e.From, e.To},
							Explanation:    fmt.Sprintf("Inner layer module %q (%s) depends on outer layer module %q (%s).", e.From, fromLayer.Layer, e.To, toLayer.Layer),
							ExpectedRule:   "dependencies should flow inward toward higher-stability domain layers",
							ActualRelation: fmt.Sprintf("%s (%s) -> %s (%s)", e.From, fromLayer.Layer, e.To, toLayer.Layer),
							Remediation:    "Extract shared types or interfaces into the lower-level layer to restore dependency direction.",
							Confidence:     ConfidenceMedium,
						})
					}
				}
			}
		}

		// Cross-boundary encapsulation check.
		if tgtB, hasB := modBoundary[e.To]; hasB && len(tgtB.Public) > 0 {
			if srcB, srcHasB := modBoundary[e.From]; !srcHasB || srcB.Name != tgtB.Name {
				for _, re := range rawByModPair[e.From+"->"+e.To] {
					isPub := false
					for _, pub := range tgtB.Public {
						if matchGlob(pub, re.To) {
							isPub = true
							break
						}
					}
					if !isPub {
						ruleID := "ARCH-BOUNDARY"
						id := "viol-" + stableHash(ruleID, re.From, re.To)
						add(Violation{
							ID:             id,
							RuleID:         ruleID,
							RuleName:       "Cross-Boundary Private Import",
							Severity:       SeverityHigh,
							AffectedModule: e.From,
							SourceFile:     re.From,
							TargetModule:   e.To,
							DependencyPath: []string{re.From, re.To},
							Explanation:    fmt.Sprintf("File %q crosses boundary %q to import non-public file %q.", re.From, tgtB.Name, re.To),
							ExpectedRule:   fmt.Sprintf("external modules may only import public entry points of boundary %q", tgtB.Name),
							ActualRelation: fmt.Sprintf("%s -> %s", re.From, re.To),
							Remediation:    fmt.Sprintf("Expose the required contract through a public file of %q.", tgtB.Name),
							Confidence:     ConfidenceHigh,
						})
					}
				}
			}
		}
	}

	// 2. Forbidden import rules (evaluated against raw file imports, internal or external).
	if len(cfg.ForbiddenImports) > 0 {
		for _, re := range rg.ModuleAllRawEdges {
			fromMod := rg.FileToModule[re.From]
			for _, rule := range cfg.ForbiddenImports {
				if matchGlob(rule.From, re.From) || matchGlob(rule.From, fromMod) {
					if matchGlob(rule.Target, re.RawImport) || matchGlob(rule.Target, re.To) {
						ruleID := "ARCH-FORBIDDEN-IMPORT"
						sev := rule.Severity
						if sev == "" {
							sev = SeverityHigh
						}
						reason := rule.Reason
						if reason == "" {
							reason = "disallowed by forbidden_imports rule"
						}
						id := "viol-" + stableHash(ruleID, re.From, re.RawImport)
						add(Violation{
							ID:             id,
							RuleID:         ruleID,
							RuleName:       "Forbidden Import",
							Severity:       sev,
							AffectedModule: fromMod,
							SourceFile:     re.From,
							TargetModule:   re.To,
							DependencyPath: []string{re.From, re.To},
							Explanation:    fmt.Sprintf("File %q imports forbidden target %q (%s).", re.From, re.RawImport, reason),
							ExpectedRule:   fmt.Sprintf("files matching %q must not import %q", rule.From, rule.Target),
							ActualRelation: fmt.Sprintf("%s -> %s", re.From, re.RawImport),
							Remediation:    fmt.Sprintf("Remove the import of %q or route it through an approved abstraction.", re.RawImport),
							Confidence:     ConfidenceHigh,
						})
					}
				}
			}
		}
	}

	// 3. Layer-level cycles.
	for _, c := range modCycles {
		seenLayers := make(map[string]bool)
		var layers []string
		for _, m := range c.AffectedNodes {
			la := layerMap[m]
			if la.Layer != "" && la.Layer != "unknown" && la.Confidence >= minConf && !seenLayers[la.Layer] {
				seenLayers[la.Layer] = true
				layers = append(layers, la.Layer)
			}
		}
		sort.Strings(layers)
		if len(layers) >= 2 {
			ruleID := "ARCH-LAYER-CYCLE"
			id := "viol-" + stableHash(ruleID, c.ID)
			add(Violation{
				ID:             id,
				RuleID:         ruleID,
				RuleName:       "Circular Dependency Between Layers",
				Severity:       SeverityHigh,
				AffectedModule: strings.Join(c.AffectedNodes, ", "),
				DependencyPath: c.RepresentativePath,
				Explanation:    fmt.Sprintf("Cyclic module component spans multiple layers (%s).", strings.Join(layers, " <-> ")),
				ExpectedRule:   "architectural layers should form a directed acyclic graph (DAG)",
				ActualRelation: strings.Join(c.RepresentativePath, " -> "),
				Remediation:    "Break the cycle by extracting shared interfaces into a neutral lower-level package or using event/callback inversion.",
				Confidence:     ConfidenceHigh,
			})
		}
	}

	// 4. Excessive fan-out violations.
	for _, cm := range coupling {
		if cm.FanOut > maxFanOut {
			ruleID := "ARCH-EXCESSIVE-FANOUT"
			id := "viol-" + stableHash(ruleID, cm.Module)
			add(Violation{
				ID:             id,
				RuleID:         ruleID,
				RuleName:       "Excessive Module Fan-Out",
				Severity:       SeverityMedium,
				AffectedModule: cm.Module,
				Explanation:    fmt.Sprintf("Module %q has %d outgoing internal dependencies, exceeding the configured threshold of %d.", cm.Module, cm.FanOut, maxFanOut),
				ExpectedRule:   fmt.Sprintf("module fan-out should be <= %d", maxFanOut),
				ActualRelation: fmt.Sprintf("%s -> %d internal modules", cm.Module, cm.FanOut),
				Remediation:    "Split responsibilities or introduce a facade/orchestrator boundary to reduce outgoing coupling.",
				Confidence:     ConfidenceHigh,
			})
		}
	}

	sort.Slice(violations, func(i, j int) bool {
		ri, rj := severityRank(violations[i].Severity), severityRank(violations[j].Severity)
		if ri != rj {
			return ri > rj
		}
		return violations[i].ID < violations[j].ID
	})

	return violations
}

func formatAllowedList(allowed map[string]bool, self string) string {
	var list []string
	for k := range allowed {
		if k != self {
			list = append(list, k)
		}
	}
	sort.Strings(list)
	if len(list) == 0 {
		return "no other layers"
	}
	return "[" + strings.Join(list, ", ") + "]"
}
