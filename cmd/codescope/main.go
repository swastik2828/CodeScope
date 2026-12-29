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
	if len(os.Args) < 2 {
		fmt.Println("Expected 'analyze' or 'report' subcommands")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "analyze":
		target, branch, ciMode, format, outDir, err := parseAnalyzeArgs(os.Args[2:])
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			fmt.Println("Usage: codescope analyze [flags] [path | github-repo]")
			fmt.Println("  Examples:")
			fmt.Println("    codescope analyze .")
			fmt.Println("    codescope analyze . --out ~/Downloads/codescope-report")
			fmt.Println("    codescope analyze https://github.com/owner/repo")
			fmt.Println("    codescope analyze github.com/owner/repo")
			fmt.Println("    codescope analyze owner/repo")
			os.Exit(1)
		}

		runAnalysis(target, branch, ciMode, format, outDir)
	case "report":
		// Handle report viewing logic
		fmt.Println("Opening latest report...")
	default:
		fmt.Println("Expected 'analyze' or 'report' subcommands")
		os.Exit(1)
	}
}

// parseAnalyzeArgs supports flags before or after the positional target and rejects ambiguous extra targets.
func parseAnalyzeArgs(args []string) (target, branch string, ciMode bool, format, outDir string, err error) {
	analyzeCmd := flag.NewFlagSet("analyze", flag.ContinueOnError)
	branchPtr := analyzeCmd.String("branch", "", "Branch to analyze (GitHub only; defaults to repo default branch or URL branch)")
	ciPtr := analyzeCmd.Bool("ci", false, "Enable CI mode with strict exit codes")
	formatPtr := analyzeCmd.String("format", "html", "Output format (json, html, html-single)")
	outPtr := analyzeCmd.String("out", "", "Local output directory for analysis.json and HTML report")
	analyzeCmd.StringVar(outPtr, "o", "", "Alias for --out")

	// Reorder so flags placed after the positional target are still parsed.
	var flagArgs, posArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			posArgs = append(posArgs, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flagArgs = append(flagArgs, arg)
			name := strings.TrimLeft(arg, "-")
			if !strings.Contains(name, "=") && name != "ci" && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
		} else {
			posArgs = append(posArgs, arg)
		}
	}

	if err := analyzeCmd.Parse(flagArgs); err != nil {
		return "", "", false, "", "", err
	}

	format = strings.ToLower(strings.TrimSpace(*formatPtr))
	if len(posArgs) > 1 {
		return "", "", false, "", "", fmt.Errorf("expected at most one target, got %d (%s). Pass '.' for the current folder OR a GitHub repo, not both", len(posArgs), strings.Join(posArgs, ", "))
	}

	target = "."
	if len(posArgs) == 1 && strings.TrimSpace(posArgs[0]) != "" {
		target = strings.TrimSpace(posArgs[0])
	}

	// Check format flag validity
	switch format {
	case "html", "html-single", "json":
	default:
		return "", "", false, "", "", fmt.Errorf("unsupported format %q (expected html, html-single, or json)", format)
	}

	return target, *branchPtr, *ciPtr, format, expandHomeDir(*outPtr), nil
}

func expandHomeDir(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func isGitHubRepoTarget(target string) bool {
	if target == "" || target == "." || target == ".." || strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") || strings.HasPrefix(target, "/") {
		return false
	}

	looksRemote := strings.Contains(target, "github.com") ||
		strings.HasPrefix(target, "git@github.com:") ||
		strings.HasPrefix(target, "https://") ||
		strings.HasPrefix(target, "http://") ||
		strings.Count(target, "/") == 1

	if !looksRemote {
		return false
	}

	if info, err := os.Stat(target); err == nil && info.IsDir() {
		return false
	}
	return true
}

