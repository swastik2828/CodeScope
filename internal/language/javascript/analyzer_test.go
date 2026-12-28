package javascript

import (
	"context"
	"testing"

	"github.com/swastik2828/CodeScope/internal/ir"
)

func TestJSAnalyzerValidSource(t *testing.T) {
	src := `// Sample module
import React from 'react';
import { formatDate } from './utils/date.js';
const path = require('node:path');

export const VERSION = "1.0.0";
let counter = 0;

export function greet(name) {
  if (name && name.length > 0) {
    return "hi " + name;
  }
  return "hi";
}

export const add = (a, b) => {
  return a + b;
};

export class Service {
  constructor(name) {
    this.name = name;
  }
  #secret() {
    return 42;
  }
  run(flag) {
    return flag ? 1 : 0;
  }
}
`
	a := NewJSAnalyzer()
	ctx := context.Background()

	unit, err := a.Parse(ctx, []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	unit.Path = "web/app.jsx"

	file, err := a.Extract(ctx, unit)
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}

	if file.Language != "javascript" || file.Path != "web/app.jsx" {
		t.Fatalf("unexpected header: %+v", file)
	}
	if len(file.Imports) != 3 {
		t.Errorf("got %d imports (%+v); want 3", len(file.Imports), file.Imports)
	}

	got := map[string]ir.Symbol{}
	for _, s := range file.Symbols {
		got[s.Name] = s
	}

	want := map[string]ir.SymbolKind{
		"VERSION":     ir.KindConstant,
		"counter":     ir.KindVariable,
		"greet":       ir.KindFunction,
		"add":         ir.KindFunction,
		"Service":     ir.KindClass,
		"constructor": ir.KindMethod,
		"#secret":     ir.KindMethod,
		"run":         ir.KindMethod,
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
	if got["#secret"].Visibility != ir.VisibilityPrivate {
		t.Errorf("expected #secret to be private, got %+v", got["#secret"])
	}
	if got["run"].Parent != "Service" {
		t.Errorf("expected run parent Service, got %+v", got["run"])
	}
	if got["greet"].Complexity < 3 {
		t.Errorf("expected greet complexity >= 3, got %d", got["greet"].Complexity)
	}
	if len(file.Exports) < 4 {
		t.Errorf("expected >= 4 exports, got %+v", file.Exports)
	}
}

func TestJSAnalyzerEmptyAndInvalid(t *testing.T) {
	a := NewJSAnalyzer()
	ctx := context.Background()

	unit, err := a.Parse(ctx, []byte("   \n  "))
	if err != nil {
		t.Fatalf("empty file should parse cleanly: %v", err)
	}
	file, err := a.Extract(ctx, unit)
	if err != nil || len(file.Symbols) != 0 {
		t.Fatalf("expected empty IR, got file=%+v err=%v", file, err)
	}

	if _, err := a.Parse(ctx, []byte("function broken( {")); err == nil {
		t.Fatal("expected parse error for unbalanced braces")
	}
	if _, err := a.Parse(ctx, []byte(`const s = "unterminated`)); err == nil {
		t.Fatal("expected parse error for unterminated string")
	}
}
