package model

type ParsedFile struct {
	Path string
	Package string
	Imports []string
	Functions []Function
	Complexity int
	Lines int
}

type Function struct {
	Name string
	Type string
	File string
	Package string
	Exported bool
	Complexity int
	Lines int
}