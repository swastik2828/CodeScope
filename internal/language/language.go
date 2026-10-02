// this files defines the capabilities model and the standard contract that all parsers (adapters) must fulfill
package language

import (
	"context"

	"github.com/swastik2828/CodeScope/internal/ir"
)

type Capabilities struct {
	SyntaxTree bool `json:"syntaxTree"`
	Functions bool `json:"functions"`
	Methods bool `json:"methods"`
	Classes bool `json:"classes"`
	Interface bool `json:"interface"`
	Imports bool `json:"imports"`
	Exports bool `json:"exports"`
	Variables bool `json:"variables"`
	Complexity bool `json:"complexity"`
	Dependencies bool `json:"dependencies"`
	CallGraph bool `json:"callGraph"`
	TypeInformation bool `json:"typeInformation"`
}

type ParserType string

const (
	ParserTypeNative ParserType = "native"
	ParserTypeExternal ParserType = "external"
)

type LanguageDefinition struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Extensions []string `json:"extensions"`
	Filenames []string `json:"filenames"`
	Parser ParserType `json:"parser"`
	Capabilities Capabilities `json:"capabilities"`
}

type ParsedUnit struct {
	AST interface{}
	Data []byte
}

type Analyzer interface {
	Definitions() LanguageDefinition
	Parse(ctx context.Context, source []byte) (*ParsedUnit, error)
	Extract(ctx context.Context, parsed *ParsedUnit) (*ir.File, error)
}