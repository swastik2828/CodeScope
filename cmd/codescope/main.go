package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/graph"
	"github.com/swastik2828/CodeScope/internal/metrics"
	"github.com/swastik2828/CodeScope/internal/model"
	"github.com/swastik2828/CodeScope/internal/parser"
	"github.com/swastik2828/CodeScope/internal/report"
	"github.com/swastik2828/CodeScope/internal/source"
)

func main() {
	analyzeCmd := flag.NewFlagSet("analyze", flag.ExitOnError)
	branchPtr := analyzeCmd.String("branch", "main", "Branch to analyze (GitHub only)")
	ciPtr := analyzeCmd.Bool("ci", false, "Enable CI mode with strict exit codes")
	formatPtr := analyzeCmd.String("format", "html", "Output format (json, html)")

	if len(os.Args) < 2 {
		fmt.Println("Expected 'analyze' or 'report' subcommands")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "analyze":
		analyzeCmd.Parse(os.Args[2:])
		target := analyzeCmd.Arg(0)

		if target == "" {
			target = "." // Default to current directory
		}

		runAnalysis(target, *branchPtr, *ciPtr, *formatPtr)
	case "report":
		// Handle report viewing logic
		fmt.Println("Opening latest report...")
	default:
		fmt.Println("Expected 'analyze' or 'report' subcommands")
		os.Exit(1)
	}
}

