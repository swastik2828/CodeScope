package analyzer

import (
	"fmt"
	"os"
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
	langStats := make(map[string]*model.Lang)
	totalLines := 0
	partial := output.Partial
	goModule := readGoModulePath(repoRoot)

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

		st, ok := langStats[displayLang]
		if !ok {
			st = &model.Lang{}
			langStats[displayLang] = st
		}

		var functions, classes, structs, interfaces, enums, typeAliases []model.Symbol
		for _, s := range f.Symbols {
			symLines := s.Location.EndLine - s.Location.StartLine
			if symLines < 0 {
				symLines = 0
			}
			ms := model.Symbol{
				Name:       s.Name,
				Visibility: string(s.Visibility),
				Lines:      symLines,
				Complexity: s.Complexity,
			}
			switch s.Kind {
			case ir.KindFunction:
				functions = append(functions, ms)
				st.Functions++
			case ir.KindMethod:
				functions = append(functions, ms)
				st.Methods++
			case ir.KindClass:
				classes = append(classes, ms)
				st.Classes++
			case ir.KindStruct:
				structs = append(structs, ms)
				st.Structs++
			case ir.KindInterface:
				interfaces = append(interfaces, ms)
				st.Interfaces++
			case ir.KindEnum:
				enums = append(enums, ms)
				st.Enums++
			case ir.KindTypeAlias:
				typeAliases = append(typeAliases, ms)
				st.TypeAliases++
			}
		}

		total := f.Lines.Total
		code := f.Lines.Code
		if total == 0 {
			code = 0
		}

		if f.Partial {
			partial = true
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
			Functions:    functions,
			Classes:      classes,
			Structs:      structs,
			Interfaces:   interfaces,
			Enums:        enums,
			TypeAliases:  typeAliases,
			Imports:      len(f.Imports),
			Exports:      len(f.Exports),
			Partial:      f.Partial,
			Diagnostics:  f.Diagnostics,
		})

		fileImports[f.Path] = f.Imports
		st.Files++
		st.Lines += total
		st.Imports += len(f.Imports)
		st.Exports += len(f.Exports)
		st.Complexity += complexity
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
			targets := resolveImportTargets(src.Path, src.Language, imp, goModule, fileNodes)
			for _, tgtPath := range targets {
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

	languagesSummary := make(map[string]model.Lang, len(langStats))
	for lang, st := range langStats {
		pct := 0.0
		if totalLines > 0 {
			pct = float64(st.Lines) * 100.0 / float64(totalLines)
		} else if len(fileNodes) > 0 {
			pct = float64(st.Files) * 100.0 / float64(len(fileNodes))
		}
		st.Percentage = pct
		languagesSummary[lang] = *st
	}

	var reportDiags []model.FileDiagnostic
	for _, d := range output.Diagnostics {
		reportDiags = append(reportDiags, model.FileDiagnostic{
			Path:     d.Path,
			Language: d.Language,
			Stage:    d.Stage,
			Category: d.Category,
			Status:   d.Status,
			Line:     d.Line,
			Column:   d.Column,
			Message:  d.Message,
		})
	}

	var reportSkipped []model.SkippedFile
	for _, s := range output.Skipped {
		reportSkipped = append(reportSkipped, model.SkippedFile{
			Path:     s.Path,
			Language: s.Language,
			Category: s.Category,
			Reason:   s.Reason,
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
		Source:            srcMeta,
		Languages:         languagesSummary,
		LanguagesDetected: output.LanguagesDetected,
		Files:             fileNodes,
		Graph:             model.DependencyGraph{Edges: edges},
		Issues:            issues,
		Health:            health,
		Partial:           partial,
		Diagnostics:       reportDiags,
		Skipped:           reportSkipped,
		SkippedFiles:      len(output.Skipped),
		SupportedFiles:    output.SupportedFiles,
		UnsupportedFiles:  output.UnsupportedFiles,
		UnknownFiles:      output.UnknownFiles,
	}
}

func readGoModulePath(repoRoot string) string {
	if repoRoot == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(repoRoot, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "module ") {
			mod := strings.TrimSpace(strings.TrimPrefix(trimmed, "module "))
			return strings.Trim(mod, `"`)
		}
	}
	return ""
}

func resolveImportTargets(srcPath, srcLang string, imp ir.Import, goModule string, files []model.FileNode) []string {
	impSource := imp.Source
	if impSource == "" {
		return nil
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
			if goModule != "" {
				if cleanImp == goModule+"/"+tgtDir {
					return []string{tgt.Path}
				}
				continue
			}
			if strings.HasSuffix(cleanImp, "/"+tgtDir) || cleanImp == tgtDir {
				return []string{tgt.Path}
			}
		}
	case "JavaScript", "TypeScript":
		if !strings.HasPrefix(cleanImp, "./") && !strings.HasPrefix(cleanImp, "../") {
			return nil
		}
		base := filepath.ToSlash(filepath.Clean(filepath.Join(srcDir, cleanImp)))
		// Include NodeNext/ESM extension mapping (e.g. './util.js' -> './util.ts').
		strippedBase := base
		for _, pair := range [][2]string{
			{".js", ".ts"}, {".jsx", ".tsx"}, {".mjs", ".mts"}, {".cjs", ".cts"},
		} {
			if strings.HasSuffix(base, pair[0]) {
				strippedBase = strings.TrimSuffix(base, pair[0])
				break
			}
		}
		candidates := []string{
			base,
			strippedBase + ".ts", strippedBase + ".tsx", strippedBase + ".mts", strippedBase + ".cts",
			strippedBase + ".js", strippedBase + ".jsx", strippedBase + ".mjs", strippedBase + ".cjs",
			base + "/index.ts", base + "/index.tsx", base + "/index.js", base + "/index.jsx",
		}
		for _, cand := range candidates {
			for _, tgt := range files {
				if tgt.Path == cand && tgt.Path != srcPath {
					return []string{tgt.Path}
				}
			}
		}
	case "Python":
		dotCount := 0
		for dotCount < len(cleanImp) && cleanImp[dotCount] == '.' {
			dotCount++
		}
		trimmed := cleanImp[dotCount:]
		relMod := strings.ReplaceAll(trimmed, ".", "/")

		// Compute base directory for relative imports (`from . import x`, `from ..pkg import y`).
		baseDir := srcDir
		if dotCount > 1 {
			for up := 1; up < dotCount; up++ {
				baseDir = filepath.ToSlash(filepath.Dir(baseDir))
			}
		}

		var candidates []string
		if relMod != "" {
			if dotCount > 0 {
				base := filepath.ToSlash(filepath.Clean(filepath.Join(baseDir, relMod)))
				candidates = append(candidates, base+".py", base+"/__init__.py")
				for _, name := range imp.Names {
					sub := filepath.ToSlash(filepath.Clean(filepath.Join(base, name)))
					candidates = append(candidates, sub+".py", sub+"/__init__.py")
				}
			} else {
				candidates = append(candidates, relMod+".py", relMod+"/__init__.py")
				for _, name := range imp.Names {
					candidates = append(candidates, relMod+"/"+name+".py", relMod+"/"+name+"/__init__.py")
				}
			}
		} else if dotCount > 0 {
			// `from . import helper, utils`
			for _, name := range imp.Names {
				sub := filepath.ToSlash(filepath.Clean(filepath.Join(baseDir, name)))
				candidates = append(candidates, sub+".py", sub+"/__init__.py")
			}
		}

		var targets []string
		seen := make(map[string]bool)
		for _, cand := range candidates {
			for _, tgt := range files {
				if tgt.Language != "Python" || tgt.Path == srcPath || seen[tgt.Path] {
					continue
				}
				if tgt.Path == cand || (dotCount == 0 && strings.HasSuffix(tgt.Path, "/"+cand)) {
					seen[tgt.Path] = true
					targets = append(targets, tgt.Path)
				}
			}
		}
		return targets
	}
	return nil
}

func displayLanguage(id string) string {
	if name, ok := displayLanguageNames[strings.ToLower(id)]; ok {
		return name
	}
	return id
}
