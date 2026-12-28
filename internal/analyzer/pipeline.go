package analyzer

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/swastik2828/CodeScope/internal/graph"
	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
	"github.com/swastik2828/CodeScope/internal/language/golang"
	"github.com/swastik2828/CodeScope/internal/language/javascript"
	"github.com/swastik2828/CodeScope/internal/language/python"
	"github.com/swastik2828/CodeScope/internal/language/typescript"
	"github.com/swastik2828/CodeScope/internal/metrics"
	"github.com/swastik2828/CodeScope/internal/model"
)

var displayLanguageNames = map[string]string{
	"go":         "Go",
	"javascript": "JavaScript",
	"typescript": "TypeScript",
	"python":     "Python",
}

// NewDefaultRegistry returns a Registry populated with all supported language adapters.
func NewDefaultRegistry() (*language.Registry, error) {
	reg := language.NewRegistry()
	adapters := []language.Analyzer{
		golang.NewGoAnalyzer(),
		javascript.NewJSAnalyzer(),
		typescript.NewTSAnalyzer(),
		python.NewPyAnalyzer(),
	}
	for _, adapter := range adapters {
		if err := reg.Register(adapter); err != nil {
			return nil, fmt.Errorf("failed to register %s adapter: %w", adapter.Definitions().ID, err)
		}
	}
	return reg, nil
}

// BuildReport converts multi-language orchestrator output into the backward-compatible AnalysisReport.
func BuildReport(target, repoRoot string, output *AnalysisOutput, srcMeta model.SourceMetadata) model.AnalysisReport {
	var fileNodes []model.FileNode
	fileImports := make(map[string][]ir.Import, len(output.Files))
	langFiles := make(map[string]int)
	langLines := make(map[string]int)
	totalLines := 0

	for _, f := range output.Files {
		displayLang := displayLanguage(f.Language)
		pkg := f.Package
		if pkg == "" {
			dir := filepath.Base(filepath.Dir(f.Path))
			if dir == "." || dir == "/" || dir == "" {
				dir = "root"
			}
			pkg = dir
		}

		complexity := f.Complexity
		if complexity <= 0 {
			complexity = 1
		}

		var symbols []model.Symbol
		for _, s := range f.Symbols {
			if s.Kind != ir.KindFunction && s.Kind != ir.KindMethod {
				continue
			}
			fnLines := s.Location.EndLine - s.Location.StartLine
			if fnLines < 0 {
				fnLines = 0
			}
			symbols = append(symbols, model.Symbol{
				Name:       s.Name,
				Visibility: string(s.Visibility),
				Lines:      fnLines,
				Complexity: s.Complexity,
			})
		}

		total := f.Lines.Total
		code := f.Lines.Code
		if total == 0 {
			code = 0
		}

		fileNodes = append(fileNodes, model.FileNode{
			Path:         f.Path,
			Language:     displayLang,
			Package:      pkg,
			Lines:        total,
			CodeLines:    code,
			CommentLines: f.Lines.Comment,
			BlankLines:   f.Lines.Blank,
			Complexity:   complexity,
			Functions:    symbols,
		})

		fileImports[f.Path] = f.Imports
		langFiles[displayLang]++
		langLines[displayLang] += total
		totalLines += total
	}

	// Build dependency edges across all languages.
	edgeMap := make(map[string]bool)
	var edges []model.Edge

	addEdge := func(from, to, edgeType string) {
		if from == to {
			return
		}
		id := from + "->" + to
		if edgeMap[id] {
			return
		}
		edgeMap[id] = true
		edges = append(edges, model.Edge{
			ID:     id,
			From:   from,
			To:     to,
			Type:   edgeType,
			Weight: 1,
		})
	}

	for _, src := range fileNodes {
		// Intra-package connections for Go (preserves existing Go graph semantics).
		if src.Language == "Go" {
			for _, tgt := range fileNodes {
				if tgt.Language == "Go" && src.Package == tgt.Package && filepath.Dir(src.Path) == filepath.Dir(tgt.Path) {
					addEdge(src.Path, tgt.Path, "package")
				}
			}
		}

		// Import-based connections for all supported languages.
		for _, imp := range fileImports[src.Path] {
			tgtPath := resolveImportTarget(src.Path, src.Language, imp.Source, fileNodes)
			if tgtPath != "" {
				addEdge(src.Path, tgtPath, "import")
			}
		}
	}

	graphEngine := graph.NewGraph()
	for _, edge := range edges {
		graphEngine.AddEdge(edge.From, edge.To, edge.Type, edge.Weight)
	}
	cycles := graphEngine.DetectCycles()

	var issues []model.Issue
	for i, cycle := range cycles {
		if len(cycle) > 1 {
			issues = append(issues, model.Issue{
				ID:          fmt.Sprintf("cycle-%d", i+1),
				Rule:        "Circular Dependency",
				Severity:    "high",
				Category:    "architecture",
				File:        strings.Join(cycle, " -> "),
				Description: fmt.Sprintf("Circular dependency detected involving files: %s", strings.Join(cycle, " -> ")),
			})
		}
	}

	health := metrics.NewHealthEngine().Calculate(fileNodes, cycles)

	languagesSummary := make(map[string]model.Lang, len(langFiles))
	for lang, count := range langFiles {
		pct := 0.0
		if totalLines > 0 {
			pct = float64(langLines[lang]) * 100.0 / float64(totalLines)
		} else if len(fileNodes) > 0 {
			pct = float64(count) * 100.0 / float64(len(fileNodes))
		}
		languagesSummary[lang] = model.Lang{
			Percentage: pct,
			Lines:      langLines[lang],
			Files:      count,
		}
	}

	var reportDiags []model.FileDiagnostic
	for _, d := range output.Diagnostics {
		reportDiags = append(reportDiags, model.FileDiagnostic{
			Path:     d.Path,
			Language: d.Language,
			Stage:    d.Stage,
			Message:  d.Message,
		})
	}

	if srcMeta.AnalyzedAt.IsZero() {
		srcMeta.AnalyzedAt = time.Now().UTC()
	}

	return model.AnalysisReport{
		SchemaVersion: model.CurrentSchemaVersion,
		Tool:          model.ToolMetadata{Name: model.ToolName, Version: model.ToolVersion},
		Metadata: model.RepoMetadata{
			Name:            target,
			Root:            repoRoot,
			FileCount:       output.Discovered,
			SourceFileCount: output.Analyzed,
		},
		Source:       srcMeta,
		Languages:    languagesSummary,
		Files:        fileNodes,
		Graph:        model.DependencyGraph{Edges: edges},
		Issues:       issues,
		Health:       health,
		Partial:      output.Partial,
		Diagnostics:  reportDiags,
		SkippedFiles: len(output.Skipped),
	}
}