func runAnalysis(target, branch string, ciMode bool, format, outDir string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var resolver source.Resolver

	isGitHubTarget := isGitHubRepoTarget(target)

	srcType := "local"
	if isGitHubTarget {
		srcType = "github"
		resolver = source.NewGitHubResolverWithBranch("", branch)
		if branch != "" {
			fmt.Printf("Resolving remote repository: %s (branch: %s)...\n", target, branch)
		} else {
			fmt.Printf("Resolving remote repository: %s...\n", target)
		}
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
	resolvedBranch := branch
	if b, ok := repo.Metadata["branch"]; ok && b != "" {
		resolvedBranch = b
	}
	srcMeta := model.SourceMetadata{
		Type:       srcType,
		Path:       repo.Path,
		Branch:     resolvedBranch,
		AnalyzedAt: time.Now().UTC(),
	}
	if srcType == "github" {
		srcMeta.Repository = target
	}
	analysisReport := analyzer.BuildReport(target, repo.Path, output, srcMeta)

	// 6. Generate Output
	fmt.Printf("Analysis complete. Preparing output in %s format...\n", format)
	customOut := outDir != ""
	outputDir := outDir
	if !customOut {
		outputDir = filepath.Join(".", ".codescope", "report")
	}
	singleFile := format == "html-single" || customOut

	if err := report.GenerateReportFiles(analysisReport, outputDir, singleFile, !customOut); err != nil {
		fmt.Printf("Error generating report: %v\n", err)
		os.Exit(1)
	}

	// 7. Print summary diagnostics
	printSummary(output, outputDir, !customOut)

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

func printSummary(output *analyzer.AnalysisOutput, outputDir string, mirrored bool) {
	fmt.Printf("\n--- Analysis Summary ---\n")
	fmt.Printf("Files discovered  : %d\n", output.Discovered)
	fmt.Printf("Files supported   : %d\n", output.SupportedFiles)
	fmt.Printf("Files analyzed    : %d\n", output.Analyzed)
	fmt.Printf("Files unsupported : %d\n", output.UnsupportedFiles)
	fmt.Printf("Files unknown     : %d\n", output.UnknownFiles)
	fmt.Printf("Files skipped     : %d\n", len(output.Skipped))
	fmt.Printf("Parse failures    : %d\n", len(output.Diagnostics))
	fmt.Printf("Duration          : %s\n", output.Duration.Round(time.Millisecond))
	if output.Partial {
		fmt.Printf("Status            : partial (some files failed, had warnings, or run was interrupted)\n")
	} else {
		fmt.Printf("Status            : complete\n")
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
		fmt.Printf("Languages         : %s\n", strings.Join(parts, ", "))
	}

	if len(output.Diagnostics) > 0 {
		fmt.Printf("Diagnostics:\n")
		limit := len(output.Diagnostics)
		if limit > 10 {
			limit = 10
		}
		for _, d := range output.Diagnostics[:limit] {
			loc := ""
			if d.Line > 0 {
				loc = fmt.Sprintf(":%d", d.Line)
				if d.Column > 0 {
					loc += fmt.Sprintf(":%d", d.Column)
				}
			}
			langTag := d.Language
			if langTag == "" {
				langTag = "unknown"
			}
			statusTag := d.Status
			if statusTag == "" {
				statusTag = d.Stage
			}
			fmt.Printf("  - [%s/%s] %s%s: %s\n", langTag, statusTag, d.Path, loc, d.Message)
		}
		if len(output.Diagnostics) > limit {
			fmt.Printf("  ... and %d more\n", len(output.Diagnostics)-limit)
		}
	}

	absOutDir, err := filepath.Abs(outputDir)
	if err != nil {
		absOutDir = outputDir
	}
	fmt.Printf("HTML report       : %s\n", filepath.Join(absOutDir, "index.html"))
	fmt.Printf("JSON report       : %s\n", filepath.Join(absOutDir, "analysis.json"))
	if mirrored {
		if absCodebase, err := filepath.Abs(filepath.Join(".", ".codebase", "index.html")); err == nil {
			fmt.Printf("Mirror report     : %s\n", absCodebase)
		}
	}
}
