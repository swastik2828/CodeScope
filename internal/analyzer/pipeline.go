package analyzer

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/swastik2828/CodeScope/internal/architecture"
	"github.com/swastik2828/CodeScope/internal/config"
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

// BuildReport converts multi-language orchestrator output into the backward-compatible AnalysisReport
// using default architecture configuration.
func BuildReport(target, repoRoot string, output *AnalysisOutput, srcMeta model.SourceMetadata) model.AnalysisReport {
	defCfg := config.DefaultConfig()
	return BuildReportWithConfig(context.Background(), target, repoRoot, output, srcMeta, defCfg.Architecture)
}

// BuildReportWithConfig builds an AnalysisReport with custom architecture analysis settings.
// Reuses internal/architecture directly so dependency resolution, cycle detection, and findings
// are never duplicated across engines.
func BuildReportWithConfig(ctx context.Context, target, repoRoot string, output *AnalysisOutput, srcMeta model.SourceMetadata, archCfg config.ArchitectureConfig) model.AnalysisReport {
	var fileNodes []model.FileNode
	langStats := make(map[string]*model.Lang)
	totalLines := 0
	partial := output.Partial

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

		st.Files++
		st.Lines += total
		st.Imports += len(f.Imports)
		st.Exports += len(f.Exports)
		st.Complexity += complexity
		totalLines += total
	}

	if srcMeta.AnalyzedAt.IsZero() {
		srcMeta.AnalyzedAt = time.Now().UTC()
	}

	// Run the unified Architecture Engine over the extracted IR.
	archEngine := architecture.NewEngine()
	archReport, err := archEngine.Analyze(ctx, architecture.AnalyzeInput{
		Project:         target,
		RepoRoot:        repoRoot,
		Files:           output.Files,
		DiscoveredFiles: output.Discovered,
		SupportedFiles:  output.SupportedFiles,
		FailedFiles:     len(output.Diagnostics),
		SkippedFiles:    len(output.Skipped),
		Config:          archCfg,
		Now:             srcMeta.AnalyzedAt,
	})
	if err != nil {
		// On cancellation or unexpected error, mark partial rather than panicking.
		partial = true
	}

	var edges []model.Edge
	var rawCycles [][]string
	var issues []model.Issue

	if archReport != nil {
		edgeSeen := make(map[string]struct{})
		for _, e := range archReport.Graph.Edges {
			if e.Resolution != architecture.ResolutionInternal {
				continue
			}
			id := e.From + "->" + e.To
			if _, dup := edgeSeen[id]; dup {
				continue
			}
			edgeSeen[id] = struct{}{}
			edges = append(edges, model.Edge{
				ID:     id,
				From:   e.From,
				To:     e.To,
				Type:   e.Type,
				Weight: e.Weight,
			})
		}
		sort.Slice(edges, func(i, j int) bool {
			return edges[i].ID < edges[j].ID
		})

		hasModuleCycles := false
		for _, c := range archReport.Cycles {
			if c.Scope == "module" {
				hasModuleCycles = true
				break
			}
		}
		for _, c := range archReport.Cycles {
			if c.Scope == "module" || !hasModuleCycles {
				rawCycles = append(rawCycles, c.AffectedNodes)
			}
			issues = append(issues, model.Issue{
				ID:             c.ID,
				Rule:           "Circular Dependency",
				Severity:       c.Severity,
				Category:       "cycle",
				File:           strings.Join(c.RepresentativePath, " -> "),
				Description:    c.Explanation,
				Recommendation: c.Remediation,
			})
		}

		for _, v := range archReport.Violations {
			targetDesc := v.SourceFile
			if targetDesc == "" {
				targetDesc = v.AffectedModule
			}
			issues = append(issues, model.Issue{
				ID:             v.ID,
				Rule:           v.RuleName,
				Severity:       v.Severity,
				Category:       "architecture",
				File:           targetDesc,
				Description:    v.Explanation,
				Recommendation: v.Remediation,
			})
		}
	}

	health := metrics.NewHealthEngine().Calculate(fileNodes, rawCycles)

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
		Architecture:      archReport,
		Partial:           partial,
		Diagnostics:       reportDiags,
		Skipped:           reportSkipped,
		SkippedFiles:      len(output.Skipped),
		SupportedFiles:    output.SupportedFiles,
		UnsupportedFiles:  output.UnsupportedFiles,
		UnknownFiles:      output.UnknownFiles,
	}
}

func displayLanguage(id string) string {
	if name, ok := displayLanguageNames[strings.ToLower(id)]; ok {
		return name
	}
	return id
}