func runAnalysis(target, branch string, ciMode bool, format string) {
	ctx := context.Background()
	var resolver source.Resolver

	isGitHubTarget := strings.Contains(target, "github.com") ||
		strings.HasPrefix(target, "git@github.com:") ||
		strings.HasPrefix(target, "https://") ||
		strings.HasPrefix(target, "http://") ||
		(strings.Count(target, "/") == 1 && !strings.HasPrefix(target, ".") && !strings.HasPrefix(target, "/"))

	if isGitHubTarget {
		if info, err := os.Stat(target); err == nil && info.IsDir() {
			isGitHubTarget = false
		}
	}

	if isGitHubTarget {
		resolver = source.NewGitHubResolverWithBranch("", branch)
		fmt.Printf("Resolving remote repository: %s (branch: %s)...\n", target, branch)
	} else {
		resolver = source.NewLocalResolver()
		fmt.Printf("Resolving local repository: %s...\n", target)
	}

	repo, err := resolver.Resolve(ctx, target)
	if err != nil {
		fmt.Printf("Error resolving repository: %v\n", err)
		os.Exit(1)
	}
	defer repo.Cleanup()

	// 1. Load Configuration
	cfg, err := config.LoadConfig(".codescope.yaml")
	if err != nil {
		fmt.Printf("Warning: Failed to load config, using defaults: %v\n", err)
	}

	// 2. Scan Repository & Build Graph Data
	fmt.Println("Scanning repository structure...")
	var scannedFiles []model.FileNode
	var edges []model.Edge
	edgeMap := make(map[string]bool)
	fileImportsMap := make(map[string][]string)

	goParser := parser.NewGoParser()

	// Walk the repository to process all files
	err = filepath.Walk(repo.Path, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}

		relPath, _ := filepath.Rel(repo.Path, path)
		cleanPath := filepath.ToSlash(relPath)

		// Skip ignored files/directories
		for _, ignoreDir := range cfg.Ignore {
			if strings.Contains(cleanPath, ignoreDir) {
				return nil
			}
		}

		// Read file content
		contentBytes, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		lines := strings.Split(string(contentBytes), "\n")
		loc := len(lines)

		ext := strings.ToLower(filepath.Ext(info.Name()))
		pkgName := filepath.Base(filepath.Dir(path))
		if pkgName == "." {
			pkgName = "main"
		}

		language := "Go"
		switch ext {
		case ".go":
			language = "Go"
		case ".js":
			language = "JavaScript"
		case ".ts", ".tsx":
			language = "TypeScript"
		case ".py":
			language = "Python"
		case ".c", ".h":
			language = "C"
		case ".cpp", ".hpp", ".cc":
			language = "C++"
		case ".java":
			language = "Java"
		case ".rs":
			language = "Rust"
		case ".html", ".htm":
			language = "HTML"
		case ".css":
			language = "CSS"
		default:
			language = "Other"
		}

		fileNode := model.FileNode{
			Path:       cleanPath,
			Language:   language,
			Package:    pkgName,
			Lines:      loc,
			CodeLines:  loc,
			Complexity: 1,
		}

		if ext == ".go" {
			parsed, parseErr := goParser.Parse(path)
			if parseErr == nil {
				fileNode.Package = parsed.Package
				fileNode.Complexity = parsed.Complexity
				fileImportsMap[cleanPath] = parsed.Imports

				var symbols []model.Symbol
				for _, fn := range parsed.Functions {
					vis := "private"
					if fn.Exported {
						vis = "public"
					}
					symbols = append(symbols, model.Symbol{
						Name:       fn.Name,
						Visibility: vis,
						Lines:      fn.Lines,
						Complexity: fn.Complexity,
					})
				}
				fileNode.Functions = symbols
			}
		}

		scannedFiles = append(scannedFiles, fileNode)
		return nil
	})

	// 3. Generate File-to-File Connection Edges
	for _, srcFile := range scannedFiles {
		// A. Generate intra-package / directory connection edges
		for _, tgtFile := range scannedFiles {
			if srcFile.Path != tgtFile.Path && srcFile.Package == tgtFile.Package {
				edgeID := srcFile.Path + "->" + tgtFile.Path
				if !edgeMap[edgeID] {
					edgeMap[edgeID] = true
					edges = append(edges, model.Edge{
						ID:     edgeID,
						From:   srcFile.Path,
						To:     tgtFile.Path,
						Type:   "package",
						Weight: 1,
					})
				}
			}
		}

		// B. Generate import-based file connection edges
		if imports, ok := fileImportsMap[srcFile.Path]; ok {
			for _, imp := range imports {
				for _, tgtFile := range scannedFiles {
					if srcFile.Path == tgtFile.Path {
						continue
					}

					tgtDir := filepath.Dir(tgtFile.Path)
					if strings.HasSuffix(imp, "/"+tgtFile.Package) || strings.HasSuffix(imp, "/"+tgtDir) || strings.Contains(imp, tgtDir) {
						edgeID := srcFile.Path + "->" + tgtFile.Path
						if !edgeMap[edgeID] {
							edgeMap[edgeID] = true
							edges = append(edges, model.Edge{
								ID:     edgeID,
								From:   srcFile.Path,
								To:     tgtFile.Path,
								Type:   "import",
								Weight: 1,
							})
						}
					}
				}
			}
		}
	}

	// 4. Calculate Graph SCCs & Health Metrics
	graphEngine := graph.NewGraph()
	for _, edge := range edges {
		graphEngine.AddEdge(edge.From, edge.To, edge.Type, edge.Weight)
	}

	detectedCycles := graphEngine.DetectCycles()
	var issues []model.Issue
	for _, cycle := range detectedCycles {
		if len(cycle) > 1 {
			issues = append(issues, model.Issue{
				Rule:        "Circular Dependency",
				Severity:    "HIGH",
				File:        strings.Join(cycle, " -> "),
				Description: fmt.Sprintf("Circular dependency detected involving files: %s", strings.Join(cycle, " -> ")),
			})
		}
	}

	fmt.Println("Calculating metrics and health score...")
	healthEngine := metrics.NewHealthEngine()
	healthScore := healthEngine.Calculate(scannedFiles, detectedCycles)

	// 5. Build the JSON Data Contract
	analysisReport := model.AnalysisReport{
		SchemaVersion: model.CurrentSchemaVersion,
		Tool:          model.ToolMetadata{Name: model.ToolName, Version: model.ToolVersion},
		Metadata: model.RepoMetadata{
			Name:            target,
			Root:            repo.Path,
			FileCount:       len(scannedFiles),
			SourceFileCount: len(scannedFiles),
		},
		Files:  scannedFiles,
		Graph:  model.DependencyGraph{Edges: edges},
		Issues: issues,
		Health: healthScore,
	}

	// 6. Generate Output
	fmt.Printf("Analysis complete. Preparing output in %s format...\n", format)

	outputDir := filepath.Join(".", ".codescope", "report")
	singleFile := format == "html-single"

	if err := report.GenerateViewer(analysisReport, outputDir, singleFile); err != nil {
		fmt.Printf("Error generating report: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Report successfully generated at: %s/index.html and .codebase/index.html\n", outputDir)

	if ciMode {
		if healthScore.Overall < 80 {
			fmt.Printf("CI Quality Gate Failed: Health score %d is below threshold.\n", healthScore.Overall)
			os.Exit(2)
		}
		fmt.Println("CI Quality Gate Passed.")
	}
}