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

func TestPythonModernSyntaxAndEdgeCases(t *testing.T) {
	src := `'''Single-quote docstring.
Second line of docstring.
'''
from . import helper, utils
from ..pkg import core as pkg_core

MARKER = "'''"
double = lambda x: x * 2 if x > 0 else 0

def one_liner(): return "if a or b for c in d"

def first[T](items: list[T]) -> T:
    with open("f") as fh:
        try:
            vals = [x for x in items if x]
            return vals[0]
        except IndexError:
            return fh.read()

class Empty: pass

class Outer[T]:
    class Inner:
        def method(self):
            return 1

    def outer_fn(self, val):
        def nested(x):
            return x + 1
        return nested(val)
`
	a := NewPyAnalyzer()
	ctx := context.Background()

	unit, err := a.Parse(ctx, []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	unit.Path = "pkg/modern.py"

	file, err := a.Extract(ctx, unit)
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}

	if file.Lines.Comment < 3 {
		t.Errorf("expected single-quote triple docstring lines counted as comments, got %+v", file.Lines)
	}
	if len(file.Imports) != 2 {
		t.Fatalf("got %d imports (%+v); want 2", len(file.Imports), file.Imports)
	}
	if len(file.Imports[0].Names) != 2 || file.Imports[0].Names[0] != "helper" || file.Imports[0].Names[1] != "utils" {
		t.Errorf("expected relative import names [helper utils], got %+v", file.Imports[0].Names)
	}
	if len(file.Imports[1].Names) != 1 || file.Imports[1].Names[0] != "core" {
		t.Errorf("expected parent relative import name [core], got %+v", file.Imports[1].Names)
	}

	got := map[string]ir.Symbol{}
	for _, s := range file.Symbols {
		got[s.Name] = s
	}

	want := map[string]ir.SymbolKind{
		"MARKER":    ir.KindConstant,
		"double":    ir.KindFunction,
		"one_liner": ir.KindFunction,
		"first":     ir.KindFunction,
		"Empty":     ir.KindClass,
		"Outer":     ir.KindClass,
		"Inner":     ir.KindClass,
		"method":    ir.KindMethod,
		"outer_fn":  ir.KindMethod,
		"nested":    ir.KindFunction,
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

	if got["one_liner"].Complexity != 1 {
		t.Errorf("one_liner complexity = %d; want 1 (keywords inside string literal must be ignored)", got["one_liner"].Complexity)
	}
	if got["double"].Complexity != 2 {
		t.Errorf("double lambda complexity = %d; want 2", got["double"].Complexity)
	}
	if got["Inner"].Parent != "Outer" || got["method"].Parent != "Inner" || got["nested"].Parent != "outer_fn" {
		t.Errorf("unexpected nested parents: Inner=%q method=%q nested=%q", got["Inner"].Parent, got["method"].Parent, got["nested"].Parent)
	}
}
