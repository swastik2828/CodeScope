package graph

import (
	"testing"
)

func TestDetectCycles(t *testing.T) {
	// Setup a deterministic graph with a known cycle
	g := NewGraph()
	g.AddEdge("scanner.go", "config.go", "import", 1)
	g.AddEdge("config.go", "model.go", "import", 1)
	g.AddEdge("model.go", "scanner.go", "import", 1) // Cycle
	g.AddEdge("parser.go", "model.go", "import", 1)  // Independent

	cycles := g.DetectCycles()

	if len(cycles) != 1 {
		t.Fatalf("Expected exactly 1 strongly connected component cycle, got %d", len(cycles))
	}

	// Verify cycle size
	if len(cycles[0]) != 3 {
		t.Errorf("Expected cycle to contain 3 nodes, got %d", len(cycles[0]))
	}
}