// Package golang implements the language.Analyzer adapter for Go using the native Go AST parser.
package golang

import (
	"context"
	"fmt"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
	"github.com/swastik2828/CodeScope/internal/parser"
)

type GoAnalyzer struct {
	parser *parser.GoParser
}

func NewGoAnalyzer() *GoAnalyzer {
	return &GoAnalyzer{
		parser: parser.NewGoParser(),
	}
}

func (g *GoAnalyzer) Definitions() language.LanguageDefinition {
	return language.LanguageDefinition{
		ID:         "go",
		Name:       "Go",
		Extensions: []string{".go"},
		Parser:     language.ParserTypeNative,
		Capabilities: language.Capabilities{
			SyntaxTree:   true,
			Functions:    true,
			Methods:      true,
			Classes:      false,
			Structs:      true,
			Interface:    true,
			Enums:        false,
			TypeAliases:  true,
			Constants:    true,
			Imports:      true,
			Exports:      true,
			Variables:    true,
			Complexity:   true,
			Dependencies: true,
		},
	}
}

func (g *GoAnalyzer) Parse(ctx context.Context, source []byte) (*language.ParsedUnit, error) {
	res, err := g.parser.ParseSource(ctx, "", source)
	if err != nil {
		return nil, err
	}

	return &language.ParsedUnit{
		AST:  res,
		Data: source,
	}, nil
}

func (g *GoAnalyzer) Extract(ctx context.Context, parsed *language.ParsedUnit) (*ir.File, error) {
	if parsed == nil {
		return nil, fmt.Errorf("parsed unit is nil")
	}

	res, ok := parsed.AST.(*parser.GoParseResult)
	if !ok || res == nil {
		return nil, fmt.Errorf("invalid Go parsed unit AST")
	}

	if parsed.Path != "" {
		res.Path = parsed.Path
	}

	return res.ToIR(ctx)
}
