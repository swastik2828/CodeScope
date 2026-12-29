// Package ir defines the normalized Intermediate Representation (IR) that all language adapters produce.
package ir

// Location represents the spatial boundaries of a construct within a source file.
type Location struct {
	File        string `json:"file,omitempty"`
	StartLine   int    `json:"startLine"`
	StartColumn int    `json:"startColumn"`
	EndLine     int    `json:"endLine"`
	EndColumn   int    `json:"endColumn"`
}

// SymbolKind defines the normalized types of code constructs.
type SymbolKind string

const (
	KindFunction  SymbolKind = "function"
	KindMethod    SymbolKind = "method"
	KindClass     SymbolKind = "class"
	KindStruct    SymbolKind = "struct"
	KindInterface SymbolKind = "interface"
	KindTypeAlias SymbolKind = "type_alias"
	KindEnum      SymbolKind = "enum"
	KindConstant  SymbolKind = "constant"
	KindVariable  SymbolKind = "variable"
	KindModule    SymbolKind = "module"
	KindNamespace SymbolKind = "namespace"
	KindNameSpace SymbolKind = KindNamespace // Deprecated: kept for backward compatibility.
	KindPackage   SymbolKind = "package"
)

// Visibility defines the exposure level of a symbol.
type Visibility string

const (
	VisibilityPublic    Visibility = "public"
	VisibilityPrivate   Visibility = "private"
	VisibilityProtected Visibility = "protected"
	VisibilityInternal  Visibility = "internal"
	VisibilityUnknown   Visibility = "unknown"
)

// Symbol represents an extracted code construct.
type Symbol struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Kind       SymbolKind `json:"kind"`
	Visibility Visibility `json:"visibility"`
	Parent     string     `json:"parent,omitempty"`
	Exported   bool       `json:"exported,omitempty"`
	Location   Location   `json:"location"`
	Complexity int        `json:"complexity,omitempty"`
}

type ImportKind string

const (
	ImportKindModule   ImportKind = "module"
	ImportKindPackage  ImportKind = "package"
	ImportKindHttp     ImportKind = "http"
	ImportKindInternal ImportKind = "internal"
	ImportKindUnknown  ImportKind = "unknown"
)

type Import struct {
	Source   string     `json:"source"`
	Alias    string     `json:"alias,omitempty"`
	Names    []string   `json:"names,omitempty"`
	Kind     ImportKind `json:"kind"`
	Resolved bool       `json:"resolved,omitempty"`
	Location Location   `json:"location"`
}

type Export struct {
	Name     string   `json:"name,omitempty"`
	SymbolID string   `json:"symbolId"`
	Location Location `json:"location"`
}

type Dependency struct {
	Target string     `json:"target"`
	Type   ImportKind `json:"type"`
}

type LineMetrics struct {
	Total   int `json:"total"`
	Blank   int `json:"blank"`
	Comment int `json:"comment"`
	Code    int `json:"code"`
}

type File struct {
	Path         string       `json:"path"`
	Language     string       `json:"language"`
	Package      string       `json:"package,omitempty"`
	Lines        LineMetrics  `json:"lines"`
	Symbols      []Symbol     `json:"symbols,omitempty"`
	Imports      []Import     `json:"imports,omitempty"`
	Exports      []Export     `json:"exports,omitempty"`
	Dependencies []Dependency `json:"dependencies,omitempty"`
	Complexity   int          `json:"complexity,omitempty"`
	Partial      bool         `json:"partial,omitempty"`
	Diagnostics  []string     `json:"diagnostics,omitempty"`
}