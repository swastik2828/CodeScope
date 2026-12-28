// Package javascript implements the language.Analyzer adapter for JavaScript (.js, .jsx, .mjs, .cjs).
package javascript

import (
	"context"
	"fmt"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
	"github.com/swastik2828/CodeScope/internal/language/jsts"
)

type JSAnalyzer struct{}

func NewJSAnalyzer() *JSAnalyzer {
	return &JSAnalyzer{}
}

func (j *JSAnalyzer) Definitions() language.LanguageDefinition {
	return language.LanguageDefinition{
		ID:         "javascript",
		Name:       "JavaScript",
		Extensions: []string{".js", ".jsx", ".mjs", ".cjs"},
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

func (j *JSAnalyzer) Parse(ctx context.Context, source []byte) (*language.ParsedUnit, error) {
	return j.ParseFile(ctx, "", source)
}

func (j *JSAnalyzer) ParseFile(ctx context.Context, path string, source []byte) (*language.ParsedUnit, error) {
	res, err := jsts.Parse(ctx, path, source, false)
	if err != nil {
		return nil, err
	}
	return &language.ParsedUnit{
		Path: path,
		AST:  res,
		Data: source,
	}, nil
}

func (j *JSAnalyzer) Extract(ctx context.Context, parsed *language.ParsedUnit) (*ir.File, error) {
	if parsed == nil {
		return nil, fmt.Errorf("parsed unit is nil")
	}
	res, ok := parsed.AST.(*jsts.ParseResult)
	if !ok || res == nil {
		return nil, fmt.Errorf("invalid JavaScript parsed unit AST")
	}
	if parsed.Path != "" {
		res.Path = parsed.Path
	}
	return res.ToIR(ctx)
}
