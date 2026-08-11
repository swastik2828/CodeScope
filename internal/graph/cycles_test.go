package graph

import (
	"testing"
)

func TestDetectCycles(t *testing.T) {
	g := NewGraph()
	
	// Create a cycle: A -> B -> C -> A[cite: 1]
	g.AddEdge("ModuleA", "ModuleB")
	g.AddEdge("ModuleB", "ModuleC")
	g.AddEdge("ModuleC", "ModuleA")

	// Add an independent node
	g.AddEdge("ModuleD", "ModuleE")

	cycles := g.DetectCycles()

	if len(cycles) != 1 {
		t.Fatalf("Expected 1 cycle, found %d", len(cycles))
	}

	// Verify cycle contains the correct nodes
	expectedNodes := map[string]bool{"ModuleA": true, "ModuleB": true, "ModuleC": true}
	for _, node := range cycles[0] {
		if !expectedNodes[node] {
			t.Errorf("Unexpected node in cycle: %s", node)
		}
	}
}