package golang

import (
	"context"
	"testing"

	"github.com/swastik2828/CodeScope/internal/ir"
)

func TestGoAnalyzerValidSource(t *testing.T) {
	src := `package sample

// Greeting message.
const DefaultGreeting = "hello"

var internalCounter = 0

type Reader interface {
	Read(p []byte) (int, error)
}

type Service struct {
	Name string
}

type Alias = string

func (s *Service) Start(flag bool) int {
	if flag && internalCounter >= 0 {
		return 1
	}
	return 0
}

func helper() {}
`

	a := NewGoAnalyzer()
	ctx := context.Background()

	unit, err := a.Parse(ctx, []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	unit.Path = "sample/service.go"

	file, err := a.Extract(ctx, unit)
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}

	if file.Language != "go" || file.Package != "sample" || file.Path != "sample/service.go" {
		t.Fatalf("unexpected file header: %+v", file)
	}
	if file.Lines.Total == 0 || file.Lines.Comment < 1 || file.Lines.Blank < 1 || file.Lines.Code == 0 {
		t.Errorf("unexpected line metrics: %+v", file.Lines)
	}

	wantSymbols := map[string]ir.SymbolKind{
		"sample":          ir.KindPackage,
		"DefaultGreeting": ir.KindConstant,
		"internalCounter": ir.KindVariable,
		"Reader":          ir.KindInterface,
		"Service":         ir.KindStruct,
		"Alias":           ir.KindTypeAlias,
		"Start":           ir.KindMethod,
		"helper":          ir.KindFunction,
	}

	got := make(map[string]ir.Symbol, len(file.Symbols))
	for _, s := range file.Symbols {
		got[s.Name] = s
	}

	for name, kind := range wantSymbols {
		sym, ok := got[name]
		if !ok {
			t.Errorf("missing symbol %q", name)
			continue
		}
		if sym.Kind != kind {
			t.Errorf("symbol %q kind = %s; want %s", name, sym.Kind, kind)
		}
		if sym.Location.StartLine <= 0 || sym.Location.EndLine < sym.Location.StartLine {
			t.Errorf("invalid location for %q: %+v", name, sym.Location)
		}
	}

	if got["Start"].Parent != "Service" || got["Start"].Visibility != ir.VisibilityPublic || got["Start"].Complexity < 3 {
		t.Errorf("unexpected Start method metadata: %+v", got["Start"])
	}
	if got["helper"].Visibility != ir.VisibilityPrivate || got["helper"].Exported {
		t.Errorf("expected helper to be private: %+v", got["helper"])
	}
	if len(file.Exports) == 0 {
		t.Errorf("expected exports to be populated")
	}
}

func TestGoAnalyzerInvalidAndCancelled(t *testing.T) {
	a := NewGoAnalyzer()

	if _, err := a.Parse(context.Background(), []byte("package broken\nfunc (")); err == nil {
		t.Fatal("expected parse error for invalid Go source")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Parse(ctx, []byte("package ok\n")); err == nil {
		t.Fatal("expected context cancellation error")
	}

	if _, err := a.Extract(context.Background(), nil); err == nil {
		t.Fatal("expected error for nil parsed unit")
	}
}

func TestGoAnalyzerEmptySource(t *testing.T) {
	a := NewGoAnalyzer()
	if _, err := a.Parse(context.Background(), []byte("")); err == nil {
		t.Fatal("expected error parsing empty Go file without package clause")
	}
}
