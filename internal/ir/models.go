// this file defines the normalized intermediate Representation (IR) that all lagyages adapters will produce
package ir

// Location represebts the spatial boundaries of a construct within a source file
type Location struct {
	StartLine int `json:"startLine"`
	StartColumn int `json:"startColumn"`
	EndLine    int `json:"endLine"`
	EndColumn int `json:"endColumn"`
}

// SymbolKind defines the normalized types of code constructs
type SymbolKind string

const (
	KindFunction SymbolKind = "function"
	KindMethod SymbolKind = "method"
	KindClass SymbolKind = "class"
	KindStruct SymbolKind = "struct"
	KindInterface SymbolKind = "interface"
	KindEnum SymbolKind = "enum"
	KindConstant SymbolKind = "constant"
	KindVariable SymbolKind = "variable"
	KindModule SymbolKind = "module"
	KindNameSpace SymbolKind = "namespace"
	KindPackage SymbolKind = "package"
)

// visibiity defines the exposure level of a symbol
type Visibility string

const (
	VisibilityPublic Visibility = "public"
	VisibilityPrivate Visibility = "private"
	VisibilityProtected Visibility = "protected"
	VisibilityInternal Visibility = "internal"
)

// Symbol represents an extracted code construct
type Symbol struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Kind SymbolKind `json:"kind"`
	Visibility Visibility `json:"visibility"`
	Parent string `json:"parent, omitempty"`
	Location Location `json:"location"`
	Complexity int `json:"complexity"`
}

type ImportKind string 

const (
	ImportKindModule ImportKind = "module"
	ImportKindPackage ImportKind = "package"
	ImportKindHttp ImportKind = "http"
	ImportKindInternal ImportKind = "internal"
	ImportKindUnknown ImportKind = "unknown"
)

type Import struct {
	Source string `json:"source"`
	Kind ImportKind `json:"kind"`
	Location Location `json:"location"`
}

type Export struct {
	SymbolID string `json:"symbolId"`
	Location Location `json:"location"`
}

type Dependency struct {
	Target string `json:"target"`
	Type ImportKind `json:"type"`
}

type LineMetrics struct {
	Total int `json:"total"`
	Blank int `json:"blank"`
	Comment int `json:"comment"`
	Code int `json:"code"`
}

type File struct {
	Path string `json:"path"`
	Language string `json:"language"`
	Lines LineMetrics `json:"lines"`
	Symbols []Symbol `json:"symbols"`
	Imports []Import `json:"imports"`
	Exports []Export `json:"exports"`
	Dependencies []Dependency `json:"dependencies"`
}