func resolveImportTarget(srcPath, srcLang, impSource string, files []model.FileNode) string {
	if impSource == "" {
		return ""
	}
	cleanImp := filepath.ToSlash(impSource)
	srcDir := filepath.ToSlash(filepath.Dir(srcPath))

	switch srcLang {
	case "Go":
		for _, tgt := range files {
			if tgt.Language != "Go" || tgt.Path == srcPath {
				continue
			}
			tgtDir := filepath.ToSlash(filepath.Dir(tgt.Path))
			if tgtDir == "." {
				continue
			}
			if strings.HasSuffix(cleanImp, "/"+tgtDir) || cleanImp == tgtDir || strings.HasSuffix(cleanImp, "/"+tgt.Package) {
				return tgt.Path
			}
		}
	case "JavaScript", "TypeScript":
		if !strings.HasPrefix(cleanImp, "./") && !strings.HasPrefix(cleanImp, "../") {
			return ""
		}
		base := filepath.ToSlash(filepath.Clean(filepath.Join(srcDir, cleanImp)))
		candidates := []string{
			base,
			base + ".ts", base + ".tsx", base + ".mts", base + ".cts",
			base + ".js", base + ".jsx", base + ".mjs", base + ".cjs",
			base + "/index.ts", base + "/index.tsx", base + "/index.js", base + "/index.jsx",
		}
		for _, cand := range candidates {
			for _, tgt := range files {
				if tgt.Path == cand && tgt.Path != srcPath {
					return tgt.Path
				}
			}
		}
	case "Python":
		trimmed := strings.TrimLeft(cleanImp, ".")
		relMod := strings.ReplaceAll(trimmed, ".", "/")
		if relMod == "" {
			return ""
		}
		candidates := []string{relMod + ".py", relMod + "/__init__.py"}
		if strings.HasPrefix(cleanImp, ".") {
			base := filepath.ToSlash(filepath.Clean(filepath.Join(srcDir, relMod)))
			candidates = append([]string{base + ".py", base + "/__init__.py"}, candidates...)
		}
		for _, cand := range candidates {
			for _, tgt := range files {
				if tgt.Path == cand || strings.HasSuffix(tgt.Path, "/"+cand) {
					if tgt.Path != srcPath {
						return tgt.Path
					}
				}
			}
		}
	}
	return ""
}

func displayLanguage(id string) string {
	if name, ok := displayLanguageNames[strings.ToLower(id)]; ok {
		return name
	}
	return id
}
