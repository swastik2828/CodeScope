package model

type FileNode struct {
	Path         string   `json:"path"`
	Language     string   `json:"language"`
	Package      string   `json:"package"`
	Lines        int      `json:"lines"`
	CodeLines    int      `json:"codeLines"`
	CommentLines int      `json:"commentLines"`
	BlankLines   int      `json:"blankLines"`
	Complexity   int      `json:"complexity"`
	Functions    []Symbol `json:"functions"`
	Classes      []Symbol `json:"classes,omitempty"`
	Structs      []Symbol `json:"structs,omitempty"`
	Interfaces   []Symbol `json:"interfaces,omitempty"`
	Enums        []Symbol `json:"enums,omitempty"`
	TypeAliases  []Symbol `json:"typeAliases,omitempty"`
	Imports      int      `json:"imports,omitempty"`
	Exports      int      `json:"exports,omitempty"`
	Partial      bool     `json:"partial,omitempty"`
	Diagnostics  []string `json:"diagnostics,omitempty"`
}

type Symbol struct {
	Name       string `json:"name"`
	Visibility string `json:"visibility"`
	Lines      int    `json:"lines"`
	Complexity int    `json:"complexity"`
}

type DependencyGraph struct {
	Edges []Edge `json:"edges"`
}

type Edge struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Type   string `json:"type"` // e.g., "import", "call"
	Weight int    `json:"weight"`
}