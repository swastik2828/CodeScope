package parser

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"github.com/swastik2828/CodeScope/internal/model"
)

type GoParser struct{}

func NewGoParser() *GoParser {
	return &GoParser{}
}

func (p *GoParser) Parse(filepath string) (*model.ParsedFile, error) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filepath, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	parsed := &model.ParsedFile{
		Path: filepath,
		Package: node.Name.Name,
	}

	for _, imp := range node.Imports {
		cleanPath := strings.Trim(imp.Path.Value, "\"")
		parsed.Imports = append(parsed.Imports, cleanPath)

	}

	ast.Inspect(node, func(n ast.Node) bool {
		switch t := n.(type) {
		case *ast.FuncDecl:
			funcName := t.Name.Name
			exported := t.Name.IsExported()

			complexity := 1
			lines := fset.Position(t.End()).Line - fset.Position(t.Pos()).Line

			ast.Inspect(t.Body, func(bn ast.Node) bool {
				switch bn.(type) {
				case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
					complexity++
				}
				return true
			})

			funcType := "function"
			if t.Recv != nil {
				funcType = "method"
			}

			parsed.Functions = append(parsed.Functions, model.Function{
				Name: funcName,
				Type: funcType,
				File: filepath,
				Package: node.Name.Name,
				Exported: exported,
				Complexity: complexity,
				Lines: lines,
			})
			parsed.Complexity += complexity
		}
		return true
	})

	return parsed, nil
}