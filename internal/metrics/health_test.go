package metrics

import (
	"testing"

	"github.com/swastik2828/CodeScope/internal/model"
)

func TestHealthEngineCalculate(t *testing.T) {
	he := NewHealthEngine()

	empty := he.Calculate(nil, nil)
	if empty.Overall != 0 || empty.Confidence != 0 {
		t.Fatalf("expected 0 score/confidence for empty input, got %+v", empty)
	}

	cleanFiles := []model.FileNode{
		{Path: "a.go", Functions: []model.Symbol{{Name: "Ok", Complexity: 3}}},
	}
	clean := he.Calculate(cleanFiles, nil)
	if clean.Overall != 100 {
		t.Errorf("expected 100 for clean low-complexity repo without cycles, got %d", clean.Overall)
	}

	badFiles := []model.FileNode{
		{Path: "b.go", Functions: []model.Symbol{{Name: "Huge", Complexity: 30}}},
	}
	bad := he.Calculate(badFiles, [][]string{{"a.go", "b.go"}})
	if bad.Overall >= clean.Overall {
		t.Errorf("expected bad health (%d) < clean health (%d)", bad.Overall, clean.Overall)
	}
}
