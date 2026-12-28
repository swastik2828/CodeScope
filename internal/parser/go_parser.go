package parser

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/model"
)

type GoParser struct{}

func NewGoParser() *GoParser {
	return &GoParser{}
}

// GoParseResult holds the parsed Go AST plus precomputed file metadata so the
// legacy model.ParsedFile path and the IR adapter reuse the exact same parser.
type GoParseResult struct {
	Path    string
	FileSet *token.FileSet
	File    *ast.File
	Source  []byte
}

// Parse maintains backward compatibility with the legacy CLI pipeline.
func (p *GoParser) Parse(filepath string) (*model.ParsedFile, error) {
	source, err := os.ReadFile(filepath)
	if err != nil {
		return nil, err
	}

	res, err := p.ParseSource(context.Background(), filepath, source)
	if err != nil {
		return nil, err
	}

	return res.ToLegacyModel(), nil
}

// ParseSource parses Go source bytes into an AST while honoring context cancellation.
func (p *GoParser) ParseSource(ctx context.Context, filename string, source []byte) (*GoParseResult, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	if filename == "" {
		filename = "<memory>.go"
	}

	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filename, source, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("go parse error: %w", err)
	}

	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	return &GoParseResult{
		Path:    filename,
		FileSet: fset,
		File:    node,
		Source:  source,
	}, nil
}

// ToLegacyModel converts the parsed Go AST into the existing model.ParsedFile format.
func (r *GoParseResult) ToLegacyModel() *model.ParsedFile {
	node := r.File
	fset := r.FileSet

	parsed := &model.ParsedFile{
		Path:    r.Path,
		Package: node.Name.Name,
		Lines:   ir.CountLines(r.Source, "//", "/*", "*/").Total,
	}

	for _, imp := range node.Imports {
		cleanPath := strings.Trim(imp.Path.Value, `"`)
		parsed.Imports = append(parsed.Imports, cleanPath)
	}

	ast.Inspect(node, func(n ast.Node) bool {
		t, ok := n.(*ast.FuncDecl)
		if !ok {
			return true
		}

		funcName := t.Name.Name
		exported := t.Name.IsExported()
		complexity := cyclomaticComplexity(t.Body)
		lines := fset.Position(t.End()).Line - fset.Position(t.Pos()).Line

		funcType := "function"
		if t.Recv != nil {
			funcType = "method"
		}

		parsed.Functions = append(parsed.Functions, model.Function{
			Name:       funcName,
			Type:       funcType,
			File:       r.Path,
			Package:    node.Name.Name,
			Exported:   exported,
			Complexity: complexity,
			Lines:      lines,
		})
		parsed.Complexity += complexity
		return true
	})

	return parsed
}

