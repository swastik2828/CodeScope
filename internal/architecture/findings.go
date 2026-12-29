package architecture

import (
	"fmt"
	"sort"
	"strings"
)

// AggregateFindings consolidates outputs from all architecture sub-engines into a
// deduplicated, prioritized list of Findings and actionable Recommendations.
func AggregateFindings(
	fileCycles, modCycles []CycleFinding,
	coupling []CouplingMetrics,
	cohesion []CohesionMetrics,
	violations []Violation,
	hotspots []Hotspot,
	isolated []IsolatedComponent,
) ([]Finding, []Recommendation) {
	var findings []Finding
	seenFP := make(map[string]struct{})

	add := func(f Finding) {
		if f.Fingerprint == "" {
			f.Fingerprint = stableHash(f.Category, f.RuleID, f.Title, strings.Join(f.AffectedModules, ","))
		}
		if _, dup := seenFP[f.Fingerprint]; dup {
			return
		}
		seenFP[f.Fingerprint] = struct{}{}
		if f.ID == "" {
			f.ID = "arch-" + f.Fingerprint
		}
		findings = append(findings, f)
	}

	// 1. Cycles (module & file level).
	for _, c := range modCycles {
		add(Finding{
			ID:              c.ID,
			RuleID:          "ARCH-CYCLE-MODULE",
			Category:        "cycle",
			Severity:        c.Severity,
			Title:           fmt.Sprintf("Module Circular Dependency (%d modules)", c.NodeCount),
			Description:     c.Explanation,
			AffectedModules: c.AffectedNodes,
			Evidence:        []string{"Cycle path: " + strings.Join(c.RepresentativePath, " -> "), fmt.Sprintf("Internal edges inside SCC: %d", c.InternalEdgeCount)},
			Impact:          "Prevents independent builds/testing and amplifies change propagation across modules.",
			Remediation:     c.Remediation,
			Confidence:      ConfidenceHigh,
			Fingerprint:     stableHash("cycle", "module", strings.Join(c.AffectedNodes, ",")),
		})
	}
	for _, c := range fileCycles {
		add(Finding{
			ID:            c.ID,
			RuleID:        "ARCH-CYCLE-FILE",
			Category:      "cycle",
			Severity:      c.Severity,
			Title:         fmt.Sprintf("File Circular Dependency (%d files)", c.NodeCount),
			Description:   c.Explanation,
			AffectedFiles: c.AffectedNodes,
			Evidence:      []string{"Cycle path: " + strings.Join(c.RepresentativePath, " -> "), fmt.Sprintf("Internal edges inside SCC: %d", c.InternalEdgeCount)},
			Impact:        "Tightly binds files together, complicating refactoring and unit testing.",
			Remediation:   c.Remediation,
			Confidence:    ConfidenceHigh,
			Fingerprint:   stableHash("cycle", "file", strings.Join(c.AffectedNodes, ",")),
		})
	}

	// 2. Architectural violations.
	for _, v := range violations {
		var files []string
		if v.SourceFile != "" {
			files = append(files, v.SourceFile)
		}
		var mods []string
		if v.AffectedModule != "" {
			mods = append(mods, v.AffectedModule)
		}
		if v.TargetModule != "" {
			mods = append(mods, v.TargetModule)
		}
		add(Finding{
			ID:              v.ID,
			RuleID:          v.RuleID,
			Category:        "violation",
			Severity:        v.Severity,
			Title:           v.RuleName,
			Description:     v.Explanation,
			AffectedFiles:   files,
			AffectedModules: mods,
			Evidence:        []string{"Expected: " + v.ExpectedRule, "Actual: " + v.ActualRelation},
			Impact:          "Erodes architectural boundaries and increases long-term maintenance cost.",
			Remediation:     v.Remediation,
			Confidence:      v.Confidence,
			Fingerprint:     stableHash("violation", v.RuleID, v.AffectedModule, v.TargetModule, v.SourceFile),
		})
	}

	// 3. Coupling hotspots.
	for _, cm := range coupling {
		if len(cm.Flags) == 0 {
			continue
		}
		sev := SeverityMedium
		for _, fl := range cm.Flags {
			if fl == "excessive_fan_out" || fl == "fragile_boundary" {
				sev = SeverityHigh
				break
			}
		}
		add(Finding{
			RuleID:          "ARCH-COUPLING",
			Category:        "coupling",
			Severity:        sev,
			Title:           fmt.Sprintf("High Coupling in Module %q", cm.Module),
			Description:     cm.Explanation,
			AffectedModules: []string{cm.Module},
			Evidence:        []string{fmt.Sprintf("Ca=%d, Ce=%d, CrossModule=%d, Concentration=%.2f", cm.AfferentCoupling, cm.EfferentCoupling, cm.CrossModuleDeps, cm.Concentration)},
			Impact:          "Changes inside or adjacent to this module carry elevated ripple-effect risk.",
			Remediation:     "Split responsibilities or introduce narrow interfaces to reduce outgoing/incoming dependencies.",
			Confidence:      ConfidenceHigh,
			Fingerprint:     stableHash("coupling", cm.Module),
		})
	}

	// 4. Low cohesion indicators.
	for _, ch := range cohesion {
		if !ch.LowCohesion {
			continue
		}
		add(Finding{
			RuleID:          "ARCH-COHESION",
			Category:        "cohesion",
			Severity:        SeverityLow,
			Title:           fmt.Sprintf("Potentially Low Cohesion in Module %q", ch.Module),
			Description:     ch.Explanation,
			AffectedModules: []string{ch.Module},
			Evidence:        []string{fmt.Sprintf("Indicator=%.2f, Files=%d, InternalRelations=%d, ExternalDeps=%d", ch.CohesionIndicator, ch.InternalComponents, ch.InternalRelations, ch.ExternalDepCount)},
			Impact:          "Unrelated responsibilities grouped together make modules harder to comprehend and change safely.",
			Remediation:     "Review whether this module mixes distinct responsibilities and split cohesive subgroups into separate modules.",
			Confidence:      ch.Confidence,
			Fingerprint:     stableHash("cohesion", ch.Module),
		})
	}

	// 5. Critical/High complexity hotspots (cap top 10 to keep output focused).
	hotspotLimit := 10
	hotspotCount := 0
	for _, h := range hotspots {
		if h.RiskCategory != "Critical" && h.RiskCategory != "High" {
			continue
		}
		if hotspotCount >= hotspotLimit {
			break
		}
		hotspotCount++
		sev := SeverityMedium
		if h.RiskCategory == "Critical" {
			sev = SeverityHigh
		}
		add(Finding{
			RuleID:          "ARCH-HOTSPOT",
			Category:        "hotspot",
			Severity:        sev,
			Title:           fmt.Sprintf("%s Static Risk Hotspot: %s", h.RiskCategory, h.Path),
			Description:     h.Explanation,
			AffectedFiles:   []string{h.Path},
			AffectedModules: []string{h.Module},
			Evidence:        []string{fmt.Sprintf("RiskScore=%.1f, Cyclomatic=%d, MaxFuncComplexity=%d, LOC=%d, FanIn=%d, FanOut=%d", h.RiskScore, h.Metrics.CyclomaticComplexity, h.Metrics.MaxFuncComplexity, h.Metrics.Lines, h.Metrics.FanIn, h.Metrics.FanOut)},
			Impact:          "Concentrated complexity and coupling make changes slower and more error-prone.",
			Remediation:     h.NextAction,
			Confidence:      ConfidenceHigh,
			Fingerprint:     stableHash("hotspot", h.Path),
		})
	}

	// 6. Isolated / potentially unused modules (excluding entry points).
	for _, iso := range isolated {
		if iso.Label != "isolated" && iso.Label != "potentially_unused" {
			continue
		}
		add(Finding{
			RuleID:          "ARCH-ISOLATED",
			Category:        "isolated",
			Severity:        SeverityInformational,
			Title:           fmt.Sprintf("%s Module: %s", capitalize(iso.Label), iso.Module),
			Description:     iso.Explanation,
			AffectedModules: []string{iso.Module},
			Evidence:        []string{fmt.Sprintf("Label=%s, FanIn=%d, FanOut=%d, Reachable=%v", iso.Label, iso.FanIn, iso.FanOut, iso.Reachable)},
			Impact:          "Potentially obsolete or unreferenced modules increase maintenance surface area.",
			Remediation:     "Confirm whether this module is a public API, plugin, or dynamically loaded component before archiving or removing it.",
			Confidence:      iso.Confidence,
			Fingerprint:     stableHash("isolated", iso.Module),
		})
	}

	sort.Slice(findings, func(i, j int) bool {
		ri, rj := severityRank(findings[i].Severity), severityRank(findings[j].Severity)
		if ri != rj {
			return ri > rj
		}
		if findings[i].Category != findings[j].Category {
			return findings[i].Category < findings[j].Category
		}
		return findings[i].ID < findings[j].ID
	})

	recs := buildRecommendations(findings)
	return findings, recs
}

