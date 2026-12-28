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
const tpl = ` + "`hello ${name ? 'world' : 'guest'}`" + `;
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
