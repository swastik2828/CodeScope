// Package jsts implements a pure-Go, zero-CGO lexer and structural AST parser
// shared by the JavaScript and TypeScript language adapters.
// It never executes analyzed source code and enforces nesting depth and context cancellation.
package jsts

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/swastik2828/CodeScope/internal/ir"
)

const maxNestingDepth = 512

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokIdent
	tokString
	tokNumber
	tokPunct
	tokTemplate
)

type token struct {
	kind    tokenKind
	value   string
	line    int
	col     int
	endLine int
	endCol  int
}

// ParseResult holds extracted language-neutral constructs prior to IR conversion.
type ParseResult struct {
	Path         string
	Language     string
	Source       []byte
	IsTypeScript bool
	Symbols      []ir.Symbol
	Imports      []ir.Import
	Exports      []ir.Export
	Complexity   int
}

// Parse tokenizes and structurally parses JavaScript or TypeScript source code.
func Parse(ctx context.Context, path string, source []byte, isTS bool) (*ParseResult, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	langID := "javascript"
	if isTS {
		langID = "typescript"
	}

	res := &ParseResult{
		Path:         path,
		Language:     langID,
		Source:       source,
		IsTypeScript: isTS,
	}

	if len(strings.TrimSpace(string(source))) == 0 {
		return res, nil
	}

	lowerPath := strings.ToLower(path)
	isJSX := strings.HasSuffix(lowerPath, ".tsx") || strings.HasSuffix(lowerPath, ".jsx")

	tokens, err := tokenize(ctx, source, isJSX)
	if err != nil {
		return nil, fmt.Errorf("%s parse error: %w", langID, err)
	}

	if err := validateBalanced(ctx, tokens); err != nil {
		return nil, fmt.Errorf("%s parse error: %w", langID, err)
	}

	p := &parser{
		ctx:    ctx,
		tokens: tokens,
		res:    res,
		isTS:   isTS,
	}
	if err := p.parseTopLevel(0, len(tokens), "", false); err != nil {
		return nil, fmt.Errorf("%s parse error: %w", langID, err)
	}

	return res, nil
}

// ToIR converts the parsed JS/TS result into the common IR representation.
func (r *ParseResult) ToIR(ctx context.Context) (*ir.File, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	file := &ir.File{
		Path:       r.Path,
		Language:   r.Language,
		Lines:      ir.CountLines(r.Source, "//", "/*", "*/"),
		Symbols:    make([]ir.Symbol, len(r.Symbols)),
		Imports:    make([]ir.Import, len(r.Imports)),
		Exports:    make([]ir.Export, len(r.Exports)),
		Complexity: r.Complexity,
	}

	for i, s := range r.Symbols {
		s.Location.File = r.Path
		file.Symbols[i] = s
	}
	for i, imp := range r.Imports {
		imp.Location.File = r.Path
		file.Imports[i] = imp
		file.Dependencies = append(file.Dependencies, ir.Dependency{
			Target: imp.Source,
			Type:   imp.Kind,
		})
	}
	for i, exp := range r.Exports {
		exp.Location.File = r.Path
		file.Exports[i] = exp
	}

	return file, nil
}

type lexFrameKind int

const (
	frameJSExpr lexFrameKind = iota // {...} inside JSX or template expression
	frameJSXText                    // text body between <Tag> and </Tag>
	frameJSXTag                     // attributes inside <Tag ...>
)

type lexFrame struct {
	kind       lexFrameKind
	braceDepth int
}

