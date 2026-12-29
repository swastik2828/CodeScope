package analyzer

import (
	"fmt"

	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/model"
)

// EvaluateQualityGate checks if the analysis results meet the required CI standards.
// Values of -1 for MaxCriticalIssues, MaxHighIssues, and MaxCycles disable that check.
func EvaluateQualityGate(report *model.AnalysisReport, gate config.QualityGate) error {
	if gate.MinimumHealth > 0 && report.Health.Overall < gate.MinimumHealth {
		return fmt.Errorf("health score %d is below the minimum required %d", report.Health.Overall, gate.MinimumHealth)
	}

	criticalCount := 0
	highCount := 0
	cycleCount := 0

	for _, issue := range report.Issues {
		switch issue.Severity {
		case "critical":
			criticalCount++
		case "high":
			highCount++
		}
		if issue.Rule == "Circular Dependency" || issue.Category == "cycle" {
			cycleCount++
		}
	}

	if report.Architecture != nil {
		// Count module cycles plus any file-level cycles not already covered by a module cycle,
		// preventing a single cross-module cycle from being double-counted across both scopes.
		modCycles := 0
		modCycleNodes := make(map[string]bool)
		for _, c := range report.Architecture.Cycles {
			if c.Scope == "module" {
				modCycles++
				for _, n := range c.AffectedNodes {
					modCycleNodes[n] = true
				}
			}
		}
		fileOnlyCycles := 0
		for _, c := range report.Architecture.Cycles {
			if c.Scope != "file" {
				continue
			}
			covered := len(c.AffectedNodes) > 0
			for _, fp := range c.AffectedNodes {
				// Match directory prefix against module cycle set.
				mod := dirOf(fp)
				if !modCycleNodes[mod] {
					covered = false
					break
				}
			}
			if !covered {
				fileOnlyCycles++
			}
		}
		cycleCount = modCycles + fileOnlyCycles
	}

	if gate.MaxCriticalIssues >= 0 && criticalCount > gate.MaxCriticalIssues {
		return fmt.Errorf("found %d critical issues, exceeding the maximum allowed of %d", criticalCount, gate.MaxCriticalIssues)
	}

	if gate.MaxHighIssues >= 0 && highCount > gate.MaxHighIssues {
		return fmt.Errorf("found %d high issues, exceeding the maximum allowed of %d", highCount, gate.MaxHighIssues)
	}

	if gate.MaxCycles >= 0 && cycleCount > gate.MaxCycles {
		return fmt.Errorf("found %d circular dependencies, exceeding the maximum allowed of %d", cycleCount, gate.MaxCycles)
	}

	return nil
}

func dirOf(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			if i == 0 {
				return "root"
			}
			return p[:i]
		}
	}
	return "root"
}
