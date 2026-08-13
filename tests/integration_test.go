package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/swastik2828/CodeScope/internal/model"
	// other imports...
)

// TestGoldenJSON runs the analyzer against fixture repositories and compares 
// the output deterministically against expected "golden" JSON files.
func TestGoldenJSON(t *testing.T) {
	fixtures := []string{"simple-go", "circular-go"}

	for _, fixture := range fixtures {
		t.Run(fixture, func(t *testing.T) {
			// repoPath := filepath.Join("fixtures", fixture)
			goldenPath := filepath.Join("fixtures", fixture+"_expected.json")

			// 1. Run actual analysis on repoPath (stubbed here)
			var actualReport model.AnalysisReport 
			
			// 2. Load expected golden JSON
			expectedData, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("Failed to read golden file: %v", err)
			}

			var expectedReport model.AnalysisReport
			json.Unmarshal(expectedData, &expectedReport)

			// 3. Compare deterministic outputs (e.g., node counts, cycles, health score)
			if actualReport.Health.Overall != expectedReport.Health.Overall {
				t.Errorf("Health score mismatch. Expected %d, got %d", expectedReport.Health.Overall, actualReport.Health.Overall)
			}
		})
	}
}