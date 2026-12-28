package python

import (
	"context"
	"testing"

	"github.com/swastik2828/CodeScope/internal/ir"
)

func TestPythonAnalyzerValidSource(t *testing.T) {
	src := `"""Sample module."""
import os
import sys as system
from pathlib import (
    Path,
    PurePath,
)
from .utils import helper

__all__ = ["Service", "greet"]

MAX_RETRIES = 3
default_timeout = 30

@staticmethod
def _internal_fn(x):
    return x

def greet(name: str) -> str:
    if name and len(name) > 0:
        return f"hi {name}"
    return "hi"

async def fetch_all(urls):
    for url in urls:
        pass

class Service:
    version = "1.0"

    def __init__(self, name):
        self.name = name

    def __secret(self):
        return 42

    async def run(self):
        if self.name:
            return await fetch_all([])
        return None
`
	a := NewPyAnalyzer()
	ctx := context.Background()

	unit, err := a.Parse(ctx, []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	unit.Path = "pkg/service.py"

	file, err := a.Extract(ctx, unit)
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}

	if file.Language != "python" || file.Path != "pkg/service.py" {
		t.Fatalf("unexpected header: %+v", file)
	}
	if len(file.Imports) != 4 {
		t.Errorf("got %d imports (%+v); want 4", len(file.Imports), file.Imports)
	}

	got := map[string]ir.Symbol{}
	for _, s := range file.Symbols {
		got[s.Name] = s
	}

	want := map[string]ir.SymbolKind{
		"MAX_RETRIES":     ir.KindConstant,
		"default_timeout": ir.KindVariable,
		"_internal_fn":    ir.KindFunction,
		"greet":           ir.KindFunction,
		"fetch_all":       ir.KindFunction,
		"Service":         ir.KindClass,
		"version":         ir.KindVariable,
		"__init__":        ir.KindMethod,
		"__secret":        ir.KindMethod,
		"run":             ir.KindMethod,
	}

	for name, kind := range want {
		sym, ok := got[name]
		if !ok {
			t.Errorf("missing symbol %q (got: %+v)", name, file.Symbols)
			continue
		}
		if sym.Kind != kind {
			t.Errorf("symbol %q kind = %s; want %s", name, sym.Kind, kind)
		}
	}

	if got["__secret"].Visibility != ir.VisibilityPrivate || got["__secret"].Parent != "Service" {
		t.Errorf("unexpected __secret metadata: %+v", got["__secret"])
	}
	if got["__init__"].Visibility != ir.VisibilityPublic {
		t.Errorf("expected __init__ public, got %+v", got["__init__"])
	}
	if got["_internal_fn"].Visibility != ir.VisibilityProtected || got["_internal_fn"].Exported {
		t.Errorf("expected _internal_fn protected & not exported, got %+v", got["_internal_fn"])
	}
	if got["greet"].Complexity < 3 {
		t.Errorf("expected greet complexity >= 3, got %d", got["greet"].Complexity)
	}
	if len(file.Exports) != 2 {
		t.Errorf("expected 2 __all__ exports, got %+v", file.Exports)
	}
}

func TestPythonAnalyzerEmptyInvalidAndCancelled(t *testing.T) {
	a := NewPyAnalyzer()
	ctx := context.Background()

	unit, err := a.Parse(ctx, []byte("\n# just a comment\n"))
	if err != nil {
		t.Fatalf("empty/comment file should parse cleanly: %v", err)
	}
	file, err := a.Extract(ctx, unit)
	if err != nil || len(file.Symbols) != 0 {
		t.Fatalf("expected empty IR, got file=%+v err=%v", file, err)
	}

	if _, err := a.Parse(ctx, []byte("def broken(\n")); err == nil {
		t.Fatal("expected parse error for unclosed parenthesis")
	}
	if _, err := a.Parse(ctx, []byte("def missing_colon()\n    pass\n")); err == nil {
		t.Fatal("expected parse error for missing colon")
	}
	if _, err := a.Parse(ctx, []byte("s = \"unterminated\n")); err == nil {
		t.Fatal("expected parse error for unterminated string")
	}

	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Parse(cctx, []byte("def ok():\n    pass\n")); err == nil {
		t.Fatal("expected context cancellation error")
	}
}