func tokenize(ctx context.Context, src []byte, isJSX bool) ([]token, error) {
	s := string(src)
	n := len(s)
	i := 0
	line := 1
	col := 1
	var tokens []token
	var frames []lexFrame

	topFrame := func() *lexFrame {
		if len(frames) == 0 {
			return nil
		}
		return &frames[len(frames)-1]
	}

	advance := func() rune {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == '\n' {
			line++
			col = 1
		} else {
			col++
		}
		return r
	}

	peekByte := func(offset int) byte {
		idx := i + offset
		if idx >= n {
			return 0
		}
		return s[idx]
	}

	skipSpacesAt := func(idx int) int {
		for idx < n && (s[idx] == ' ' || s[idx] == '\t' || s[idx] == '\n' || s[idx] == '\r' || s[idx] == '\f' || s[idx] == '\v') {
			idx++
		}
		return idx
	}

	// looksLikeJSXOpen reports whether s[i:] (starting at '<') opens a JSX element or fragment.
	looksLikeJSXOpen := func(inJSXText bool) bool {
		if !isJSX || i >= n || s[i] != '<' {
			return false
		}
		next := peekByte(1)
		// Closing tag `</...>` is handled separately.
		if next == '/' {
			return false
		}
		// Fragment `<>`.
		if next == '>' {
			return true
		}
		if !inJSXText {
			if len(tokens) > 0 {
				prev := tokens[len(tokens)-1]
				if prev.kind == tokPunct {
					switch prev.value {
					case "(", "[", "{", ",", ";", ":", "?", "=", "=>", "&&", "||", "??", "!", "+", "-", "*":
					default:
						return false
					}
				} else if prev.kind == tokIdent {
					switch prev.value {
					case "return", "yield", "await", "throw", "case", "default", "else", "do":
					default:
						return false
					}
				} else {
					return false
				}
			}
		}
		r, _ := utf8.DecodeRuneInString(s[i+1:])
		if !isIdentStart(r) || r == '#' {
			return false
		}
		if inJSXText {
			return true
		}
		// Avoid confusing TypeScript generic arrow params (`<T,>` or `<T extends Foo>`) with JSX.
		j := i + 1
		for j < n {
			nr, sz := utf8.DecodeRuneInString(s[j:])
			if !isIdentPart(nr) && nr != '.' && nr != '-' {
				break
			}
			j += sz
		}
		j = skipSpacesAt(j)
		if j < n && s[j] == ',' {
			return false
		}
		if strings.HasPrefix(s[j:], "extends") {
			after := j + len("extends")
			if after >= n || !isIdentPart(rune(s[after])) {
				return false
			}
		}
		return true
	}

	canStartRegex := func() bool {
		if peekByte(1) == '>' {
			// Self-closing JSX tag `/>` is never a regex literal.
			return false
		}
		if len(tokens) == 0 {
			return true
		}
		prev := tokens[len(tokens)-1]
		if prev.kind == tokPunct {
			switch prev.value {
			case "(", "[", "{", ",", ";", ":", "?", "=", "==", "===", "!=", "!==", "=>", "&&", "||", "??", "??=", "!", "~", "+", "-", "*", "%", "&", "|", "^":
				return true
			default:
				return false
			}
		}
		if prev.kind == tokIdent {
			switch prev.value {
			case "return", "throw", "case", "in", "of", "typeof", "void", "delete", "new", "yield", "await", "else", "do":
				return true
			}
		}
		return false
	}

	// scanTemplate consumes a template literal starting at '`', properly skipping
	// nested strings, comments, and recursively nested backticks inside `${...}` expressions.
	var scanTemplate func(depth int) error
	scanTemplate = func(depth int) error {
		if depth > maxNestingDepth {
			return fmt.Errorf("template nesting exceeds maximum depth %d at %d:%d", maxNestingDepth, line, col)
		}
		startLine, startCol := line, col
		advance() // consume opening '`'
		braceDepth := 0
		closed := false
		for i < n {
			c := s[i]
			if braceDepth == 0 {
				if c == '\\' {
					advance()
					if i < n {
						advance()
					}
					continue
				}
				if c == '$' && peekByte(1) == '{' {
					advance()
					advance()
					braceDepth = 1
					continue
				}
				if c == '`' {
					advance()
					closed = true
					break
				}
				advance()
				continue
			}

			// Inside `${...}` expression.
			if c == '/' && peekByte(1) == '/' {
				for i < n && s[i] != '\n' {
					advance()
				}
				continue
			}
			if c == '/' && peekByte(1) == '*' {
				advance()
				advance()
				for i < n {
					if s[i] == '*' && peekByte(1) == '/' {
						advance()
						advance()
						break
					}
					advance()
				}
				continue
			}
			if c == '\'' || c == '"' {
				q := c
				advance()
				for i < n {
					if s[i] == '\\' {
						advance()
						if i < n {
							advance()
						}
						continue
					}
					if s[i] == q {
						advance()
						break
					}
					advance()
				}
				continue
			}
			if c == '`' {
				if err := scanTemplate(depth + 1); err != nil {
					return err
				}
				// Drop the inner nested tokTemplate token so outer emits one token.
				if len(tokens) > 0 && tokens[len(tokens)-1].kind == tokTemplate {
					tokens = tokens[:len(tokens)-1]
				}
				continue
			}
			if c == '{' {
				braceDepth++
				if braceDepth > maxNestingDepth {
					return fmt.Errorf("template nesting exceeds maximum depth %d", maxNestingDepth)
				}
			} else if c == '}' {
				braceDepth--
			}
			advance()
		}
		if !closed {
			return fmt.Errorf("unterminated template literal at %d:%d", startLine, startCol)
		}
		tokens = append(tokens, token{
			kind:    tokTemplate,
			value:   "",
			line:    startLine,
			col:     startCol,
			endLine: line,
			endCol:  col,
		})
		return nil
	}

	steps := 0
	for i < n {
		steps++
		if steps%1024 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}

		ch := s[i]

		// Inside JSX text body: treat prose (apostrophes, URLs like https://, slashes,
		// parentheses, etc.) as plain text until `<`, `{`, or `}`.
		if f := topFrame(); f != nil && f.kind == frameJSXText {
			if ch == '{' {
				startLine, startCol := line, col
				advance()
				tokens = append(tokens, token{kind: tokPunct, value: "{", line: startLine, col: startCol, endLine: line, endCol: col})
				frames = append(frames, lexFrame{kind: frameJSExpr, braceDepth: 1})
				continue
			}
			if ch == '<' {
				if peekByte(1) == '/' {
					// Closing JSX tag `</Tag>` or fragment `</>`.
					advance()
					advance()
					for i < n && s[i] != '>' {
						advance()
					}
					if i < n && s[i] == '>' {
						advance()
					}
					frames = frames[:len(frames)-1]
					continue
				}
				if looksLikeJSXOpen(true) {
					if peekByte(1) == '>' {
						// Fragment `<>`.
						advance()
						advance()
						frames = append(frames, lexFrame{kind: frameJSXText})
						continue
					}
					advance() // consume '<'
					for i < n {
						nr, _ := utf8.DecodeRuneInString(s[i:])
						if !isIdentPart(nr) && nr != '.' && nr != '-' {
							break
						}
						advance()
					}
					frames = append(frames, lexFrame{kind: frameJSXTag})
					continue
				}
			}
			advance()
			continue
		}

		// Inside JSX opening tag attributes `<Tag ... >` or `<Tag ... />`.
		if f := topFrame(); f != nil && f.kind == frameJSXTag {
			if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f' || ch == '\v' {
				advance()
				continue
			}
			if ch == '/' && peekByte(1) == '>' {
				advance()
				advance()
				frames = frames[:len(frames)-1]
				continue
			}
			if ch == '<' {
				// Skip generic type arguments on JSX elements, e.g. <Select<Option> ... />.
				gDepth := 0
				for i < n {
					if s[i] == '<' {
						gDepth++
					} else if s[i] == '>' {
						gDepth--
						advance()
						if gDepth == 0 {
							break
						}
						continue
					}
					advance()
				}
				continue
			}
			if ch == '>' {
				advance()
				f.kind = frameJSXText
				continue
			}
			if ch == '{' {
				startLine, startCol := line, col
				advance()
				tokens = append(tokens, token{kind: tokPunct, value: "{", line: startLine, col: startCol, endLine: line, endCol: col})
				frames = append(frames, lexFrame{kind: frameJSExpr, braceDepth: 1})
				continue
			}
			if ch == '\'' || ch == '"' {
				quote := ch
				startLine, startCol := line, col
				advance()
				var sb strings.Builder
				closed := false
				for i < n {
					if s[i] == '\\' {
						advance()
						if i < n {
							sb.WriteRune(advance())
						}
						continue
					}
					if s[i] == quote {
						advance()
						closed = true
						break
					}
					sb.WriteRune(advance())
				}
				if !closed {
					return nil, fmt.Errorf("unterminated string literal at %d:%d", startLine, startCol)
				}
				tokens = append(tokens, token{kind: tokString, value: sb.String(), line: startLine, col: startCol, endLine: line, endCol: col})
				continue
			}
			if ch == '/' && peekByte(1) == '/' {
				for i < n && s[i] != '\n' {
					advance()
				}
				continue
			}
			if ch == '/' && peekByte(1) == '*' {
				advance()
				advance()
				for i < n {
					if s[i] == '*' && peekByte(1) == '/' {
						advance()
						advance()
						break
					}
					advance()
				}
				continue
			}
			if ch == '=' {
				advance()
				continue
			}
			advance()
			continue
		}

		// Whitespace.
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f' || ch == '\v' {
			advance()
			continue
		}

		// Single-line comment.
		if ch == '/' && peekByte(1) == '/' {
			for i < n && s[i] != '\n' {
				advance()
			}
			continue
		}

		// Block comment.
		if ch == '/' && peekByte(1) == '*' {
			startLine, startCol := line, col
			advance()
			advance()
			closed := false
			for i < n {
				if s[i] == '*' && peekByte(1) == '/' {
					advance()
					advance()
					closed = true
					break
				}
				advance()
			}
			if !closed {
				return nil, fmt.Errorf("unterminated block comment at %d:%d", startLine, startCol)
			}
			continue
		}

		// Shebang at start of file.
		if i == 0 && ch == '#' && peekByte(1) == '!' {
			for i < n && s[i] != '\n' {
				advance()
			}
			continue
		}

		// JSX element or fragment opening in JS/TS expression context.
		if ch == '<' && looksLikeJSXOpen(false) {
			if peekByte(1) == '>' {
				advance()
				advance()
				frames = append(frames, lexFrame{kind: frameJSXText})
				continue
			}
			advance() // consume '<'
			for i < n {
				nr, _ := utf8.DecodeRuneInString(s[i:])
				if !isIdentPart(nr) && nr != '.' && nr != '-' {
					break
				}
				advance()
			}
			frames = append(frames, lexFrame{kind: frameJSXTag})
			continue
		}

		// Track brace depth inside JSX `{ ... }` expressions so `}` returns to JSX.
		if f := topFrame(); f != nil && f.kind == frameJSExpr {
			if ch == '{' {
				f.braceDepth++
			} else if ch == '}' {
				f.braceDepth--
				if f.braceDepth == 0 {
					startLine, startCol := line, col
					advance()
					tokens = append(tokens, token{kind: tokPunct, value: "}", line: startLine, col: startCol, endLine: line, endCol: col})
					frames = frames[:len(frames)-1]
					continue
				}
			}
		}

		// String literals (' or ").
		if ch == '\'' || ch == '"' {
			quote := ch
			startLine, startCol := line, col
			advance()
			var sb strings.Builder
			closed := false
			for i < n {
				if s[i] == '\\' {
					advance()
					if i < n {
						sb.WriteRune(advance())
					}
					continue
				}
				if s[i] == quote {
					advance()
					closed = true
					break
				}
				sb.WriteRune(advance())
			}
			if !closed {
				return nil, fmt.Errorf("unterminated string literal at %d:%d", startLine, startCol)
			}
			tokens = append(tokens, token{
				kind:    tokString,
				value:   sb.String(),
				line:    startLine,
				col:     startCol,
				endLine: line,
				endCol:  col,
			})
			continue
		}

		// Template literal (`...`). Handles escapes and recursively nested ${...}.
		if ch == '`' {
			if err := scanTemplate(0); err != nil {
				return nil, err
			}
			continue
		}

		// Regex literal (when `/` cannot be division).
		if ch == '/' && canStartRegex() {
			startLine, startCol := line, col
			savedI, savedLine, savedCol := i, line, col
			advance()
			inClass := false
			closed := false
			for i < n && s[i] != '\n' {
				if s[i] == '\\' {
					advance()
					if i < n && s[i] != '\n' {
						advance()
					}
					continue
				}
				if s[i] == '[' {
					inClass = true
				} else if s[i] == ']' {
					inClass = false
				} else if s[i] == '/' && !inClass {
					advance()
					for i < n && (s[i] >= 'a' && s[i] <= 'z') {
						advance()
					}
					closed = true
					break
				}
				advance()
			}
			if closed {
				tokens = append(tokens, token{
					kind:    tokString,
					value:   "",
					line:    startLine,
					col:     startCol,
					endLine: line,
					endCol:  col,
				})
				continue
			}
			// Fallback to division operator if not a valid single-line regex.
			i, line, col = savedI, savedLine, savedCol
		}

		// Identifiers (including $ and # private class fields).
		r, _ := utf8.DecodeRuneInString(s[i:])
		if isIdentStart(r) {
			start := i
			startLine, startCol := line, col
			advance()
			for i < n {
				nr, _ := utf8.DecodeRuneInString(s[i:])
				if !isIdentPart(nr) {
					break
				}
				advance()
			}
			tokens = append(tokens, token{
				kind:    tokIdent,
				value:   s[start:i],
				line:    startLine,
				col:     startCol,
				endLine: line,
				endCol:  col,
			})
			continue
		}

		// Numbers.
		if ch >= '0' && ch <= '9' {
			start := i
			startLine, startCol := line, col
			for i < n && (isIdentPart(rune(s[i])) || s[i] == '.') {
				advance()
			}
			tokens = append(tokens, token{
				kind:    tokNumber,
				value:   s[start:i],
				line:    startLine,
				col:     startCol,
				endLine: line,
				endCol:  col,
			})
			continue
		}

		// Multi-character punctuation / operators.
		startLine, startCol := line, col
		if i+2 < n {
			tri := s[i : i+3]
			if tri == "===" || tri == "!==" || tri == "..." || tri == "??=" {
				advance()
				advance()
				advance()
				tokens = append(tokens, token{kind: tokPunct, value: tri, line: startLine, col: startCol, endLine: line, endCol: col})
				continue
			}
		}
		if i+1 < n {
			bi := s[i : i+2]
			if bi == "=>" || bi == "&&" || bi == "||" || bi == "??" || bi == "?." || bi == "==" || bi == "!=" || bi == "<=" || bi == ">=" {
				advance()
				advance()
				tokens = append(tokens, token{kind: tokPunct, value: bi, line: startLine, col: startCol, endLine: line, endCol: col})
				continue
			}
		}

		val := string(advance())
		tokens = append(tokens, token{kind: tokPunct, value: val, line: startLine, col: startCol, endLine: line, endCol: col})
	}

	return tokens, nil
}

