package architecture

import (
	"fmt"
	"math"
)

// ComputeArchitectureHealth calculates an explainable, normalized 0..100 architecture
// health score across five non-overlapping categories:
//
//	dependency_integrity (0.25) — cycle impact + unresolved internal imports
//	coupling             (0.20) — excessive fan-in/fan-out, high instability, concentration
//	cohesion             (0.15) — proportion of multi-file modules with low structural cohesion
//	architecture_rules   (0.20) — rule/layer/boundary violations weighted by severity
//	complexity_risk      (0.20) — high-risk hotspot prevalence
//
// Overall score = sum(category_score * weight).
// Coverage and confidence reflect how completely files and internal dependencies were analyzed;
// low-coverage repositories are capped in confidence and explicitly flagged so sparse analysis
// never produces a misleadingly high grade.
func ComputeArchitectureHealth(
	rg *ResolvedGraphs,
	coverage CoverageInfo,
	fileCycles, modCycles []CycleFinding,
	coupling []CouplingMetrics,
	cohesion []CohesionMetrics,
	violations []Violation,
	hotspots []Hotspot,
) ArchitectureHealth {
	weights := map[string]float64{
		"dependency_integrity": 0.25,
		"coupling":             0.20,
		"cohesion":             0.15,
		"architecture_rules":   0.20,
		"complexity_risk":      0.20,
	}

	totalModules := len(rg.ModuleFiles)
	if totalModules == 0 || coverage.AnalyzedFiles == 0 {
		zeroCats := map[string]int{
			"dependency_integrity": 0,
			"coupling":             0,
			"cohesion":             0,
			"architecture_rules":   0,
			"complexity_risk":      0,
		}
		return ArchitectureHealth{
			Score:      0,
			Rating:     "Insufficient Data",
			Confidence: ConfidenceLow,
			Coverage:   coverage.OverallCoverage,
			Categories: zeroCats,
			Weights:    weights,
			Formula:    "Insufficient analyzed files to compute a reliable architecture health score.",
		}
	}

	// 1. Dependency integrity (cycles + unresolved internal edges).
	depPenalty := 0
	var depEvidence []string
	// Deduplicate penalty by prioritizing module cycles; add smaller penalty for file-only cycles.
	if len(modCycles) > 0 {
		p := len(modCycles) * 18
		if p > 60 {
			p = 60
		}
		depPenalty += p
		depEvidence = append(depEvidence, fmt.Sprintf("%d module-level circular dependency SCC(s) (-%d)", len(modCycles), p))
	}
	modCycleSet := make(map[string]bool)
	for _, mc := range modCycles {
		for _, n := range mc.AffectedNodes {
			modCycleSet[n] = true
		}
	}
	fileOnlyCycles := 0
	for _, fc := range fileCycles {
		coveredByMod := len(fc.AffectedNodes) > 0
		for _, fp := range fc.AffectedNodes {
			if !modCycleSet[rg.FileToModule[fp]] {
				coveredByMod = false
				break
			}
		}
		if !coveredByMod {
			fileOnlyCycles++
		}
	}
	if fileOnlyCycles > 0 {
		p := fileOnlyCycles * 8
		if p > 30 {
			p = 30
		}
		depPenalty += p
		depEvidence = append(depEvidence, fmt.Sprintf("%d additional file-level circular dependency SCC(s) (-%d)", fileOnlyCycles, p))
	}
	totalResAttempts := rg.Summary.InternalDependencies + rg.Summary.UnresolvedDependencies
	if totalResAttempts > 0 && rg.Summary.UnresolvedDependencies > 0 {
		unresRatio := float64(rg.Summary.UnresolvedDependencies) / float64(totalResAttempts)
		p := int(math.Round(unresRatio * 25.0))
		if p > 0 {
			depPenalty += p
			depEvidence = append(depEvidence, fmt.Sprintf("%d unresolved dependency import(s) (%.0f%% of internal attempts, -%d)", rg.Summary.UnresolvedDependencies, unresRatio*100, p))
		}
	}
	if len(depEvidence) == 0 {
		depEvidence = append(depEvidence, "No circular dependencies or unresolved internal imports detected.")
	}
	depScore := clampScore(100 - depPenalty)

	// 2. Coupling score (based on fraction of modules flagged for coupling issues).
	flaggedCoupling := 0
	for _, c := range coupling {
		if len(c.Flags) > 0 {
			flaggedCoupling++
		}
	}
	coupPenalty := 0
	var coupEvidence []string
	if flaggedCoupling > 0 {
		ratio := float64(flaggedCoupling) / float64(totalModules)
		coupPenalty = int(math.Round(ratio * 70.0))
		if coupPenalty < 5 {
			coupPenalty = 5
		}
		coupEvidence = append(coupEvidence, fmt.Sprintf("%d/%d module(s) exceed coupling thresholds (-%d)", flaggedCoupling, totalModules, coupPenalty))
	} else {
		coupEvidence = append(coupEvidence, "All analyzed modules fall within configured coupling thresholds.")
	}
	coupScore := clampScore(100 - coupPenalty)

	// 3. Cohesion score (mean indicator scaled conservatively; low-cohesion flags add penalty).
	lowCohCount := 0
	cohSum := 0.0
	for _, c := range cohesion {
		cohSum += c.CohesionIndicator
		if c.LowCohesion {
			lowCohCount++
		}
	}
	avgCoh := cohSum / float64(len(cohesion))
	cohPenalty := int(math.Round((1.0 - avgCoh) * 40.0))
	var cohEvidence []string
	if lowCohCount > 0 {
		lp := lowCohCount * 8
		if lp > 30 {
			lp = 30
		}
		cohPenalty += lp
		cohEvidence = append(cohEvidence, fmt.Sprintf("%d module(s) flagged with potentially low structural cohesion (-%d)", lowCohCount, lp))
	}
	cohEvidence = append(cohEvidence, fmt.Sprintf("Mean structural cohesion indicator: %.2f (import-based proxy)", avgCoh))
	cohScore := clampScore(100 - cohPenalty)

	// 4. Architecture rules score (exclude cycle/fanout duplicates already scored in dependency/coupling).
	rulePenalty := 0
	countedViols := 0
	for _, v := range violations {
		if v.RuleID == "ARCH-LAYER-CYCLE" || v.RuleID == "ARCH-EXCESSIVE-FANOUT" {
			continue // Avoid double-counting with dependency_integrity and coupling.
		}
		countedViols++
		switch v.Severity {
		case SeverityCritical:
			rulePenalty += 20
		case SeverityHigh:
			rulePenalty += 12
		case SeverityMedium:
			rulePenalty += 6
		case SeverityLow:
			rulePenalty += 2
		}
	}
	if rulePenalty > 100 {
		rulePenalty = 100
	}
	var ruleEvidence []string
	if countedViols > 0 {
		ruleEvidence = append(ruleEvidence, fmt.Sprintf("%d architectural layer/boundary/import violation(s) (-%d); cycle & fan-out rules excluded from this category to prevent double-counting", countedViols, rulePenalty))
	} else {
		ruleEvidence = append(ruleEvidence, "No layer, boundary, or forbidden-import violations detected.")
	}
	ruleScore := clampScore(100 - rulePenalty)

	// 5. Complexity risk score (average risk across files + penalty for High/Critical hotspots).
	riskSum := 0.0
	highRisk := 0
	for _, h := range hotspots {
		riskSum += h.RiskScore
		if h.RiskCategory == "Critical" || h.RiskCategory == "High" {
			highRisk++
		}
	}
	avgRisk := 0.0
	if len(hotspots) > 0 {
		avgRisk = riskSum / float64(len(hotspots))
	}
	riskPenalty := int(math.Round(avgRisk * 0.6))
	if highRisk > 0 {
		hp := int(math.Round((float64(highRisk) / float64(len(hotspots))) * 40.0))
		riskPenalty += hp
	}
	var riskEvidence []string
	if highRisk > 0 {
		riskEvidence = append(riskEvidence, fmt.Sprintf("%d/%d file(s) categorized as High/Critical static risk (mean risk %.1f/100, -%d)", highRisk, len(hotspots), avgRisk, riskPenalty))
	} else {
		riskEvidence = append(riskEvidence, fmt.Sprintf("Mean static file risk is %.1f/100 with no High/Critical hotspots.", avgRisk))
	}
	riskScore := clampScore(100 - riskPenalty)

	categories := map[string]int{
		"dependency_integrity": depScore,
		"coupling":             coupScore,
		"cohesion":             cohScore,
		"architecture_rules":   ruleScore,
		"complexity_risk":      riskScore,
	}

	rawScore := float64(depScore)*weights["dependency_integrity"] +
		float64(coupScore)*weights["coupling"] +
		float64(cohScore)*weights["cohesion"] +
		float64(ruleScore)*weights["architecture_rules"] +
		float64(riskScore)*weights["complexity_risk"]

	// Guard against inflated scores on barely-analyzed repositories.
	finalScore := int(math.Round(rawScore))
	if coverage.FileCoverage < 0.50 && finalScore > 60 {
		finalScore = 60
	} else if coverage.FileCoverage < 0.80 && finalScore > 85 {
		finalScore = 85
	}

	breakdown := []HealthCategoryDetail{
		{Category: "dependency_integrity", Score: depScore, Weight: weights["dependency_integrity"], Penalty: depPenalty, Evidence: depEvidence},
		{Category: "coupling", Score: coupScore, Weight: weights["coupling"], Penalty: coupPenalty, Evidence: coupEvidence},
		{Category: "cohesion", Score: cohScore, Weight: weights["cohesion"], Penalty: cohPenalty, Evidence: cohEvidence},
		{Category: "architecture_rules", Score: ruleScore, Weight: weights["architecture_rules"], Penalty: rulePenalty, Evidence: ruleEvidence},
		{Category: "complexity_risk", Score: riskScore, Weight: weights["complexity_risk"], Penalty: riskPenalty, Evidence: riskEvidence},
	}

	return ArchitectureHealth{
		Score:      clampScore(finalScore),
		Rating:     healthRating(finalScore, coverage.Confidence),
		Confidence: coverage.Confidence,
		Coverage:   coverage.OverallCoverage,
		Categories: categories,
		Weights:    weights,
		Breakdown:  breakdown,
		Formula:    "score = round(0.25*dependency_integrity + 0.20*coupling + 0.15*cohesion + 0.20*architecture_rules + 0.20*complexity_risk), capped when file coverage < 0.80",
	}
}

func clampScore(s int) int {
	if s < 0 {
		return 0
	}
	if s > 100 {
		return 100
	}
	return s
}

func healthRating(score int, confidence string) string {
	rating := "Critical"
	switch {
	case score >= 85:
		rating = "Excellent"
	case score >= 70:
		rating = "Good"
	case score >= 55:
		rating = "Fair"
	case score >= 40:
		rating = "Poor"
	}
	if confidence == ConfidenceLow && rating == "Excellent" {
		return "Good"
	}
	return rating
}