// ToIR converts the parsed Go AST into the language-independent IR.
func (r *GoParseResult) ToIR(ctx context.Context) (*ir.File, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	fset := r.FileSet
	node := r.File
	pkgName := ""
	if node.Name != nil {
		pkgName = node.Name.Name
	}

	irFile := &ir.File{
		Path:     r.Path,
		Language: "go",
		Package:  pkgName,
		Lines:    ir.CountLines(r.Source, "//", "/*", "*/"),
	}

	// Record package declaration symbol if present.
	if node.Name != nil {
		irFile.Symbols = append(irFile.Symbols, ir.Symbol{
			ID:         "package:" + pkgName,
			Name:       pkgName,
			Kind:       ir.KindPackage,
			Visibility: ir.VisibilityPublic,
			Exported:   true,
			Location:   goLocation(fset, r.Path, node.Package, node.Name.End()),
		})
	}

	// Imports and dependencies.
	for _, imp := range node.Imports {
		cleanPath := strings.Trim(imp.Path.Value, `"`)
		alias := ""
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		loc := goLocation(fset, r.Path, imp.Pos(), imp.End())
		kind := ir.ImportKindPackage
		if strings.HasPrefix(cleanPath, "./") || strings.HasPrefix(cleanPath, "../") {
			kind = ir.ImportKindInternal
		}
		irFile.Imports = append(irFile.Imports, ir.Import{
			Source:   cleanPath,
			Alias:    alias,
			Kind:     kind,
			Location: loc,
		})
		irFile.Dependencies = append(irFile.Dependencies, ir.Dependency{
			Target: cleanPath,
			Type:   kind,
		})
	}

	// Top-level declarations.
	for _, decl := range node.Decls {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}

		switch d := decl.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			exported := d.Name.IsExported()
			vis := ir.VisibilityPrivate
			if exported {
				vis = ir.VisibilityPublic
			}
			complexity := cyclomaticComplexity(d.Body)
			irFile.Complexity += complexity

			kind := ir.KindFunction
			parent := pkgName
			id := fmt.Sprintf("func:%s.%s", pkgName, name)
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind = ir.KindMethod
				recvName := receiverTypeName(d.Recv.List[0].Type)
				if recvName != "" {
					parent = recvName
					id = fmt.Sprintf("method:%s.%s.%s", pkgName, recvName, name)
				}
			}

			loc := goLocation(fset, r.Path, d.Pos(), d.End())
			irFile.Symbols = append(irFile.Symbols, ir.Symbol{
				ID:         id,
				Name:       name,
				Kind:       kind,
				Visibility: vis,
				Parent:     parent,
				Exported:   exported,
				Location:   loc,
				Complexity: complexity,
			})
			if exported {
				irFile.Exports = append(irFile.Exports, ir.Export{
					Name:     name,
					SymbolID: id,
					Location: loc,
				})
			}

		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					name := s.Name.Name
					exported := s.Name.IsExported()
					vis := ir.VisibilityPrivate
					if exported {
						vis = ir.VisibilityPublic
					}

					kind := ir.KindTypeAlias
					switch s.Type.(type) {
					case *ast.StructType:
						kind = ir.KindStruct
					case *ast.InterfaceType:
						kind = ir.KindInterface
					}

					id := fmt.Sprintf("%s:%s.%s", kind, pkgName, name)
					loc := goLocation(fset, r.Path, s.Pos(), s.End())
					irFile.Symbols = append(irFile.Symbols, ir.Symbol{
						ID:         id,
						Name:       name,
						Kind:       kind,
						Visibility: vis,
						Parent:     pkgName,
						Exported:   exported,
						Location:   loc,
					})
					if exported {
						irFile.Exports = append(irFile.Exports, ir.Export{
							Name:     name,
							SymbolID: id,
							Location: loc,
						})
					}

				case *ast.ValueSpec:
					kind := ir.KindVariable
					if d.Tok == token.CONST {
						kind = ir.KindConstant
					}
					for _, ident := range s.Names {
						name := ident.Name
						if name == "_" {
							continue
						}
						exported := ident.IsExported()
						vis := ir.VisibilityPrivate
						if exported {
							vis = ir.VisibilityPublic
						}
						id := fmt.Sprintf("%s:%s.%s", kind, pkgName, name)
						loc := goLocation(fset, r.Path, ident.Pos(), s.End())
						irFile.Symbols = append(irFile.Symbols, ir.Symbol{
							ID:         id,
							Name:       name,
							Kind:       kind,
							Visibility: vis,
							Parent:     pkgName,
							Exported:   exported,
							Location:   loc,
						})
						if exported {
							irFile.Exports = append(irFile.Exports, ir.Export{
								Name:     name,
								SymbolID: id,
								Location: loc,
							})
						}
					}
				}
			}
		}
	}

	return irFile, nil
}

func goLocation(fset *token.FileSet, file string, start, end token.Pos) ir.Location {
	s := fset.Position(start)
	e := fset.Position(end)
	return ir.Location{
		File:        file,
		StartLine:   s.Line,
		StartColumn: s.Column,
		EndLine:     e.Line,
		EndColumn:   e.Column,
	}
}

func cyclomaticComplexity(body *ast.BlockStmt) int {
	complexity := 1
	if body == nil {
		return complexity
	}
	ast.Inspect(body, func(bn ast.Node) bool {
		switch n := bn.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
			complexity++
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				complexity++
			}
		}
		return true
	})
	return complexity
}

func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverTypeName(t.X)
	case *ast.IndexExpr:
		return receiverTypeName(t.X)
	case *ast.IndexListExpr:
		return receiverTypeName(t.X)
	default:
		return ""
	}
}
