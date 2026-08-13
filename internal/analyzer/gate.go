package analyzer

import (
	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/model"
	"fmt"
)

// EvaluateQualityGate checks if the analysis results meet the required CI standards.
func EvaluateQualityGate(report *model.AnalysisReport, gate config.QualityGate) error {
	if report.Health.Overall < gate.MinimumHealth {
		return fmt.Errorf("health score %d is below the minimum required %d", report.Health.Overall, gate.MinimumHealth)
	}

	criticalCount := 0
	highCount := 0

	for _, issue := range report.Issues {
		switch issue.Severity {
		case "critical":
			criticalCount++
		case "high":
			highCount++
		}
	}

	if criticalCount > gate.MaxCriticalIssues {
		return fmt.Errorf("found %d critical issues, exceeding the maximum allowed of %d", criticalCount, gate.MaxCriticalIssues)
	}

	if highCount > gate.MaxHighIssues {
		return fmt.Errorf("found %d high issues, exceeding the maximum allowed of %d", highCount, gate.MaxHighIssues)
	}

	return nil
}