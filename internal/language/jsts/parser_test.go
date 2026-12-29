package jsts

import (
	"context"
	"strings"
	"testing"
)

func TestParseRejectsExcessiveNesting(t *testing.T) {
	deep := strings.Repeat("(", maxNestingDepth+5) + strings.Repeat(")", maxNestingDepth+5)
	if _, err := Parse(context.Background(), "bomb.js", []byte(deep), false); err == nil {
		t.Fatal("expected error for excessively nested input")
	}
}

func TestParseHandlesCommentsStringsAndRegex(t *testing.T) {
	src := `// comment with { unmatched brace
/* block comment with ( unmatched paren */
const pattern = /foo[}\]]bar/gi;
const msg = "string with { and }";
const tpl = ` + "`hello ${name ? \"world}\" : 'guest{'}`" + `;
export function ok() { return tpl + msg + pattern; }
`
	res, err := Parse(context.Background(), "safe.js", []byte(src), false)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if len(res.Symbols) < 4 {
		t.Errorf("expected >= 4 symbols, got %+v", res.Symbols)
	}
}

func TestParseTSXDashboardPatterns(t *testing.T) {
	src := `import React from 'react';

interface DashboardProps {
  title: string;
  items: Array<{ id: string; name: string; count: number }>;
}

const helper = <T,>(value: T): T => value;

export function DashboardView({ title, items }: DashboardProps) {
  const show = items.length > 0 && items.length < 100;
  const label = ` + "`${title}: ${show ? \"Active}\" : 'Idle'}`" + `;
  const ratio = 10 / 2;

  return (
    <>
      <div className="p-4">
        <Header title={label} />
        <Select<string> value={title} disabled={items.length < 1} onChange={() => helper({ ok: true })} />
        <p>Don't worry (really!) — visit https://example.com/docs for info. Ratio: {ratio} / 5</p>
        <div><span>{title}</span><span>{ratio}</span></div>
        {show && (
          <ul>
            {items.map((item) => (
              <li key={item.id}>
                <span>{item.name}</span> ({item.count})
              </li>
            ))}
          </ul>
        )}
        {!show ? <EmptyState /> : <Footer />}
      </div>
    </>
  );
}
`
	res, err := Parse(context.Background(), "src/components/views/DashboardView.tsx", []byte(src), true)
	if err != nil {
		t.Fatalf("unexpected TSX parse error: %v", err)
	}
	if len(res.Imports) != 1 || res.Imports[0].Source != "react" {
		t.Errorf("unexpected imports: %+v", res.Imports)
	}
	foundFn := false
	for _, s := range res.Symbols {
		if s.Name == "DashboardView" {
			foundFn = true
			break
		}
	}
	if !foundFn {
		t.Errorf("expected DashboardView symbol in %+v", res.Symbols)
	}
}

func TestParseTSXUnclosedBracketStillErrors(t *testing.T) {
	src := `export function Broken() { return (<div>ok</div>; }`
	if _, err := Parse(context.Background(), "Broken.tsx", []byte(src), true); err == nil {
		t.Fatal("expected parse error for unclosed '(' in Broken.tsx")
	}
}

func TestParseTSXNestedBracesInJSXExprWithObjectAndString(t *testing.T) {
	src := `export const Card = ({ name }: { name: string }) => (
  <div style={{ color: "red", background: 'url("https://example.com/a)")' }}>
    <span>{` + "`${name || \"}\"}`" + `}</span>
    <p>It's working! (1/2)</p>
  </div>
);
`
	if _, err := Parse(context.Background(), "Card.tsx", []byte(src), true); err != nil {
		t.Fatalf("unexpected TSX parse error: %v", err)
	}
}

