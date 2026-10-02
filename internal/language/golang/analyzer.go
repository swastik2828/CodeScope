// this file implements the Analyzer interface for Go
package golang

import (
	"context"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
)

type GoAnalyzer struct{}

func NewGoAnalyzer() *GoAnalyzer {
	return &GoAnalyzer{}
}

func (g *GoAnalyzer) Definition() language.LanguageDefinition {
	return language.LanguageDefinition{
		ID: "go",
		Name: "Go",
		Extensions: []string{".go"},
		Parser: language.ParserTypeNative,
		Capabilities: language.Capabilities{
			SyntaxTree: true,
			Functions: true,
			Methods: true,
			Classes: false,
			Interface: true,
			Imports: true,
			Exports: true,
			Complexity: true,
			Dependencies: true,
		},
	}

}

func (g *GoAnalyzer) Parse(ctx context.Context, source []byte) (*language.ParsedUnit, error) {
	// TODO: Integratte existing internal/parser/go_parser.go here

	return &language.ParsedUnit{Data: source, AST: nil}, nil
}

func (g *GoAnalyzer) Extract(ctx context.Context, parsed *language.ParsedUnit) (*ir.File, error) {
	// TODO: Map native Go AST nodes to IR structs

	return &ir.File{
		Language: "go",
	}, nil
}