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