func TestParseModernJavaScriptFeatures(t *testing.T) {
	src := `import defaultMod, { alpha, beta as b } from './helpers.js';
export { gamma } from './reexport.js';

const base = 1, compute = (x = 10, ...rest) => {
  const label = ` + "`outer ${`inner ${x > 0 ? 'pos' : 'neg'}`}`" + `;
  const val = defaultMod?.config?.timeout ?? 500;
  function nestedHelper(flag) {
    return flag ? rest.length : 0;
  }
  const arrowHelper = (n) => n + 1;
  return { label, val, n: nestedHelper(true) + arrowHelper(base) };
};

if (true) {
  const blockScopedOnly = 123;
  void blockScopedOnly;
}

export class Runner {
  handler = async (req) => {
    return req?.ok ?? false;
  };
  run() {
    return compute(1, 2, 3);
  }
}

export default () => new Runner();
`
	res, err := Parse(context.Background(), "modern.js", []byte(src), false)
	if err != nil {
		t.Fatalf("unexpected JS parse error: %v", err)
	}

	if len(res.Imports) != 2 {
		t.Fatalf("got %d imports (%+v); want 2", len(res.Imports), res.Imports)
	}
	if len(res.Imports[0].Names) != 2 || res.Imports[0].Names[0] != "alpha" || res.Imports[0].Names[1] != "beta" {
		t.Errorf("unexpected import names: %+v", res.Imports[0].Names)
	}

	byName := map[string]string{}
	parents := map[string]string{}
	for _, s := range res.Symbols {
		byName[s.Name] = string(s.Kind)
		parents[s.Name] = s.Parent
	}

	wantKinds := map[string]string{
		"base":         "constant",
		"compute":      "function",
		"nestedHelper": "function",
		"arrowHelper":  "function",
		"Runner":       "class",
		"handler":      "method",
		"run":          "method",
		"default":      "function",
	}
	for name, kind := range wantKinds {
		if byName[name] != kind {
			t.Errorf("symbol %q kind = %q; want %q (all: %+v)", name, byName[name], kind, res.Symbols)
		}
	}
	if _, leaked := byName["blockScopedOnly"]; leaked {
		t.Errorf("block-scoped variable leaked into top-level symbols: %+v", res.Symbols)
	}
	if parents["nestedHelper"] != "compute" || parents["arrowHelper"] != "compute" {
		t.Errorf("expected nested helpers parent=compute, got nested=%q arrow=%q", parents["nestedHelper"], parents["arrowHelper"])
	}
	if parents["handler"] != "Runner" || parents["run"] != "Runner" {
		t.Errorf("expected Runner methods parent=Runner, got handler=%q run=%q", parents["handler"], parents["run"])
	}
}

func TestParseTypeScriptObjectReturnTypesAndGenerics(t *testing.T) {
	src := `export interface Box<T extends { id: string }> {
  value: T;
  label?: string;
}

export type Merged<A, B> = A & B;

export const enum Status {
  Active = 1,
  Disabled = 2,
}

export declare module Legacy {
  export function ping(): string;
}

export abstract class Repository<T extends { id: string }> {
  protected abstract load(id: string): Promise<T | null>;

  public getSummary(id: string, note?: string): { id: string; ok: boolean } {
    const ok = Boolean(id);
    return { id: note ? id + note : id, ok };
  }

  private format = (item?: { id: string }): string => item?.id ?? "";
}

export function buildUser(name: string, nick?: string): { name: string; nick: string } {
  return { name, nick: nick ?? name };
}
`
	res, err := Parse(context.Background(), "repo.ts", []byte(src), true)
	if err != nil {
		t.Fatalf("unexpected TS parse error: %v", err)
	}

	got := map[string]struct {
		kind       string
		complexity int
		parent     string
	}{}
	for _, s := range res.Symbols {
		got[s.Name] = struct {
			kind       string
			complexity int
			parent     string
		}{string(s.Kind), s.Complexity, s.Parent}
	}

	for name, wantKind := range map[string]string{
		"Box":        "interface",
		"Merged":     "type_alias",
		"Status":     "enum",
		"Legacy":     "namespace",
		"ping":       "function",
		"Repository": "class",
		"load":       "method",
		"getSummary": "method",
		"format":     "method",
		"buildUser":  "function",
	} {
		sym, ok := got[name]
		if !ok {
			t.Errorf("missing TS symbol %q (got: %+v)", name, res.Symbols)
			continue
		}
		if sym.kind != wantKind {
			t.Errorf("TS symbol %q kind = %q; want %q", name, sym.kind, wantKind)
		}
	}
	if got["getSummary"].complexity != 2 {
		t.Errorf("getSummary complexity = %d; want 2 (optional param '?:' must not count as ternary)", got["getSummary"].complexity)
	}
	if got["buildUser"].complexity != 2 {
		t.Errorf("buildUser complexity = %d; want 2 (optional param '?:' must not count as ternary)", got["buildUser"].complexity)
	}
	if got["format"].parent != "Repository" {
		t.Errorf("expected format parent Repository, got %q", got["format"].parent)
	}
}
