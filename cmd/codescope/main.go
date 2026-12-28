package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/swastik2828/CodeScope/internal/analyzer"
	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/model"
	"github.com/swastik2828/CodeScope/internal/report"
	"github.com/swastik2828/CodeScope/internal/scanner"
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	srcType := "local"
	if isGitHubTarget {
		srcType = "github"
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
		cfg = &config.Config{
			Ignore: []string{".git", "node_modules", "vendor", "dist", "build"},
		}
	}

	// 2. Register supported language adapters
	registry, err := analyzer.NewDefaultRegistry()
	if err != nil {
		fmt.Printf("Error initializing language registry: %v\n", err)
		os.Exit(1)
	}

	// 3. Discover repository files (respecting ignore rules, symlinks, and max file count)
	fmt.Println("Scanning repository structure...")
	var filePaths []string
	var maxFiles int
	if cfg != nil {
		maxFiles = cfg.Limits.MaxFiles
	}

	walkErr := filepath.Walk(repo.Path, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}

		// Never follow symlinks outside the repository root.
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}

		relPath, err := filepath.Rel(repo.Path, path)
		if err != nil {
			return nil
		}
		cleanPath := filepath.ToSlash(relPath)
		if cleanPath == "." {
			return nil
		}

		if info.IsDir() {
			if scanner.IsIgnored(cleanPath, cfg.Ignore) {
				return filepath.SkipDir
			}
			return nil
		}

		if scanner.IsIgnored(cleanPath, cfg.Ignore) {
			return nil
		}

		if maxFiles > 0 && len(filePaths) >= maxFiles {
			fmt.Printf("Warning: Reached max file limit (%d); remaining files skipped.\n", maxFiles)
			return filepath.SkipAll
		}

		filePaths = append(filePaths, cleanPath)
		return nil
	})
	if walkErr != nil {
		fmt.Printf("Error scanning repository: %v\n", walkErr)
		os.Exit(1)
	}

	// 4. Run the unified multi-language orchestrator
	workers := 0
	var maxFileSize int64
	if cfg != nil {
		workers = cfg.Limits.Workers
		maxFileSize = cfg.Limits.MaxFileSize
	}

	orch := analyzer.NewOrchestrator(registry, workers, 30*time.Second)
	if maxFileSize > 0 {
		orch.SetMaxFileSize(maxFileSize)
	}

	fileProvider := func(relPath string) ([]byte, error) {
		fullPath := filepath.Join(repo.Path, filepath.FromSlash(relPath))
		return os.ReadFile(fullPath)
	}

	output, orchErr := orch.AnalyzeWithReport(ctx, filePaths, fileProvider)
	if orchErr != nil {
		fmt.Printf("Warning: Analysis ended with error: %v\n", orchErr)
	}

	// 5. Build backward-compatible AnalysisReport
	fmt.Println("Calculating metrics and health score...")
	srcMeta := model.SourceMetadata{
		Type:       srcType,
		Path:       repo.Path,
		Branch:     branch,
		AnalyzedAt: time.Now().UTC(),
	}
	if srcType == "github" {
		srcMeta.Repository = target
	}
	analysisReport := analyzer.BuildReport(target, repo.Path, output, srcMeta)

	// 6. Generate Output
	fmt.Printf("Analysis complete. Preparing output in %s format...\n", format)
	outputDir := filepath.Join(".", ".codescope", "report")
	singleFile := format == "html-single"

	if err := report.GenerateViewer(analysisReport, outputDir, singleFile); err != nil {
		fmt.Printf("Error generating report: %v\n", err)
		os.Exit(1)
	}

	// 7. Print summary diagnostics
	printSummary(output, outputDir)

	if ciMode {
		minHealth := 80
		if cfg != nil && cfg.QualityGate.MinimumHealth > 0 {
			minHealth = cfg.QualityGate.MinimumHealth
		}
		if analysisReport.Health.Overall < minHealth {
			fmt.Printf("CI Quality Gate Failed: Health score %d is below threshold (%d).\n", analysisReport.Health.Overall, minHealth)
			os.Exit(2)
		}
		fmt.Println("CI Quality Gate Passed.")
	}
}

func printSummary(output *analyzer.AnalysisOutput, outputDir string) {
	fmt.Printf("\n--- Analysis Summary ---\n")
	fmt.Printf("Files discovered : %d\n", output.Discovered)
	fmt.Printf("Files analyzed   : %d\n", output.Analyzed)
	fmt.Printf("Files skipped    : %d\n", len(output.Skipped))
	fmt.Printf("Parse failures   : %d\n", len(output.Diagnostics))
	fmt.Printf("Duration         : %s\n", output.Duration.Round(time.Millisecond))
	if output.Partial {
		fmt.Printf("Status           : partial (some files failed or run was interrupted)\n")
	} else {
		fmt.Printf("Status           : complete\n")
	}

	if len(output.LanguagesDetected) > 0 {
		langs := make([]string, 0, len(output.LanguagesDetected))
		for lang := range output.LanguagesDetected {
			langs = append(langs, lang)
		}
		sort.Strings(langs)
		var parts []string
		for _, lang := range langs {
			parts = append(parts, fmt.Sprintf("%s (%d)", lang, output.LanguagesDetected[lang]))
		}
		fmt.Printf("Languages        : %s\n", strings.Join(parts, ", "))
	}

	if len(output.Diagnostics) > 0 {
		fmt.Printf("Diagnostics:\n")
		limit := len(output.Diagnostics)
		if limit > 10 {
			limit = 10
		}
		for _, d := range output.Diagnostics[:limit] {
			fmt.Printf("  - [%s] %s: %s\n", d.Stage, d.Path, d.Message)
		}
		if len(output.Diagnostics) > limit {
			fmt.Printf("  ... and %d more\n", len(output.Diagnostics)-limit)
		}
	}

	fmt.Printf("Report location  : %s/index.html and .codebase/index.html\n", outputDir)
}