func buildRecommendations(findings []Finding) []Recommendation {
	type group struct {
		category string
		severity string
		title    string
		rationale string
		action   string
		mods     map[string]bool
		ids      []string
	}
	groups := make(map[string]*group)

	for _, f := range findings {
		key := f.Category + ":" + f.RuleID
		g, ok := groups[key]
		if !ok {
			title, rationale, action := recommendationTemplate(f)
			g = &group{
				category:  f.Category,
				severity:  f.Severity,
				title:     title,
				rationale: rationale,
				action:    action,
				mods:      make(map[string]bool),
			}
			groups[key] = g
		} else if severityRank(f.Severity) > severityRank(g.severity) {
			g.severity = f.Severity
		}
		g.ids = append(g.ids, f.ID)
		for _, m := range f.AffectedModules {
			if m != "" {
				g.mods[m] = true
			}
		}
	}

	recs := make([]Recommendation, 0, len(groups))
	for key, g := range groups {
		mods := make([]string, 0, len(g.mods))
		for m := range g.mods {
			mods = append(mods, m)
		}
		sort.Strings(mods)
		sort.Strings(g.ids)
		recs = append(recs, Recommendation{
			ID:              "rec-" + stableHash(key),
			Severity:        g.severity,
			Category:        g.category,
			Title:           g.title,
			Rationale:       fmt.Sprintf("%s (%d finding(s)).", g.rationale, len(g.ids)),
			Action:          g.action,
			AffectedModules: mods,
			FindingIDs:      g.ids,
		})
	}

	sort.Slice(recs, func(i, j int) bool {
		ri, rj := severityRank(recs[i].Severity), severityRank(recs[j].Severity)
		if ri != rj {
			return ri > rj
		}
		if len(recs[i].FindingIDs) != len(recs[j].FindingIDs) {
			return len(recs[i].FindingIDs) > len(recs[j].FindingIDs)
		}
		return recs[i].ID < recs[j].ID
	})

	for i := range recs {
		recs[i].Priority = i + 1
	}
	return recs
}

