package analyzer

import (
	"testing"

	"github.com/swastik2828/CodeScope/internal/architecture"
	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/model"
)

func TestEvaluateQualityGate(t *testing.T) {
	rep := &model.AnalysisReport{
		Health: model.HealthScore{Overall: 82},
		Issues: []model.Issue{
			{Rule: "Circular Dependency", Severity: "high", Category: "cycle"},
		},
	}

	// Default unlimited (-1) allows cycles and high issues.
	if err := EvaluateQualityGate(rep, config.QualityGate{MinimumHealth: 80, MaxCriticalIssues: -1, MaxHighIssues: -1, MaxCycles: -1}); err != nil {
		t.Fatalf("unexpected gate failure: %v", err)
	}
	// Strict maxCycles: 0 must fail.
	if err := EvaluateQualityGate(rep, config.QualityGate{MinimumHealth: 80, MaxCriticalIssues: -1, MaxHighIssues: -1, MaxCycles: 0}); err == nil {
		t.Fatal("expected gate failure when MaxCycles=0 and 1 cycle exists")
	}
	// Health below threshold must fail.
	if err := EvaluateQualityGate(rep, config.QualityGate{MinimumHealth: 90, MaxCriticalIssues: -1, MaxHighIssues: -1, MaxCycles: -1}); err == nil {
		t.Fatal("expected gate failure when health < minimumHealth")
	}

	// Single cross-module cycle reported at both module & file scope must count as 1, not 2.
	repDual := &model.AnalysisReport{
		Health: model.HealthScore{Overall: 85},
		Architecture: &architecture.Report{
			Cycles: []architecture.CycleFinding{
				{Scope: "module", AffectedNodes: []string{"a", "b"}},
				{Scope: "file", AffectedNodes: []string{"a/a.go", "b/b.go"}},
			},
		},
	}
	if err := EvaluateQualityGate(repDual, config.QualityGate{MinimumHealth: 80, MaxCriticalIssues: -1, MaxHighIssues: -1, MaxCycles: 1}); err != nil {
		t.Fatalf("expected 1 logical cycle to pass MaxCycles=1, got %v", err)
	}
}
