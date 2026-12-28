package language

import (
	"context"
	"testing"

	"github.com/swastik2828/CodeScope/internal/ir"
)

type stubAnalyzer struct {
	def LanguageDefinition
}

func (s *stubAnalyzer) Definitions() LanguageDefinition { return s.def }
func (s *stubAnalyzer) Parse(_ context.Context, src []byte) (*ParsedUnit, error) {
	return &ParsedUnit{Data: src}, nil
}
func (s *stubAnalyzer) Extract(_ context.Context, _ *ParsedUnit) (*ir.File, error) {
	return &ir.File{Language: s.def.ID}, nil
}

func TestRegistryRegisterAndLookup(t *testing.T) {
	r := NewRegistry()

	if err := r.Register(nil); err == nil {
		t.Fatal("expected error when registering nil analyzer")
	}
	if err := r.Register(&stubAnalyzer{def: LanguageDefinition{ID: ""}}); err == nil {
		t.Fatal("expected error when registering empty language ID")
	}

	goStub := &stubAnalyzer{def: LanguageDefinition{
		ID:         "go",
		Name:       "Go",
		Extensions: []string{".go", "GO"},
		Filenames:  []string{"go.mod"},
	}}
	if err := r.Register(goStub); err != nil {
		t.Fatalf("unexpected error registering go: %v", err)
	}

	// Duplicate ID must fail.
	if err := r.Register(goStub); err == nil {
		t.Fatal("expected error registering duplicate language ID")
	}

	// Conflicting extension must fail without adding the second analyzer.
	conflictExt := &stubAnalyzer{def: LanguageDefinition{
		ID:         "golang-alt",
		Extensions: []string{".go"},
	}}
	if err := r.Register(conflictExt); err == nil {
		t.Fatal("expected error for conflicting extension")
	}
	if _, ok := r.Get("golang-alt"); ok {
		t.Fatal("conflicting analyzer must not be stored")
	}

	// Conflicting filename must fail.
	conflictName := &stubAnalyzer{def: LanguageDefinition{
		ID:        "mod-alt",
		Filenames: []string{"GO.MOD"},
	}}
	if err := r.Register(conflictName); err == nil {
		t.Fatal("expected error for conflicting filename")
	}

	if a, ok := r.Get("GO"); !ok || a.Definitions().ID != "go" {
		t.Fatalf("expected case-insensitive Get('GO') to return go analyzer")
	}
	if a, ok := r.GetByExtension(".GO"); !ok || a.Definitions().ID != "go" {
		t.Fatalf("expected GetByExtension('.GO') to return go analyzer")
	}
	if a, ok := r.GetByExtension("go"); !ok || a.Definitions().ID != "go" {
		t.Fatalf("expected GetByExtension('go') without dot to return go analyzer")
	}
	if a, ok := r.GetByFilename("go.mod"); !ok || a.Definitions().ID != "go" {
		t.Fatalf("expected GetByFilename('go.mod') to return go analyzer")
	}
	if !r.IsSupported("go") || r.IsSupported("rust") {
		t.Fatalf("IsSupported returned unexpected result")
	}
	if list := r.List(); len(list) != 1 || list[0].ID != "go" {
		t.Fatalf("unexpected List(): %+v", list)
	}
}