func recommendationTemplate(f Finding) (title, rationale, action string) {
	switch f.RuleID {
	case "ARCH-CYCLE-MODULE", "ARCH-CYCLE-FILE":
		return "Break circular dependencies", "Circular dependencies couple modules bidirectionally and block independent changes", "Extract shared contracts/interfaces into a lower-level neutral module or invert the dependency."
	case "ARCH-DOMAIN-LEAK", "ARCH-REVERSE-DEP", "ARCH-DEP-RULE":
		return "Restore layered dependency direction", "Inner or restricted layers depend on outer or disallowed layers", "Introduce port/interface abstractions in the inner layer and inject implementations from outer layers."
	case "ARCH-PRESENTATION-INFRA":
		return "Decouple presentation from infrastructure", "Presentation modules import data/infrastructure directly", "Route data access through an application service or use-case interface."
	case "ARCH-FORBIDDEN-IMPORT", "ARCH-BOUNDARY":
		return "Enforce module boundaries and forbidden imports", "Configured encapsulation or forbidden-import rules were violated", "Remove disallowed imports and consume only public boundary entry points."
	case "ARCH-LAYER-CYCLE":
		return "Eliminate inter-layer dependency cycles", "Dependency cycles cross multiple architectural layers", "Refactor shared types to a lower layer or decouple layers via events/interfaces."
	case "ARCH-COUPLING", "ARCH-EXCESSIVE-FANOUT":
		return "Reduce module coupling and fan-out", "One or more modules exceed coupling or fan-out thresholds", "Decompose overly broad modules and place stable interfaces in front of high-churn dependencies."
	case "ARCH-COHESION":
		return "Split low-cohesion modules", "Structural analysis suggests unrelated files are grouped in the same module", "Group files with shared dependencies and responsibilities into focused submodules."
	case "ARCH-HOTSPOT":
		return "Refactor highest-risk complexity hotspots", "High cyclomatic complexity coincides with elevated coupling or cycles", "Break up complex functions first, then isolate external dependencies with unit tests."
	case "ARCH-ISOLATED":
		return "Review isolated or potentially unused modules", "Modules appear unreachable from configured/detected entry points", "Verify whether these modules are public APIs or dynamically loaded; archive only after human review."
	default:
		return f.Title, f.Impact, f.Remediation
	}
}
