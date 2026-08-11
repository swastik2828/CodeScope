package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/swastik2828/CodeScope/internal/graph"
	"github.com/swastik2828/CodeScope/internal/metrics"
	"github.com/swastik2828/CodeScope/internal/model"
	"github.com/swastik2828/CodeScope/internal/parser"
	"github.com/swastik2828/CodeScope/internal/report"
	"github.com/swastik2828/CodeScope/internal/scanner"
)

func main() {
	analyzeCmd := flag.NewFlagSet("analyze", flag.ExitOnError)
	formatFlag := analyzeCmd.String("format", "terminal", "Output format (terminal, json, html)")
	quietFlag := analyzeCmd.Bool("quiet", false, "Suppress output")
	configFlag := analyzeCmd.String("config", "", "Path to codescope.yaml")

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	if os.Args[1] == "analyze" {
		analyzeCmd.Parse(os.Args[2:])
		targetDir := "."
		if analyzeCmd.NArg() > 0 {
			targetDir = analyzeCmd.Arg(0)
		}

		if !*quietFlag {
			fmt.Println("CodeScope v0.1")
			fmt.Printf("Analyzing repository at %s...\n", targetDir)
			fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

			fmt.Print("✓ Discovering files\n")
			time.Sleep(50 * time.Millisecond) // Slight delay for UX polish
		}

		// --- PHASE 2: Scanner ---
		repoScanner := scanner.NewScanner(targetDir, *configFlag)
		repo, err := repoScanner.Scan()
		if err != nil {
			log.Fatalf("Analysis failed: %v", err)
		}

		if !*quietFlag {
			fmt.Print("✓ Detecting languages\n")
			fmt.Print("✓ Parsing source files\n")
		}

		// --- PHASE 3: Parser ---
		goParser := parser.NewGoParser()
		var parsedFilesPtrs []*model.ParsedFile
		var parsedFilesVals []model.ParsedFile

		// Extract AST data from Go files
		for _, f := range repo.Files {
			if f.Language == "Go" {
				parsed, err := goParser.Parse(f.Path)
				if err == nil && parsed != nil {
					parsedFilesPtrs = append(parsedFilesPtrs, parsed)
					parsedFilesVals = append(parsedFilesVals, *parsed)
				}
			}
		}

		if !*quietFlag {
			fmt.Print("✓ Building dependency graph\n")
		}

		// --- PHASE 4: Graph & Cycles ---
		g := graph.NewGraph()
		// Base module is left empty for MVP; could be read from go.mod later
		g.BuildFromFiles(parsedFilesPtrs, "")
		cycles := g.DetectCycles()

		// Manually count edges for dependency metrics
		totalDeps := 0
		for _, edges := range g.Edges {
			totalDeps += len(edges)
		}

		if !*quietFlag {
			fmt.Print("✓ Calculating metrics\n")
		}

		// --- PHASE 5: Metrics ---
		analysisResult := &model.AnalysisResult{
			RepositoryName: targetDir,
			Files:          parsedFilesVals,
			Languages:      repo.Languages,
			Cycles:         cycles,
		}

		metricsEngine := metrics.NewEngine(analysisResult)
		metricsEngine.Calculate()

		// Add our graph dependency count into the final metrics
		analysisResult.Metrics.TotalDependencies = totalDeps
		// Override total files to show all scanned files, not just parsed Go files
		analysisResult.Metrics.TotalFiles = len(repo.Files)

		if !*quietFlag {
			fmt.Print("✓ Detecting architecture patterns\n")
			fmt.Println("Analysis complete.")
			fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		}

		// --- PHASE 6: Reports ---
		if *formatFlag == "html" {
			if err := report.GenerateHTML(analysisResult, ".codescope/report"); err != nil {
				log.Printf("Failed to generate HTML: %v", err)
			}
		} else if *formatFlag == "json" {
			if err := report.GenerateJSON(analysisResult, ".codescope/report"); err != nil {
				log.Printf("Failed to generate JSON: %v", err)
			}
		}

		// --- Terminal Output ---
		if !*quietFlag {
			fmt.Printf("Repository       %s\n", targetDir)
			fmt.Printf("Files            %d\n", analysisResult.Metrics.TotalFiles)
			fmt.Printf("Languages        %d\n", len(analysisResult.Languages))
			fmt.Printf("Functions        %d\n", analysisResult.Metrics.TotalFunctions)
			fmt.Printf("Dependencies     %d\n", analysisResult.Metrics.TotalDependencies)
			fmt.Printf("Health           %d/100\n", analysisResult.Metrics.HealthScore)

			if len(cycles) > 0 {
				fmt.Printf("\n⚠ %d circular dependencies detected\n", len(cycles))
			}

			if *formatFlag == "html" {
				fmt.Printf("\nReport generated at .codescope/report/index.html\n")
			} else if *formatFlag == "json" {
				fmt.Printf("\nReport generated at .codescope/report/report.json\n")
			}
		}
	} else {
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage: codescope <command> [options]")
	fmt.Println("Commands:")
	fmt.Println("  analyze <dir>   Analyze a codebase directory")
}
