// Package python implements the language.Analyzer adapter for Python (.py, .pyw)
// using a pure-Go, zero-CGO indentation-aware structural parser.
// It never executes Python source code and enforces nesting depth and context cancellation.
package python

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
)

const maxNestingDepth = 512

var (
	reDef    = regexp.MustCompile(`^(?:async\s+)?def\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:\[[^\]]*\]\s*)?\(`)
	reClass  = regexp.MustCompile(`^class\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:\[[^\]]*\]\s*)?(?:\(|:)`)
	reVar    = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\s*(?::[^=]+)?=(.*)`)
	reLambda = regexp.MustCompile(`^lambda\b`)
)

type PyAnalyzer struct{}

func NewPyAnalyzer() *PyAnalyzer {
	return &PyAnalyzer{}
}

func (p *PyAnalyzer) Definitions() language.LanguageDefinition {
	return language.LanguageDefinition{
		ID:         "python",
		Name:       "Python",
		Extensions: []string{".py", ".pyw"},
		Parser:     language.ParserTypeNative,
		Capabilities: language.Capabilities{
			SyntaxTree:   true,
			Functions:    true,
			Methods:      true,
			Classes:      true,
			Structs:      false,
			Interface:    false,
			Enums:        false,
			TypeAliases:  false,
			Constants:    true,
			Imports:      true,
			Exports:      true,
			Variables:    true,
			Complexity:   true,
			Dependencies: true,
		},
	}
}

type parseResult struct {
	path       string
	source     []byte
	symbols    []ir.Symbol
	imports    []ir.Import
	exports    []ir.Export
	allNames   map[string]struct{}
	hasAll     bool
	complexity int
}

type scopeFrame struct {
	indent   int
	name     string
	kind     ir.SymbolKind
	symIndex int
}

func (p *PyAnalyzer) Parse(ctx context.Context, source []byte) (*language.ParsedUnit, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	res, err := parsePython(ctx, "", source)
	if err != nil {
		return nil, err
	}

	return &language.ParsedUnit{
		AST:  res,
		Data: source,
	}, nil
}

func (p *PyAnalyzer) Extract(ctx context.Context, parsed *language.ParsedUnit) (*ir.File, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if parsed == nil {
		return nil, fmt.Errorf("parsed unit is nil")
	}

	res, ok := parsed.AST.(*parseResult)
	if !ok || res == nil {
		return nil, fmt.Errorf("invalid Python parsed unit AST")
	}

	path := res.path
	if parsed.Path != "" {
		path = parsed.Path
	}

	file := &ir.File{
		Path:       path,
		Language:   "python",
		Lines:      ir.CountPythonLines(res.source),
		Symbols:    make([]ir.Symbol, len(res.symbols)),
		Imports:    make([]ir.Import, len(res.imports)),
		Complexity: res.complexity,
	}

	for i, s := range res.symbols {
		s.Location.File = path
		if s.Parent == "" {
			if res.hasAll {
				_, exported := res.allNames[s.Name]
				s.Exported = exported
			} else {
				s.Exported = !strings.HasPrefix(s.Name, "_")
			}
			if s.Exported {
				file.Exports = append(file.Exports, ir.Export{
					Name:     s.Name,
					SymbolID: s.ID,
					Location: s.Location,
				})
			}
		}
		file.Symbols[i] = s
	}

	for i, imp := range res.imports {
		imp.Location.File = path
		file.Imports[i] = imp
		file.Dependencies = append(file.Dependencies, ir.Dependency{
			Target: imp.Source,
			Type:   imp.Kind,
		})
	}

	return file, nil
}

func parsePython(ctx context.Context, path string, source []byte) (*parseResult, error) {
	res := &parseResult{
		path:     path,
		source:   source,
		allNames: make(map[string]struct{}),
	}

	text := strings.ReplaceAll(string(source), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return res, nil
	}

	// Validate strings/delimiters safely before line-by-line structural extraction.
	if err := validatePythonLexical(ctx, text); err != nil {
		return nil, fmt.Errorf("python parse error: %w", err)
	}

	rawLines := strings.Split(text, "\n")
	// Logical lines join backslash continuations and unclosed parentheses/brackets/braces.
	type logicalLine struct {
		startLine int
		endLine   int
		indent    int
		text      string
	}

	var logical []logicalLine
	inTriple := byte(0)
	for idx := 0; idx < len(rawLines); idx++ {
		if idx%512 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}

		raw := rawLines[idx]
		lineNum := idx + 1

		if inTriple != 0 {
			inTriple = updateTripleState(raw, inTriple)
			continue
		}

		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		indent := leadingIndent(raw)
		buf := stripInlineComment(trimmed)
		startLine := lineNum
		endLine := lineNum
		parenDepth := parenDelta(buf)
		inTriple = updateTripleState(buf, 0)

		for (parenDepth > 0 || strings.HasSuffix(strings.TrimSpace(buf), `\`)) && idx+1 < len(rawLines) {
			idx++
			endLine = idx + 1
			nextRaw := rawLines[idx]
			if strings.HasSuffix(strings.TrimSpace(buf), `\`) {
				buf = strings.TrimSuffix(strings.TrimSpace(buf), `\`) + " "
			}
			nextClean := stripInlineComment(strings.TrimSpace(nextRaw))
			buf += " " + nextClean
			parenDepth += parenDelta(nextClean)
			inTriple = updateTripleState(nextClean, inTriple)
		}

		logical = append(logical, logicalLine{
			startLine: startLine,
			endLine:   endLine,
			indent:    indent,
			text:      strings.TrimSpace(buf),
		})
	}

	var stack []scopeFrame

	closeScopes := func(currentIndent int, prevEndLine int) {
		for len(stack) > 0 && currentIndent <= stack[len(stack)-1].indent {
			frame := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if prevEndLine >= res.symbols[frame.symIndex].Location.StartLine {
				res.symbols[frame.symIndex].Location.EndLine = prevEndLine
			}
		}
	}

	for idx, ll := range logical {
		if idx%256 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}

		prevEnd := ll.startLine
		if idx > 0 {
			prevEnd = logical[idx-1].endLine
		}
		closeScopes(ll.indent, prevEnd)

		t := ll.text
		if strings.HasPrefix(t, "@") {
			continue
		}

		// Accumulate complexity inside enclosing function/method scopes.
		if len(stack) > 0 {
			if delta := lineComplexity(t); delta > 0 {
				for si := len(stack) - 1; si >= 0; si-- {
					if stack[si].kind == ir.KindFunction || stack[si].kind == ir.KindMethod {
						res.symbols[stack[si].symIndex].Complexity += delta
						res.complexity += delta
						break
					}
				}
			}
		}

		// Import statements.
		if strings.HasPrefix(t, "import ") {
			parseImportStmt(res, t, ll.startLine, ll.endLine, ll.indent+1)
			continue
		}
		if strings.HasPrefix(t, "from ") && strings.Contains(t, " import ") {
			parseFromImportStmt(res, t, ll.startLine, ll.endLine, ll.indent+1)
			continue
		}

		parentName := ""
		parentKind := ir.SymbolKind("")
		if len(stack) > 0 {
			parentName = stack[len(stack)-1].name
			parentKind = stack[len(stack)-1].kind
		}

		// Function / async function / method.
		if strings.HasPrefix(t, "def ") || strings.HasPrefix(t, "async def ") {
			m := reDef.FindStringSubmatch(t)
			colonIdx := findHeaderColon(t)
			if len(m) != 2 || colonIdx < 0 {
				return nil, fmt.Errorf("python parse error: invalid function definition at line %d", ll.startLine)
			}
			name := m[1]
			kind := ir.KindFunction
			if parentKind == ir.KindClass {
				kind = ir.KindMethod
			}
			id := scopedID(kind, parentName, name)
			symIdx := len(res.symbols)
			inlineBody := strings.TrimSpace(t[colonIdx+1:])
			fnComplexity := 1
			if inlineBody != "" {
				fnComplexity += lineComplexity(inlineBody)
			}
			res.symbols = append(res.symbols, ir.Symbol{
				ID:         id,
				Name:       name,
				Kind:       kind,
				Visibility: pythonVisibility(name),
				Parent:     parentName,
				Location: ir.Location{
					StartLine:   ll.startLine,
					StartColumn: ll.indent + 1,
					EndLine:     ll.endLine,
					EndColumn:   len(t) + ll.indent + 1,
				},
				Complexity: fnComplexity,
			})
			res.complexity += fnComplexity
			if inlineBody == "" {
				if len(stack)+1 > maxNestingDepth {
					return nil, fmt.Errorf("python parse error: nesting exceeds maximum depth %d at line %d", maxNestingDepth, ll.startLine)
				}
				stack = append(stack, scopeFrame{indent: ll.indent, name: name, kind: kind, symIndex: symIdx})
			}
			continue
		}

		// Class definition.
		if strings.HasPrefix(t, "class ") {
			m := reClass.FindStringSubmatch(t)
			colonIdx := findHeaderColon(t)
			if len(m) != 2 || colonIdx < 0 {
				return nil, fmt.Errorf("python parse error: invalid class definition at line %d", ll.startLine)
			}
			name := m[1]
			id := scopedID(ir.KindClass, parentName, name)
			symIdx := len(res.symbols)
			inlineBody := strings.TrimSpace(t[colonIdx+1:])
			res.symbols = append(res.symbols, ir.Symbol{
				ID:         id,
				Name:       name,
				Kind:       ir.KindClass,
				Visibility: pythonVisibility(name),
				Parent:     parentName,
				Location: ir.Location{
					StartLine:   ll.startLine,
					StartColumn: ll.indent + 1,
					EndLine:     ll.endLine,
					EndColumn:   len(t) + ll.indent + 1,
				},
			})
			if inlineBody == "" {
				if len(stack)+1 > maxNestingDepth {
					return nil, fmt.Errorf("python parse error: nesting exceeds maximum depth %d at line %d", maxNestingDepth, ll.startLine)
				}
				stack = append(stack, scopeFrame{indent: ll.indent, name: name, kind: ir.KindClass, symIndex: symIdx})
			}
			continue
		}

		// Module-level or class-level assignment (including lambda functions).
		if parentName == "" || parentKind == ir.KindClass {
			if m := reVar.FindStringSubmatch(t); len(m) == 3 && !strings.HasPrefix(m[2], "=") {
				name := m[1]
				if name == "__all__" {
					res.hasAll = true
					for _, n := range extractQuotedNames(t) {
						res.allNames[n] = struct{}{}
					}
					continue
				}
				rhs := strings.TrimSpace(m[2])
				if reLambda.MatchString(rhs) {
					kind := ir.KindFunction
					if parentKind == ir.KindClass {
						kind = ir.KindMethod
					}
					complexity := 1 + lineComplexity(rhs)
					id := scopedID(kind, parentName, name)
					res.symbols = append(res.symbols, ir.Symbol{
						ID:         id,
						Name:       name,
						Kind:       kind,
						Visibility: pythonVisibility(name),
						Parent:     parentName,
						Location: ir.Location{
							StartLine:   ll.startLine,
							StartColumn: ll.indent + 1,
							EndLine:     ll.endLine,
							EndColumn:   len(t) + ll.indent + 1,
						},
						Complexity: complexity,
					})
					res.complexity += complexity
					continue
				}
				kind := ir.KindVariable
				if isUpperConstant(name) {
					kind = ir.KindConstant
				}
				id := scopedID(kind, parentName, name)
				res.symbols = append(res.symbols, ir.Symbol{
					ID:         id,
					Name:       name,
					Kind:       kind,
					Visibility: pythonVisibility(name),
					Parent:     parentName,
					Location: ir.Location{
						StartLine:   ll.startLine,
						StartColumn: ll.indent + 1,
						EndLine:     ll.endLine,
						EndColumn:   len(t) + ll.indent + 1,
					},
				})
			}
		}
	}

	if len(logical) > 0 {
		closeScopes(-1, logical[len(logical)-1].endLine)
	}

	return res, nil
}

func validatePythonLexical(ctx context.Context, text string) error {
	var stack []struct {
		ch   byte
		line int
	}
	line := 1
	n := len(text)
	for i := 0; i < n; i++ {
		if i%2048 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		ch := text[i]
		if ch == '\n' {
			line++
			continue
		}
		if ch == '#' {
			for i < n && text[i] != '\n' {
				i++
			}
			line++
			continue
		}
		if ch == '\'' || ch == '"' {
			startLine := line
			if i+2 < n && text[i+1] == ch && text[i+2] == ch {
				quote := ch
				i += 3
				closed := false
				for i < n {
					if text[i] == '\n' {
						line++
					}
					if text[i] == '\\' {
						i++
						if i < n && text[i] == '\n' {
							line++
						}
						i++
						continue
					}
					if i+2 < n && text[i] == quote && text[i+1] == quote && text[i+2] == quote {
						i += 2
						closed = true
						break
					}
					i++
				}
				if !closed {
					return fmt.Errorf("unterminated triple-quoted string at line %d", startLine)
				}
				continue
			}

			quote := ch
			i++
			closed := false
			for i < n && text[i] != '\n' {
				if text[i] == '\\' {
					i++
					if i < n && text[i] == '\n' {
						line++
					}
					i++
					continue
				}
				if text[i] == quote {
					closed = true
					break
				}
				i++
			}
			if !closed {
				return fmt.Errorf("unterminated string literal at line %d", startLine)
			}
			continue
		}

		switch ch {
		case '(', '[', '{':
			stack = append(stack, struct {
				ch   byte
				line int
			}{ch: ch, line: line})
			if len(stack) > maxNestingDepth {
				return fmt.Errorf("nesting exceeds maximum depth %d at line %d", maxNestingDepth, line)
			}
		case ')', ']', '}':
			if len(stack) == 0 {
				return fmt.Errorf("unexpected %q at line %d", ch, line)
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if (ch == ')' && top.ch != '(') || (ch == ']' && top.ch != '[') || (ch == '}' && top.ch != '{') {
				return fmt.Errorf("mismatched %q at line %d (opened %q at line %d)", ch, line, top.ch, top.line)
			}
		}
	}

	if len(stack) > 0 {
		top := stack[len(stack)-1]
		return fmt.Errorf("unclosed %q opened at line %d", top.ch, top.line)
	}
	return nil
}

func parseImportStmt(res *parseResult, stmt string, startLine, endLine, col int) {
	rest := strings.TrimSpace(strings.TrimPrefix(stmt, "import "))
	parts := strings.Split(rest, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		fields := strings.Fields(part)
		source := fields[0]
		alias := ""
		if len(fields) >= 3 && fields[1] == "as" {
			alias = fields[2]
		}
		res.imports = append(res.imports, ir.Import{
			Source: source,
			Alias:  alias,
			Kind:   ir.ImportKindModule,
			Location: ir.Location{
				StartLine:   startLine,
				StartColumn: col,
				EndLine:     endLine,
				EndColumn:   col + len(stmt),
			},
		})
	}
}

func parseFromImportStmt(res *parseResult, stmt string, startLine, endLine, col int) {
	rest := strings.TrimSpace(strings.TrimPrefix(stmt, "from "))
	idx := strings.Index(rest, " import ")
	if idx < 0 {
		return
	}
	module := strings.TrimSpace(rest[:idx])
	namesPart := strings.TrimSpace(rest[idx+len(" import "):])
	namesPart = strings.TrimPrefix(namesPart, "(")
	namesPart = strings.TrimSuffix(namesPart, ")")
	var names []string
	for _, raw := range strings.Split(namesPart, ",") {
		part := strings.TrimSpace(raw)
		if part == "" || part == "*" {
			continue
		}
		fields := strings.Fields(part)
		if len(fields) > 0 && fields[0] != "" {
			names = append(names, fields[0])
		}
	}
	kind := ir.ImportKindModule
	if strings.HasPrefix(module, ".") {
		kind = ir.ImportKindInternal
	}
	res.imports = append(res.imports, ir.Import{
		Source: module,
		Names:  names,
		Kind:   kind,
		Location: ir.Location{
			StartLine:   startLine,
			StartColumn: col,
			EndLine:     endLine,
			EndColumn:   col + len(stmt),
		},
	})
}

func leadingIndent(raw string) int {
	col := 0
	for _, ch := range raw {
		if ch == ' ' {
			col++
		} else if ch == '\t' {
			col += 4
		} else {
			break
		}
	}
	return col
}

func stripInlineComment(s string) string {
	quote := byte(0)
	triple := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' && quote != 0 {
			i++
			continue
		}
		if quote != 0 {
			if triple {
				if i+2 < len(s) && s[i] == quote && s[i+1] == quote && s[i+2] == quote {
					quote = 0
					triple = false
					i += 2
				}
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			if i+2 < len(s) && s[i+1] == ch && s[i+2] == ch {
				quote = ch
				triple = true
				i += 2
			} else {
				quote = ch
				triple = false
			}
			continue
		}
		if ch == '#' {
			return strings.TrimSpace(s[:i])
		}
	}
	return s
}

func parenDelta(s string) int {
	delta := 0
	quote := byte(0)
	triple := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' && quote != 0 {
			i++
			continue
		}
		if quote != 0 {
			if triple {
				if i+2 < len(s) && s[i] == quote && s[i+1] == quote && s[i+2] == quote {
					quote = 0
					triple = false
					i += 2
				}
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			if i+2 < len(s) && s[i+1] == ch && s[i+2] == ch {
				quote = ch
				triple = true
				i += 2
			} else {
				quote = ch
				triple = false
			}
			continue
		}
		switch ch {
		case '(', '[', '{':
			delta++
		case ')', ']', '}':
			delta--
		}
	}
	return delta
}

// updateTripleState tracks regular single/double-quoted strings so that
// sequences like `s = "'''"` do not falsely start a multiline docstring.
func updateTripleState(s string, state byte) byte {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' && (state != 0 || quote != 0) {
			i++
			continue
		}
		if state != 0 {
			if i+2 < len(s) && ch == state && s[i+1] == state && s[i+2] == state {
				state = 0
				i += 2
			}
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '#' {
			break
		}
		if ch == '\'' || ch == '"' {
			if i+2 < len(s) && s[i+1] == ch && s[i+2] == ch {
				state = ch
				i += 2
			} else {
				quote = ch
			}
		}
	}
	return state
}

// findHeaderColon finds the ':' closing a def/class header at delimiter depth 0
// and outside string literals (supporting single-line suites like `def f(): pass`).
func findHeaderColon(s string) int {
	depth := 0
	quote := byte(0)
	triple := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' && quote != 0 {
			i++
			continue
		}
		if quote != 0 {
			if triple {
				if i+2 < len(s) && s[i] == quote && s[i+1] == quote && s[i+2] == quote {
					quote = 0
					triple = false
					i += 2
				}
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			if i+2 < len(s) && s[i+1] == ch && s[i+2] == ch {
				quote = ch
				triple = true
				i += 2
			} else {
				quote = ch
				triple = false
			}
			continue
		}
		switch ch {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ':':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func stripStringLiterals(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	quote := byte(0)
	triple := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' && quote != 0 {
			i++
			continue
		}
		if quote != 0 {
			if triple {
				if i+2 < len(s) && s[i] == quote && s[i+1] == quote && s[i+2] == quote {
					quote = 0
					triple = false
					i += 2
				}
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			sb.WriteByte(' ')
			if i+2 < len(s) && s[i+1] == ch && s[i+2] == ch {
				quote = ch
				triple = true
				i += 2
			} else {
				quote = ch
				triple = false
			}
			continue
		}
		sb.WriteByte(ch)
	}
	return sb.String()
}

func lineComplexity(t string) int {
	clean := stripStringLiterals(t)
	delta := 0
	words := strings.FieldsFunc(clean, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
	})
	for i, w := range words {
		switch w {
		case "if", "elif", "for", "while", "except", "and", "or":
			delta++
		case "case":
			if i == 0 {
				delta++
			}
		}
	}
	return delta
}

func pythonVisibility(name string) ir.Visibility {
	if strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__") && len(name) > 4 {
		return ir.VisibilityPublic
	}
	if strings.HasPrefix(name, "__") {
		return ir.VisibilityPrivate
	}
	if strings.HasPrefix(name, "_") {
		return ir.VisibilityProtected
	}
	return ir.VisibilityPublic
}

func isUpperConstant(name string) bool {
	if name == "" || strings.HasPrefix(name, "__") {
		return false
	}
	hasLetter := false
	for _, r := range name {
		if unicode.IsLetter(r) {
			hasLetter = true
			if !unicode.IsUpper(r) {
				return false
			}
		}
	}
	return hasLetter
}

func extractQuotedNames(s string) []string {
	var names []string
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' || s[i] == '"' {
			q := s[i]
			start := i + 1
			i++
			for i < len(s) && s[i] != q {
				i++
			}
			if i < len(s) && i > start {
				names = append(names, s[start:i])
			}
		}
	}
	return names
}

func scopedID(kind ir.SymbolKind, parent, name string) string {
	if parent != "" {
		return fmt.Sprintf("%s:%s.%s", kind, parent, name)
	}
	return fmt.Sprintf("%s:%s", kind, name)
}
