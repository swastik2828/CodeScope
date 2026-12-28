// Package typescript implements the language.Analyzer adapter for TypeScript (.ts, .tsx, .mts, .cts).
package typescript

import (
	"context"
	"fmt"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
	"github.com/swastik2828/CodeScope/internal/language/jsts"
)

type TSAnalyzer struct{}

func NewTSAnalyzer() *TSAnalyzer {
	return &TSAnalyzer{}
}

func (t *TSAnalyzer) Definitions() language.LanguageDefinition {
	return language.LanguageDefinition{
		ID:         "typescript",
		Name:       "TypeScript",
		Extensions: []string{".ts", ".tsx", ".mts", ".cts"},
		Parser:     language.ParserTypeNative,
		Capabilities: language.Capabilities{
			SyntaxTree:      true,
			Functions:       true,
			Methods:         true,
			Classes:         true,
			Structs:         false,
			Interface:       true,
			Enums:           true,
			TypeAliases:     true,
			Constants:       true,
			Imports:         true,
			Exports:         true,
			Variables:       true,
			Complexity:      true,
			Dependencies:    true,
			TypeInformation: true,
		},
	}
}

func (t *TSAnalyzer) Parse(ctx context.Context, source []byte) (*language.ParsedUnit, error) {
	return t.ParseFile(ctx, "", source)
}

func (t *TSAnalyzer) ParseFile(ctx context.Context, path string, source []byte) (*language.ParsedUnit, error) {
	res, err := jsts.Parse(ctx, path, source, true)
	if err != nil {
		return nil, err
	}
	return &language.ParsedUnit{
		Path: path,
		AST:  res,
		Data: source,
	}, nil
}

func (t *TSAnalyzer) Extract(ctx context.Context, parsed *language.ParsedUnit) (*ir.File, error) {
	if parsed == nil {
		return nil, fmt.Errorf("parsed unit is nil")
	}
	res, ok := parsed.AST.(*jsts.ParseResult)
	if !ok || res == nil {
		return nil, fmt.Errorf("invalid TypeScript parsed unit AST")
	}
	if parsed.Path != "" {
		res.Path = parsed.Path
	}
	return res.ToIR(ctx)
}