func isIdentStart(r rune) bool {
	return r == '_' || r == '$' || r == '#' || unicode.IsLetter(r)
}

func isIdentPart(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func validateBalanced(ctx context.Context, tokens []token) error {
	var stack []token
	for idx, tok := range tokens {
		if idx%1024 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		if tok.kind != tokPunct {
			continue
		}
		switch tok.value {
		case "{", "(", "[":
			stack = append(stack, tok)
			if len(stack) > maxNestingDepth {
				return fmt.Errorf("nesting exceeds maximum depth %d at %d:%d", maxNestingDepth, tok.line, tok.col)
			}
		case "}", ")", "]":
			if len(stack) == 0 {
				return fmt.Errorf("unexpected %q at %d:%d", tok.value, tok.line, tok.col)
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if (tok.value == "}" && top.value != "{") ||
				(tok.value == ")" && top.value != "(") ||
				(tok.value == "]" && top.value != "[") {
				return fmt.Errorf("mismatched %q at %d:%d (opened %q at %d:%d)", tok.value, tok.line, tok.col, top.value, top.line, top.col)
			}
		}
	}
	if len(stack) > 0 {
		top := stack[len(stack)-1]
		return fmt.Errorf("unclosed %q opened at %d:%d", top.value, top.line, top.col)
	}
	return nil
}

type parser struct {
	ctx    context.Context
	tokens []token
	res    *ParseResult
	isTS   bool
}

func (p *parser) checkCtx() error {
	if p.ctx != nil {
		return p.ctx.Err()
	}
	return nil
}

func (p *parser) matchBlock(start int, limit int) int {
	depth := 0
	open := p.tokens[start].value
	closeVal := "}"
	switch open {
	case "(":
		closeVal = ")"
	case "[":
		closeVal = "]"
	case "<":
		closeVal = ">"
	}
	for i := start; i < limit; i++ {
		if p.tokens[i].kind != tokPunct {
			continue
		}
		if p.tokens[i].value == open {
			depth++
		} else if p.tokens[i].value == closeVal {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func (p *parser) parseTopLevel(start, end int, parent string, defaultExport bool) error {
	i := start
	for i < end {
		if err := p.checkCtx(); err != nil {
			return err
		}

		tok := p.tokens[i]
		if tok.kind == tokPunct && tok.value == ";" {
			i++
			continue
		}

		// Skip decorators (`@decorator` or `@decorator(...)`).
		if tok.kind == tokPunct && tok.value == "@" {
			i++
			if i < end && p.tokens[i].kind == tokIdent {
				i++
				if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == "(" {
					if closeIdx := p.matchBlock(i, end); closeIdx >= 0 {
						i = closeIdx + 1
					}
				}
			}
			continue
		}

		exported := defaultExport
		isDefaultExport := false
		if tok.kind == tokIdent && tok.value == "export" {
			exported = true
			i++
			if i >= end {
				break
			}
			// Handle `export default ...`
			if p.tokens[i].kind == tokIdent && p.tokens[i].value == "default" {
				isDefaultExport = true
				i++
				if i >= end {
					break
				}
			}
			// Handle `export type { ... }` or `export { a, b as c } [from 'mod']`
			if p.tokens[i].kind == tokIdent && p.tokens[i].value == "type" && i+1 < end && p.tokens[i+1].kind == tokPunct && p.tokens[i+1].value == "{" {
				i++
			}
			if !isDefaultExport && p.tokens[i].kind == tokPunct && p.tokens[i].value == "{" {
				closeIdx := p.matchBlock(i, end)
				if closeIdx < 0 {
					return fmt.Errorf("unclosed export list at %d:%d", p.tokens[i].line, p.tokens[i].col)
				}
				nextIdx := closeIdx + 1
				// Re-export: `export { ... } from 'mod'`
				if nextIdx+1 < end && p.tokens[nextIdx].kind == tokIdent && p.tokens[nextIdx].value == "from" && p.tokens[nextIdx+1].kind == tokString {
					impTok := p.tokens[nextIdx+1]
					var names []string
					for j := i + 1; j < closeIdx; j++ {
						if p.tokens[j].kind == tokIdent && p.tokens[j].value != "as" && p.tokens[j].value != "type" {
							names = append(names, p.tokens[j].value)
							if j+2 < closeIdx && p.tokens[j+1].kind == tokIdent && p.tokens[j+1].value == "as" {
								j += 2
							}
						}
					}
					p.addImportWithNames(impTok.value, "", names, tok.line, tok.col, impTok.endLine, impTok.endCol)
					nextIdx += 2
				}
				// Record exported names, linking to local symbol ID when defined.
				for j := i + 1; j < closeIdx; j++ {
					if p.tokens[j].kind == tokIdent && p.tokens[j].value != "as" && p.tokens[j].value != "type" {
						localName := p.tokens[j].value
						exportName := localName
						if j+2 < closeIdx && p.tokens[j+1].kind == tokIdent && p.tokens[j+1].value == "as" && p.tokens[j+2].kind == tokIdent {
							exportName = p.tokens[j+2].value
							j += 2
						}
						symID := p.findLocalSymbolID(parent, localName)
						if symID == "" {
							symID = "export:" + exportName
						}
						p.addExport(exportName, symID, tok.line, tok.col, p.tokens[j].endLine, p.tokens[j].endCol)
					}
				}
				i = nextIdx
				continue
			}
			// Handle `export * [as ns] from 'mod'`
			if p.tokens[i].kind == tokPunct && p.tokens[i].value == "*" {
				alias := ""
				j := i + 1
				if j+1 < end && p.tokens[j].kind == tokIdent && p.tokens[j].value == "as" && p.tokens[j+1].kind == tokIdent {
					alias = p.tokens[j+1].value
					j += 2
				}
				if j+1 < end && p.tokens[j].kind == tokIdent && p.tokens[j].value == "from" && p.tokens[j+1].kind == tokString {
					impTok := p.tokens[j+1]
					p.addImport(impTok.value, alias, tok.line, tok.col, impTok.endLine, impTok.endCol)
					i = j + 2
					continue
				}
			}
			// Handle `export default () => ...` / `export default async () => ...`
			if isDefaultExport {
				stmtEnd := p.findStatementEnd(i, end)
				if fnBodyStart, fnBodyEnd, isFn := p.detectFunctionExpr(i, stmtEnd); isFn {
					complexity := 1
					if fnBodyStart >= 0 && fnBodyEnd > fnBodyStart {
						complexity = p.computeComplexity(fnBodyStart, fnBodyEnd)
					}
					p.res.Complexity += complexity
					endTok := p.tokens[stmtEnd-1]
					id := scopedID(ir.KindFunction, parent, "default")
					p.addSymbol(ir.Symbol{
						ID:         id,
						Name:       "default",
						Kind:       ir.KindFunction,
						Visibility: ir.VisibilityPublic,
						Parent:     parent,
						Exported:   true,
						Location:   ir.Location{StartLine: tok.line, StartColumn: tok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
						Complexity: complexity,
					})
					p.addExport("default", id, tok.line, tok.col, endTok.endLine, endTok.endCol)
					i = stmtEnd
					continue
				}
			}
		}

		if i >= end {
			break
		}
		tok = p.tokens[i]

		// `import ...`
		if tok.kind == tokIdent && tok.value == "import" {
			next, err := p.parseImport(i, end)
			if err != nil {
				return err
			}
			i = next
			continue
		}

		// `declare` modifier in TypeScript
		if p.isTS && tok.kind == tokIdent && tok.value == "declare" {
			i++
			if i >= end {
				break
			}
			tok = p.tokens[i]
		}

		// `async function ...`
		if tok.kind == tokIdent && tok.value == "async" && i+1 < end && p.tokens[i+1].kind == tokIdent && p.tokens[i+1].value == "function" {
			next, err := p.parseFunction(i, i+1, end, parent, exported)
			if err != nil {
				return err
			}
			i = next
			continue
		}

		// `function ...`
		if tok.kind == tokIdent && tok.value == "function" {
			next, err := p.parseFunction(i, i, end, parent, exported)
			if err != nil {
				return err
			}
			i = next
			continue
		}

		// `abstract class ...` or `class ...`
		if tok.kind == tokIdent && tok.value == "abstract" && i+1 < end && p.tokens[i+1].kind == tokIdent && p.tokens[i+1].value == "class" {
			next, err := p.parseClass(i, i+1, end, parent, exported)
			if err != nil {
				return err
			}
			i = next
			continue
		}
		if tok.kind == tokIdent && tok.value == "class" {
			next, err := p.parseClass(i, i, end, parent, exported)
			if err != nil {
				return err
			}
			i = next
			continue
		}

		// TypeScript-only constructs: interface, type alias, enum, namespace.
		if p.isTS && tok.kind == tokIdent {
			switch tok.value {
			case "interface":
				next, err := p.parseTSNamedBlock(i, end, ir.KindInterface, parent, exported)
				if err != nil {
					return err
				}
				i = next
				continue
			case "enum":
				next, err := p.parseTSNamedBlock(i, end, ir.KindEnum, parent, exported)
				if err != nil {
					return err
				}
				i = next
				continue
			case "const":
				if i+1 < end && p.tokens[i+1].kind == tokIdent && p.tokens[i+1].value == "enum" {
					next, err := p.parseTSNamedBlock(i+1, end, ir.KindEnum, parent, exported)
					if err != nil {
						return err
					}
					i = next
					continue
				}
			case "namespace":
				next, err := p.parseTSNamespace(i, end, parent, exported)
				if err != nil {
					return err
				}
				i = next
				continue
			case "module":
				if i+2 < end && (p.tokens[i+1].kind == tokIdent || p.tokens[i+1].kind == tokString) && p.tokens[i+2].kind == tokPunct && p.tokens[i+2].value == "{" {
					next, err := p.parseTSNamespace(i, end, parent, exported)
					if err != nil {
						return err
					}
					i = next
					continue
				}
			case "type":
				if i+1 < end && p.tokens[i+1].kind == tokIdent {
					nameTok := p.tokens[i+1]
					// Avoid confusing variable named `type` with a type alias.
					j := i + 2
					if j < end && p.tokens[j].kind == tokPunct && p.tokens[j].value == "<" {
						if closeG := p.matchBlock(j, end); closeG >= 0 {
							j = closeG + 1
						}
					}
					if j < end && p.tokens[j].kind == tokPunct && p.tokens[j].value == "=" {
						stmtEnd := p.findStatementEnd(j+1, end)
						endTok := p.tokens[stmtEnd-1]
						id := scopedID(ir.KindTypeAlias, parent, nameTok.value)
						vis := visibilityFor(nameTok.value, exported)
						p.addSymbol(ir.Symbol{
							ID:         id,
							Name:       nameTok.value,
							Kind:       ir.KindTypeAlias,
							Visibility: vis,
							Parent:     parent,
							Exported:   exported,
							Location:   ir.Location{StartLine: tok.line, StartColumn: tok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
						})
						if exported {
							p.addExport(nameTok.value, id, tok.line, tok.col, endTok.endLine, endTok.endCol)
						}
						i = stmtEnd
						continue
					}
				}
			}
		}

		// Variable / constant declarations (including arrow functions & CommonJS require).
		if tok.kind == tokIdent && (tok.value == "const" || tok.value == "let" || tok.value == "var") {
			next, err := p.parseVariableDecl(i, end, parent, exported)
			if err != nil {
				return err
			}
			i = next
			continue
		}

		// CommonJS standalone `require('...')` or `module.exports = ...`
		if tok.kind == tokIdent && tok.value == "require" && i+2 < end && p.tokens[i+1].kind == tokPunct && p.tokens[i+1].value == "(" && p.tokens[i+2].kind == tokString {
			p.addImport(p.tokens[i+2].value, "", tok.line, tok.col, p.tokens[i+2].endLine, p.tokens[i+2].endCol)
			if closeIdx := p.matchBlock(i+1, end); closeIdx >= 0 {
				i = closeIdx + 1
				continue
			}
		}

		if tok.kind == tokIdent && (tok.value == "module" || tok.value == "exports") {
			if tok.value == "module" && i+2 < end && p.tokens[i+1].kind == tokPunct && p.tokens[i+1].value == "." && p.tokens[i+2].kind == tokIdent && p.tokens[i+2].value == "exports" {
				p.addExport("default", "export:default", tok.line, tok.col, p.tokens[i+2].endLine, p.tokens[i+2].endCol)
			} else if tok.value == "exports" && i+2 < end && p.tokens[i+1].kind == tokPunct && p.tokens[i+1].value == "." && p.tokens[i+2].kind == tokIdent {
				nameTok := p.tokens[i+2]
				p.addExport(nameTok.value, "export:"+nameTok.value, tok.line, tok.col, nameTok.endLine, nameTok.endCol)
			}
		}

		// Skip non-declaration blocks at top level (e.g., if/try/for bodies)
		// so block-scoped variables are not falsely promoted to module-level symbols.
		if tok.kind == tokPunct && tok.value == "{" {
			if closeIdx := p.matchBlock(i, end); closeIdx >= 0 {
				i = closeIdx + 1
				continue
			}
		}

		// Record `export default <expr>` when not handled by function/class/declaration rules.
		if isDefaultExport && (tok.kind == tokIdent || tok.kind == tokPunct) {
			stmtEnd := p.findStatementEnd(i, end)
			endTok := p.tokens[stmtEnd-1]
			symID := "export:default"
			if tok.kind == tokIdent {
				if localID := p.findLocalSymbolID(parent, tok.value); localID != "" {
					symID = localID
				}
			}
			p.addExport("default", symID, tok.line, tok.col, endTok.endLine, endTok.endCol)
			i = stmtEnd
			continue
		}

		i++
	}
	return nil
}

func (p *parser) parseImport(start, end int) (int, error) {
	tok := p.tokens[start]
	i := start + 1
	// Dynamic `import(...)` call.
	if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == "(" {
		if i+1 < end && p.tokens[i+1].kind == tokString {
			srcTok := p.tokens[i+1]
			p.addImport(srcTok.value, "", tok.line, tok.col, srcTok.endLine, srcTok.endCol)
		}
		if closeIdx := p.matchBlock(i, end); closeIdx >= 0 {
			return closeIdx + 1, nil
		}
		return i + 1, nil
	}

	alias := ""
	var names []string
	// Side-effect import: `import 'mod'`
	if i < end && p.tokens[i].kind == tokString {
		srcTok := p.tokens[i]
		p.addImport(srcTok.value, "", tok.line, tok.col, srcTok.endLine, srcTok.endCol)
		return i + 1, nil
	}

	// Scan until `from 'source'` or statement end.
	inBraces := false
	for i < end {
		cur := p.tokens[i]
		if cur.kind == tokPunct && cur.value == ";" {
			return i + 1, nil
		}
		if cur.kind == tokPunct && cur.value == "{" {
			inBraces = true
			i++
			continue
		}
		if cur.kind == tokPunct && cur.value == "}" {
			inBraces = false
			i++
			continue
		}
		if cur.kind == tokIdent && cur.value == "as" && i+1 < end && p.tokens[i+1].kind == tokIdent {
			alias = p.tokens[i+1].value
			i += 2
			continue
		}
		if inBraces && cur.kind == tokIdent && cur.value != "type" && cur.value != "as" {
			names = append(names, cur.value)
			i++
			continue
		}
		if cur.kind == tokIdent && cur.value == "from" && i+1 < end && p.tokens[i+1].kind == tokString {
			srcTok := p.tokens[i+1]
			p.addImportWithNames(srcTok.value, alias, names, tok.line, tok.col, srcTok.endLine, srcTok.endCol)
			return i + 2, nil
		}
		// New line starting a different declaration keyword without `from`.
		if cur.line > tok.line && cur.kind == tokIdent && (cur.value == "import" || cur.value == "export" || cur.value == "function" || cur.value == "class" || cur.value == "const" || cur.value == "let" || cur.value == "var") {
			return i, nil
		}
		i++
	}
	return i, nil
}

func (p *parser) parseFunction(startTokIdx, fnTokIdx, end int, parent string, exported bool) (int, error) {
	startTok := p.tokens[startTokIdx]
	i := fnTokIdx + 1
	// Skip generator `*`.
	if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == "*" {
		i++
	}

	name := "default"
	if i < end && p.tokens[i].kind == tokIdent {
		name = p.tokens[i].value
		i++
	} else if !exported {
		// Anonymous non-exported function expression; skip cleanly.
		if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == "<" {
			if cg := p.matchBlock(i, end); cg >= 0 {
				i = cg + 1
			}
		}
		if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == "(" {
			if cp := p.matchBlock(i, end); cp >= 0 {
				i = cp + 1
			}
		}
		return i, nil
	}

	// Skip TS generics `<T>`.
	if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == "<" {
		if cg := p.matchBlock(i, end); cg >= 0 {
			i = cg + 1
		}
	}

	if i >= end || p.tokens[i].kind != tokPunct || p.tokens[i].value != "(" {
		return 0, fmt.Errorf("expected '(' in function %q declaration at %d:%d", name, startTok.line, startTok.col)
	}
	closeParen := p.matchBlock(i, end)
	if closeParen < 0 {
		return 0, fmt.Errorf("unclosed parameter list for function %q at %d:%d", name, startTok.line, startTok.col)
	}
	i = closeParen + 1

	// Skip TS return type annotation (including object return types like `: { a: string }`)
	// until the real function body `{` or `;`.
	bodyStart, afterSig := p.findFunctionBodyStart(i, end, p.tokens[closeParen].endLine)
	i = afterSig

	endTok := p.tokens[closeParen]
	nextIdx := i
	complexity := 1
	if bodyStart >= 0 {
		bodyEnd := p.matchBlock(bodyStart, end)
		if bodyEnd < 0 {
			return 0, fmt.Errorf("unclosed body for function %q at %d:%d", name, startTok.line, startTok.col)
		}
		endTok = p.tokens[bodyEnd]
		complexity = p.computeComplexity(bodyStart+1, bodyEnd)
		nextIdx = bodyEnd + 1
	} else if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == ";" {
		endTok = p.tokens[i]
		nextIdx = i + 1
	}

	id := scopedID(ir.KindFunction, parent, name)
	vis := visibilityFor(name, exported)
	p.addSymbol(ir.Symbol{
		ID:         id,
		Name:       name,
		Kind:       ir.KindFunction,
		Visibility: vis,
		Parent:     parent,
		Exported:   exported,
		Location:   ir.Location{StartLine: startTok.line, StartColumn: startTok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
		Complexity: complexity,
	})
	p.res.Complexity += complexity
	if exported {
		p.addExport(name, id, startTok.line, startTok.col, endTok.endLine, endTok.endCol)
	}
	if bodyStart >= 0 && nextIdx-1 > bodyStart+1 {
		p.extractNestedFunctions(bodyStart+1, nextIdx-1, name)
	}
	return nextIdx, nil
}

func (p *parser) parseClass(startTokIdx, classTokIdx, end int, parent string, exported bool) (int, error) {
	startTok := p.tokens[startTokIdx]
	i := classTokIdx + 1
	name := "default"
	if i < end && p.tokens[i].kind == tokIdent {
		name = p.tokens[i].value
		i++
	}

	// Skip generic parameters `<T extends { id: string }>` before scanning for class body `{`.
	if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == "<" {
		if cg := p.matchBlock(i, end); cg >= 0 {
			i = cg + 1
		}
	}

	// Scan to class opening `{`.
	bodyStart := -1
	for i < end {
		if p.tokens[i].kind == tokPunct && p.tokens[i].value == "<" {
			if cg := p.matchBlock(i, end); cg >= 0 {
				i = cg + 1
				continue
			}
		}
		if p.tokens[i].kind == tokPunct && p.tokens[i].value == "{" {
			bodyStart = i
			break
		}
		if p.tokens[i].kind == tokPunct && p.tokens[i].value == ";" {
			break
		}
		i++
	}
	if bodyStart < 0 {
		return 0, fmt.Errorf("expected '{' for class %q at %d:%d", name, startTok.line, startTok.col)
	}

	bodyEnd := p.matchBlock(bodyStart, end)
	if bodyEnd < 0 {
		return 0, fmt.Errorf("unclosed body for class %q at %d:%d", name, startTok.line, startTok.col)
	}
	endTok := p.tokens[bodyEnd]

	id := scopedID(ir.KindClass, parent, name)
	vis := visibilityFor(name, exported)
	p.addSymbol(ir.Symbol{
		ID:         id,
		Name:       name,
		Kind:       ir.KindClass,
		Visibility: vis,
		Parent:     parent,
		Exported:   exported,
		Location:   ir.Location{StartLine: startTok.line, StartColumn: startTok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
	})
	if exported {
		p.addExport(name, id, startTok.line, startTok.col, endTok.endLine, endTok.endCol)
	}

	// Extract methods inside class body.
	p.parseClassMembers(bodyStart+1, bodyEnd, name)
	return bodyEnd + 1, nil
}

func (p *parser) parseClassMembers(start, end int, className string) {
	i := start
	for i < end {
		if err := p.checkCtx(); err != nil {
			return
		}
		tok := p.tokens[i]
		if tok.kind == tokPunct && tok.value == ";" {
			i++
			continue
		}
		// Skip decorators inside classes.
		if tok.kind == tokPunct && tok.value == "@" {
			i++
			if i < end && p.tokens[i].kind == tokIdent {
				i++
				if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == "(" {
					if cp := p.matchBlock(i, end); cp >= 0 {
						i = cp + 1
					}
				}
			}
			continue
		}

		vis := ir.VisibilityPublic
		startTok := tok
		j := i
		for j < end && p.tokens[j].kind == tokIdent {
			switch p.tokens[j].value {
			case "public":
				vis = ir.VisibilityPublic
				j++
			case "private":
				vis = ir.VisibilityPrivate
				j++
			case "protected":
				vis = ir.VisibilityProtected
				j++
			case "static", "async", "abstract", "override", "readonly", "get", "set", "declare":
				j++
			default:
				goto afterMods
			}
		}
	afterMods:
		if j >= end {
			break
		}
		if p.tokens[j].kind == tokPunct && p.tokens[j].value == "*" {
			j++
		}
		if j < end && p.tokens[j].kind == tokIdent {
			nameTok := p.tokens[j]
			if strings.HasPrefix(nameTok.value, "#") {
				vis = ir.VisibilityPrivate
			}
			k := j + 1
			// Skip optional TS `?` or generics `<T>`.
			if p.isTS && k < end && p.tokens[k].kind == tokPunct && p.tokens[k].value == "?" {
				k++
			}
			if k < end && p.tokens[k].kind == tokPunct && p.tokens[k].value == "<" {
				if cg := p.matchBlock(k, end); cg >= 0 {
					k = cg + 1
				}
			}
			// Method declaration: `name(...) [: ReturnType] { ... }` (or abstract method ending with `;`).
			if k < end && p.tokens[k].kind == tokPunct && p.tokens[k].value == "(" {
				cp := p.matchBlock(k, end)
				if cp >= 0 {
					bodyStart, m := p.findFunctionBodyStart(cp+1, end, p.tokens[cp].endLine)
					endTok := p.tokens[cp]
					complexity := 1
					nextIdx := m
					if bodyStart >= 0 {
						if bodyEnd := p.matchBlock(bodyStart, end); bodyEnd >= 0 {
							endTok = p.tokens[bodyEnd]
							complexity = p.computeComplexity(bodyStart+1, bodyEnd)
							nextIdx = bodyEnd + 1
						}
					} else if m < end && p.tokens[m].kind == tokPunct && p.tokens[m].value == ";" {
						endTok = p.tokens[m]
						nextIdx = m + 1
					}

					id := fmt.Sprintf("method:%s.%s", className, nameTok.value)
					p.addSymbol(ir.Symbol{
						ID:         id,
						Name:       nameTok.value,
						Kind:       ir.KindMethod,
						Visibility: vis,
						Parent:     className,
						Exported:   vis == ir.VisibilityPublic && !strings.HasPrefix(nameTok.value, "_"),
						Location:   ir.Location{StartLine: startTok.line, StartColumn: startTok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
						Complexity: complexity,
					})
					p.res.Complexity += complexity
					i = nextIdx
					continue
				}
			}
			// Arrow-function / function-expression class field: `handler = async (x) => { ... }`
			eqIdx := -1
			for m := k; m < end; m++ {
				if p.tokens[m].kind == tokPunct && p.tokens[m].value == "=" {
					eqIdx = m
					break
				}
				if p.tokens[m].kind == tokPunct && (p.tokens[m].value == ";" || p.tokens[m].value == "{" || p.tokens[m].value == "(") {
					break
				}
			}
			if eqIdx >= 0 && eqIdx+1 < end {
				stmtEnd := p.findStatementEnd(eqIdx+1, end)
				if fnBodyStart, fnBodyEnd, isFn := p.detectFunctionExpr(eqIdx+1, stmtEnd); isFn {
					complexity := 1
					if fnBodyStart >= 0 && fnBodyEnd > fnBodyStart {
						complexity = p.computeComplexity(fnBodyStart, fnBodyEnd)
					}
					endTok := p.tokens[stmtEnd-1]
					id := fmt.Sprintf("method:%s.%s", className, nameTok.value)
					p.addSymbol(ir.Symbol{
						ID:         id,
						Name:       nameTok.value,
						Kind:       ir.KindMethod,
						Visibility: vis,
						Parent:     className,
						Exported:   vis == ir.VisibilityPublic && !strings.HasPrefix(nameTok.value, "_"),
						Location:   ir.Location{StartLine: startTok.line, StartColumn: startTok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
						Complexity: complexity,
					})
					p.res.Complexity += complexity
					i = stmtEnd
					continue
				}
			}
		}

		// Skip balanced blocks to avoid misinterpreting inner statements as methods.
		if tok.kind == tokPunct && (tok.value == "{" || tok.value == "(" || tok.value == "[") {
			if closeIdx := p.matchBlock(i, end); closeIdx >= 0 {
				i = closeIdx + 1
				continue
			}
		}
		i++
	}
}

func (p *parser) parseTSNamedBlock(start, end int, kind ir.SymbolKind, parent string, exported bool) (int, error) {
	tok := p.tokens[start]
	if start+1 >= end || p.tokens[start+1].kind != tokIdent {
		return start + 1, nil
	}
	nameTok := p.tokens[start+1]
	i := start + 2
	// Skip generic parameters `<T extends { id: string }>` before scanning for body `{`.
	if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == "<" {
		if cg := p.matchBlock(i, end); cg >= 0 {
			i = cg + 1
		}
	}
	bodyStart := -1
	for i < end {
		if p.tokens[i].kind == tokPunct && p.tokens[i].value == "<" {
			if cg := p.matchBlock(i, end); cg >= 0 {
				i = cg + 1
				continue
			}
		}
		if p.tokens[i].kind == tokPunct && p.tokens[i].value == "{" {
			bodyStart = i
			break
		}
		if p.tokens[i].kind == tokPunct && p.tokens[i].value == ";" {
			break
		}
		i++
	}
	if bodyStart < 0 {
		return 0, fmt.Errorf("expected '{' for %s %q at %d:%d", kind, nameTok.value, tok.line, tok.col)
	}
	bodyEnd := p.matchBlock(bodyStart, end)
	if bodyEnd < 0 {
		return 0, fmt.Errorf("unclosed body for %s %q at %d:%d", kind, nameTok.value, tok.line, tok.col)
	}
	endTok := p.tokens[bodyEnd]
	id := scopedID(kind, parent, nameTok.value)
	vis := visibilityFor(nameTok.value, exported)
	p.addSymbol(ir.Symbol{
		ID:         id,
		Name:       nameTok.value,
		Kind:       kind,
		Visibility: vis,
		Parent:     parent,
		Exported:   exported,
		Location:   ir.Location{StartLine: tok.line, StartColumn: tok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
	})
	if exported {
		p.addExport(nameTok.value, id, tok.line, tok.col, endTok.endLine, endTok.endCol)
	}
	return bodyEnd + 1, nil
}

func (p *parser) parseTSNamespace(start, end int, parent string, exported bool) (int, error) {
	tok := p.tokens[start]
	if start+1 >= end || p.tokens[start+1].kind != tokIdent {
		return start + 1, nil
	}
	nameTok := p.tokens[start+1]
	i := start + 2
	bodyStart := -1
	for i < end {
		if p.tokens[i].kind == tokPunct && p.tokens[i].value == "{" {
			bodyStart = i
			break
		}
		i++
	}
	if bodyStart < 0 {
		return 0, fmt.Errorf("expected '{' for namespace %q at %d:%d", nameTok.value, tok.line, tok.col)
	}
	bodyEnd := p.matchBlock(bodyStart, end)
	if bodyEnd < 0 {
		return 0, fmt.Errorf("unclosed body for namespace %q at %d:%d", nameTok.value, tok.line, tok.col)
	}
	endTok := p.tokens[bodyEnd]
	id := scopedID(ir.KindNamespace, parent, nameTok.value)
	vis := visibilityFor(nameTok.value, exported)
	p.addSymbol(ir.Symbol{
		ID:         id,
		Name:       nameTok.value,
		Kind:       ir.KindNamespace,
		Visibility: vis,
		Parent:     parent,
		Exported:   exported,
		Location:   ir.Location{StartLine: tok.line, StartColumn: tok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
	})
	if exported {
		p.addExport(nameTok.value, id, tok.line, tok.col, endTok.endLine, endTok.endCol)
	}

	if err := p.parseTopLevel(bodyStart+1, bodyEnd, nameTok.value, false); err != nil {
		return 0, err
	}
	return bodyEnd + 1, nil
}

func (p *parser) parseVariableDecl(start, end int, parent string, exported bool) (int, error) {
	kwTok := p.tokens[start]
	kind := ir.KindVariable
	if kwTok.value == "const" {
		kind = ir.KindConstant
	}

	i := start + 1
	stmtEnd := p.findStatementEnd(i, end)

	// Handle simple `const name [: type] = expr` declarations (also detect destructuring `require(...)`).
	if i >= stmtEnd {
		return stmtEnd, nil
	}

	// Scan for any `require('...')` in the initializer.
	for j := i; j+2 < stmtEnd; j++ {
		if p.tokens[j].kind == tokIdent && p.tokens[j].value == "require" &&
			p.tokens[j+1].kind == tokPunct && p.tokens[j+1].value == "(" &&
			p.tokens[j+2].kind == tokString {
			srcTok := p.tokens[j+2]
			p.addImport(srcTok.value, "", p.tokens[j].line, p.tokens[j].col, srcTok.endLine, srcTok.endCol)
		}
	}

	// Support comma-separated declarations: `const a = 1, b = () => {};`
	declStart := i
	for declStart < stmtEnd {
		if p.tokens[declStart].kind != tokIdent {
			break
		}
		nameTok := p.tokens[declStart]
		j := declStart + 1
		eqIdx := -1
		nextComma := -1
		for j < stmtEnd {
			tok := p.tokens[j]
			if tok.kind == tokPunct && tok.value == "=" && eqIdx < 0 {
				eqIdx = j
				j++
				continue
			}
			if tok.kind == tokPunct && (tok.value == "{" || tok.value == "(" || tok.value == "[") {
				if closeIdx := p.matchBlock(j, stmtEnd); closeIdx >= 0 {
					j = closeIdx + 1
					continue
				}
			}
			if tok.kind == tokPunct && tok.value == "," {
				nextComma = j
				break
			}
			j++
		}
		declEnd := stmtEnd
		if nextComma >= 0 {
			declEnd = nextComma
		}
		endTok := p.tokens[declEnd-1]
		symKind := kind
		complexity := 0
		var fnBodyStart, fnBodyEnd int
		var isFn bool

		if eqIdx >= 0 && eqIdx+1 < declEnd {
			rhs := eqIdx + 1
			if fnBodyStart, fnBodyEnd, isFn = p.detectFunctionExpr(rhs, declEnd); isFn {
				symKind = ir.KindFunction
				if fnBodyStart >= 0 && fnBodyEnd > fnBodyStart {
					complexity = p.computeComplexity(fnBodyStart, fnBodyEnd)
				} else {
					complexity = 1
				}
				p.res.Complexity += complexity
			}
		}

		id := scopedID(symKind, parent, nameTok.value)
		vis := visibilityFor(nameTok.value, exported)
		p.addSymbol(ir.Symbol{
			ID:         id,
			Name:       nameTok.value,
			Kind:       symKind,
			Visibility: vis,
			Parent:     parent,
			Exported:   exported,
			Location:   ir.Location{StartLine: kwTok.line, StartColumn: kwTok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
			Complexity: complexity,
		})
		if exported {
			p.addExport(nameTok.value, id, kwTok.line, kwTok.col, endTok.endLine, endTok.endCol)
		}
		if isFn && fnBodyStart >= 0 && fnBodyEnd > fnBodyStart {
			p.extractNestedFunctions(fnBodyStart, fnBodyEnd, nameTok.value)
		}

		if nextComma < 0 {
			break
		}
		declStart = nextComma + 1
	}
	return stmtEnd, nil
}

func (p *parser) detectFunctionExpr(rhs, stmtEnd int) (bodyStart, bodyEnd int, ok bool) {
	i := rhs
	if i < stmtEnd && p.tokens[i].kind == tokIdent && p.tokens[i].value == "async" {
		i++
	}
	if i >= stmtEnd {
		return -1, -1, false
	}

	// `function(...) { ... }`
	if p.tokens[i].kind == tokIdent && p.tokens[i].value == "function" {
		j := i + 1
		if j < stmtEnd && p.tokens[j].kind == tokPunct && p.tokens[j].value == "*" {
			j++
		}
		if j < stmtEnd && p.tokens[j].kind == tokIdent {
			j++
		}
		if j < stmtEnd && p.tokens[j].kind == tokPunct && p.tokens[j].value == "<" {
			if cg := p.matchBlock(j, stmtEnd); cg >= 0 {
				j = cg + 1
			}
		}
		if j < stmtEnd && p.tokens[j].kind == tokPunct && p.tokens[j].value == "(" {
			if cp := p.matchBlock(j, stmtEnd); cp >= 0 {
				for k := cp + 1; k < stmtEnd; k++ {
					if p.tokens[k].kind == tokPunct && p.tokens[k].value == "{" {
						if cb := p.matchBlock(k, stmtEnd); cb >= 0 {
							return k + 1, cb, true
						}
					}
				}
				return -1, -1, true
			}
		}
		return -1, -1, false
	}

	// Single-identifier arrow: `x => ...`
	if p.tokens[i].kind == tokIdent && i+1 < stmtEnd && p.tokens[i+1].kind == tokPunct && p.tokens[i+1].value == "=>" {
		return p.arrowBodyRange(i+2, stmtEnd)
	}

	// Parenthesized arrow: `[<T>](...) [: Type] => ...`
	if p.tokens[i].kind == tokPunct && p.tokens[i].value == "<" {
		if cg := p.matchBlock(i, stmtEnd); cg >= 0 {
			i = cg + 1
		}
	}
	if i < stmtEnd && p.tokens[i].kind == tokPunct && p.tokens[i].value == "(" {
		cp := p.matchBlock(i, stmtEnd)
		if cp >= 0 {
			for k := cp + 1; k < stmtEnd; k++ {
				if p.tokens[k].kind == tokPunct && p.tokens[k].value == "=>" {
					return p.arrowBodyRange(k+1, stmtEnd)
				}
				// Stop scanning early on assignment or statement terminator.
				if p.tokens[k].kind == tokPunct && (p.tokens[k].value == ";" || p.tokens[k].value == "=") {
					break
				}
			}
		}
	}

	return -1, -1, false
}

func (p *parser) arrowBodyRange(start, stmtEnd int) (int, int, bool) {
	if start < stmtEnd && p.tokens[start].kind == tokPunct && p.tokens[start].value == "{" {
		if cb := p.matchBlock(start, stmtEnd); cb >= 0 {
			return start + 1, cb, true
		}
	}
	return start, stmtEnd, true
}

func (p *parser) findStatementEnd(start, end int) int {
	depth := 0
	for i := start; i < end; i++ {
		tok := p.tokens[i]
		if tok.kind == tokPunct {
			switch tok.value {
			case "{", "(", "[":
				depth++
			case "}", ")", "]":
				depth--
				if depth == 0 && tok.value == "}" {
					// Keep trailing semicolon if present.
					if i+1 < end && p.tokens[i+1].kind == tokPunct && p.tokens[i+1].value == ";" {
						return i + 2
					}
					return i + 1
				}
			case ";":
				if depth == 0 {
					return i + 1
				}
			}
		} else if depth == 0 && i > start && tok.line > p.tokens[i-1].endLine {
			prev := p.tokens[i-1]
			if prev.kind == tokPunct && (prev.value == "=" || prev.value == "," || prev.value == "=>" || prev.value == ":" || prev.value == "&&" || prev.value == "||" || prev.value == "+" || prev.value == "|" || prev.value == "&") {
				continue
			}
			if tok.kind == tokIdent && isDeclStart(tok.value) {
				return i
			}
		}
	}
	return end
}

func (p *parser) computeComplexity(start, end int) int {
	complexity := 1
	for i := start; i < end; i++ {
		tok := p.tokens[i]
		if tok.kind == tokIdent {
			switch tok.value {
			case "if", "for", "while", "case", "catch":
				complexity++
			}
		} else if tok.kind == tokPunct {
			switch tok.value {
			case "&&", "||", "??":
				complexity++
			case "?":
				// Ignore TypeScript optional parameter/property syntax `x?: Type`.
				if i+1 < end && p.tokens[i+1].kind == tokPunct && p.tokens[i+1].value == ":" {
					continue
				}
				complexity++
			}
		}
	}
	return complexity
}

// findFunctionBodyStart skips an optional TypeScript return type annotation
// (including object types like `: { name: string }`) and returns the index of
// the opening `{` of the body (or -1 if none, e.g. abstract/overload signatures).
func (p *parser) findFunctionBodyStart(start, end, sigEndLine int) (int, int) {
	i := start
	inReturnType := false
	if i < end && p.tokens[i].kind == tokPunct && p.tokens[i].value == ":" {
		inReturnType = true
		i++
	}
	for i < end {
		tok := p.tokens[i]
		if tok.kind == tokPunct && tok.value == ";" {
			return -1, i
		}
		if tok.kind == tokPunct && tok.value == "{" {
			if inReturnType {
				// If a matching `{` follows the type block, this `{` was an object return type.
				if closeIdx := p.matchBlock(i, end); closeIdx >= 0 {
					after := closeIdx + 1
					if after < end && p.tokens[after].kind == tokPunct &&
						(p.tokens[after].value == "{" || p.tokens[after].value == ";" || p.tokens[after].value == "|" || p.tokens[after].value == "&" || p.tokens[after].value == "[") {
						i = after
						continue
					}
				}
			}
			return i, i
		}
		if inReturnType && tok.kind == tokPunct && (tok.value == "(" || tok.value == "[" || tok.value == "<") {
			if closeIdx := p.matchBlock(i, end); closeIdx >= 0 {
				i = closeIdx + 1
				continue
			}
		}
		if tok.line > sigEndLine && tok.kind == tokIdent && isDeclStart(tok.value) {
			return -1, i
		}
		i++
	}
	return -1, i
}

// extractNestedFunctions records named function declarations and arrow/function-expr
// variable assignments nested inside a function body without double-counting file complexity.
func (p *parser) extractNestedFunctions(start, end int, parent string) {
	i := start
	for i < end {
		if err := p.checkCtx(); err != nil {
			return
		}
		tok := p.tokens[i]
		// Named nested function declaration: `[async] function name(...) { ... }`
		fnIdx := -1
		if tok.kind == tokIdent && tok.value == "async" && i+1 < end && p.tokens[i+1].kind == tokIdent && p.tokens[i+1].value == "function" {
			fnIdx = i + 1
		} else if tok.kind == tokIdent && tok.value == "function" {
			fnIdx = i
		}
		if fnIdx >= 0 {
			j := fnIdx + 1
			if j < end && p.tokens[j].kind == tokPunct && p.tokens[j].value == "*" {
				j++
			}
			if j < end && p.tokens[j].kind == tokIdent {
				nameTok := p.tokens[j]
				j++
				if j < end && p.tokens[j].kind == tokPunct && p.tokens[j].value == "<" {
					if cg := p.matchBlock(j, end); cg >= 0 {
						j = cg + 1
					}
				}
				if j < end && p.tokens[j].kind == tokPunct && p.tokens[j].value == "(" {
					if cp := p.matchBlock(j, end); cp >= 0 {
						bodyStart, _ := p.findFunctionBodyStart(cp+1, end, p.tokens[cp].endLine)
						if bodyStart >= 0 {
							if bodyEnd := p.matchBlock(bodyStart, end); bodyEnd >= 0 {
								id := scopedID(ir.KindFunction, parent, nameTok.value)
								p.addSymbol(ir.Symbol{
									ID:         id,
									Name:       nameTok.value,
									Kind:       ir.KindFunction,
									Visibility: ir.VisibilityPrivate,
									Parent:     parent,
									Location:   ir.Location{StartLine: tok.line, StartColumn: tok.col, EndLine: p.tokens[bodyEnd].endLine, EndColumn: p.tokens[bodyEnd].endCol},
									Complexity: p.computeComplexity(bodyStart+1, bodyEnd),
								})
								p.extractNestedFunctions(bodyStart+1, bodyEnd, nameTok.value)
								i = bodyEnd + 1
								continue
							}
						}
					}
				}
			}
		}
		// Nested arrow/function expression: `const helper = (...) => { ... }`
		if tok.kind == tokIdent && (tok.value == "const" || tok.value == "let" || tok.value == "var") && i+2 < end && p.tokens[i+1].kind == tokIdent {
			nameTok := p.tokens[i+1]
			stmtEnd := p.findStatementEnd(i+1, end)
			eqIdx := -1
			for j := i + 2; j < stmtEnd; j++ {
				if p.tokens[j].kind == tokPunct && p.tokens[j].value == "=" {
					eqIdx = j
					break
				}
				if p.tokens[j].kind == tokPunct && (p.tokens[j].value == "{" || p.tokens[j].value == "(" || p.tokens[j].value == "[") {
					if closeIdx := p.matchBlock(j, stmtEnd); closeIdx >= 0 {
						j = closeIdx
					}
				}
			}
			if eqIdx >= 0 && eqIdx+1 < stmtEnd {
				if bStart, bEnd, isFn := p.detectFunctionExpr(eqIdx+1, stmtEnd); isFn {
					comp := 1
					if bStart >= 0 && bEnd > bStart {
						comp = p.computeComplexity(bStart, bEnd)
					}
					id := scopedID(ir.KindFunction, parent, nameTok.value)
					endTok := p.tokens[stmtEnd-1]
					p.addSymbol(ir.Symbol{
						ID:         id,
						Name:       nameTok.value,
						Kind:       ir.KindFunction,
						Visibility: ir.VisibilityPrivate,
						Parent:     parent,
						Location:   ir.Location{StartLine: tok.line, StartColumn: tok.col, EndLine: endTok.endLine, EndColumn: endTok.endCol},
						Complexity: comp,
					})
					if bStart >= 0 && bEnd > bStart {
						p.extractNestedFunctions(bStart, bEnd, nameTok.value)
					}
					i = stmtEnd
					continue
				}
			}
		}
		i++
	}
}

func (p *parser) findLocalSymbolID(parent, name string) string {
	for i := len(p.res.Symbols) - 1; i >= 0; i-- {
		s := p.res.Symbols[i]
		if s.Parent == parent && s.Name == name {
			return s.ID
		}
	}
	return ""
}

func (p *parser) addSymbol(s ir.Symbol) {
	p.res.Symbols = append(p.res.Symbols, s)
}

func (p *parser) addImport(source, alias string, sl, sc, el, ec int) {
	p.addImportWithNames(source, alias, nil, sl, sc, el, ec)
}

func (p *parser) addImportWithNames(source, alias string, names []string, sl, sc, el, ec int) {
	kind := ir.ImportKindModule
	if strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../") || strings.HasPrefix(source, "/") {
		kind = ir.ImportKindInternal
	} else if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		kind = ir.ImportKindHttp
	}
	p.res.Imports = append(p.res.Imports, ir.Import{
		Source:   source,
		Alias:    alias,
		Names:    names,
		Kind:     kind,
		Location: ir.Location{StartLine: sl, StartColumn: sc, EndLine: el, EndColumn: ec},
	})
}

func (p *parser) addExport(name, symbolID string, sl, sc, el, ec int) {
	p.res.Exports = append(p.res.Exports, ir.Export{
		Name:     name,
		SymbolID: symbolID,
		Location: ir.Location{StartLine: sl, StartColumn: sc, EndLine: el, EndColumn: ec},
	})
}

func scopedID(kind ir.SymbolKind, parent, name string) string {
	if parent != "" {
		return fmt.Sprintf("%s:%s.%s", kind, parent, name)
	}
	return fmt.Sprintf("%s:%s", kind, name)
}

func visibilityFor(name string, exported bool) ir.Visibility {
	if strings.HasPrefix(name, "#") {
		return ir.VisibilityPrivate
	}
	if exported {
		return ir.VisibilityPublic
	}
	return ir.VisibilityPrivate
}

func isDeclStart(word string) bool {
	switch word {
	case "import", "export", "function", "class", "const", "let", "var", "interface", "type", "enum", "namespace", "abstract", "async", "declare":
		return true
	default:
		return false
	}
}
