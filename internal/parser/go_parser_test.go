package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGoParserLegacyParse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.go")
	src := `package demo

import (
	"fmt"
	alias "strings"
)

func Hello(name string) string {
	if name == "" {
		return "world"
	}
	return fmt.Sprintf("%s", alias.TrimSpace(name))
}
`
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	p := NewGoParser()
	parsed, err := p.Parse(path)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if parsed.Package != "demo" {
		t.Errorf("Package = %q; want demo", parsed.Package)
	}
	if len(parsed.Imports) != 2 {
		t.Errorf("Imports = %v; want 2", parsed.Imports)
	}
	if len(parsed.Functions) != 1 || parsed.Functions[0].Name != "Hello" || !parsed.Functions[0].Exported {
		t.Errorf("unexpected Functions: %+v", parsed.Functions)
	}
	if parsed.Functions[0].Complexity != 2 {
		t.Errorf("Complexity = %d; want 2", parsed.Functions[0].Complexity)
	}
}
