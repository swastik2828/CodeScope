package ir

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFileSerialization(t *testing.T) {
	file := File{
		Path:     "pkg/service.go",
		Language: "go",
		Package:  "pkg",
		Lines:    LineMetrics{Total: 20, Blank: 3, Comment: 2, Code: 15},
		Symbols: []Symbol{
			{
				ID:         "func:Run",
				Name:       "Run",
				Kind:       KindFunction,
				Visibility: VisibilityPublic,
				Exported:   true,
				Location:   Location{File: "pkg/service.go", StartLine: 5, StartColumn: 1, EndLine: 18, EndColumn: 2},
				Complexity: 3,
			},
		},
		Imports: []Import{
			{
				Source:   "fmt",
				Kind:     ImportKindPackage,
				Location: Location{File: "pkg/service.go", StartLine: 3, StartColumn: 1, EndLine: 3, EndColumn: 6},
			},
		},
	}

	data, err := json.Marshal(file)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	// Ensure `parent,omitempty` actually omits empty parent (catches the old space bug).
	if strings.Contains(string(data), `"parent"`) {
		t.Errorf("expected empty parent field to be omitted from JSON, got: %s", string(data))
	}

	var decoded File
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if decoded.Language != "go" || decoded.Package != "pkg" {
		t.Errorf("unexpected decoded header: %+v", decoded)
	}
	if len(decoded.Symbols) != 1 || decoded.Symbols[0].Kind != KindFunction || !decoded.Symbols[0].Exported {
		t.Errorf("unexpected decoded symbols: %+v", decoded.Symbols)
	}
	if len(decoded.Imports) != 1 || decoded.Imports[0].Source != "fmt" {
		t.Errorf("unexpected decoded imports: %+v", decoded.Imports)
	}
}
