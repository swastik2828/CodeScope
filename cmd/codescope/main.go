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
		fmt.Println("Expected 'analyze', 'architecture', or 'report' subcommands")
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

		runAnalysis(target, branch, ciMode, format, outDir, "", "")
	case "architecture":
		if err := runArchitectureCommand(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "report":
		fmt.Println("Opening latest report...")
	default:
		fmt.Println("Expected 'analyze', 'architecture', or 'report' subcommands")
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

	flagArgs, posArgs := reorderFlagArgs(args, map[string]bool{"ci": true})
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

	switch format {
	case "html", "html-single", "json":
	default:
		return "", "", false, "", "", fmt.Errorf("unsupported format %q (expected html, html-single, or json)", format)
	}

	return target, *branchPtr, *ciPtr, format, expandHomeDir(*outPtr), nil
}

// reorderFlagArgs moves flags before positional arguments so flags placed after a target are parsed.
func reorderFlagArgs(args []string, boolFlags map[string]bool) (flagArgs, posArgs []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			posArgs = append(posArgs, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flagArgs = append(flagArgs, arg)
			name := strings.TrimLeft(arg, "-")
			if !strings.Contains(name, "=") && !boolFlags[name] && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
		} else {
			posArgs = append(posArgs, arg)
		}
	}
	return flagArgs, posArgs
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

func loadRepoConfig(explicitPath, repoRoot string) (*config.Config, error) {
	if explicitPath != "" {
		return config.LoadConfig(explicitPath)
	}
	if repoRoot != "" {
		candidate := filepath.Join(repoRoot, ".codescope.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return config.LoadConfig(candidate)
		}
	}
	return config.LoadConfig(".codescope.yaml")
}

func executePipeline(ctx context.Context, target, branch, configPath string) (*analyzer.AnalysisOutput, model.AnalysisReport, *config.Config, error) {
	preCfg := config.DefaultConfig()
	if configPath != "" {
		if loaded, err := config.LoadConfig(configPath); err == nil {
			preCfg = loaded
		} else {
			return nil, model.AnalysisReport{}, nil, err
		}
	} else if loaded, err := config.LoadConfig(".codescope.yaml"); err == nil {
		preCfg = loaded
	}

	var resolver source.Resolver
	srcType := "local"
	if isGitHubRepoTarget(target) {
		srcType = "github"
		gh := source.NewGitHubResolverWithBranch("", branch)
		gh.Limits = preCfg.Limits
		resolver = gh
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
		return nil, model.AnalysisReport{}, nil, fmt.Errorf("error resolving repository: %w", err)
	}
	defer repo.Cleanup()

	cfg, err := loadRepoConfig(configPath, repo.Path)
	if err != nil {
		return nil, model.AnalysisReport{}, nil, fmt.Errorf("error loading config: %w", err)
	}

	registry, err := analyzer.NewDefaultRegistry()
	if err != nil {
		return nil, model.AnalysisReport{}, nil, fmt.Errorf("error initializing language registry: %w", err)
	}

	fmt.Println("Scanning repository structure...")
	var filePaths []string
	var totalBytes int64
	maxFiles := cfg.Limits.MaxFiles
	maxRepoSize := cfg.Limits.MaxRepositorySize
	maxFileSize := cfg.Limits.MaxFileSize

	combinedIgnores := append([]string(nil), cfg.Ignore...)
	combinedIgnores = append(combinedIgnores, cfg.Architecture.ExcludeDirs...)
	combinedIgnores = append(combinedIgnores, cfg.Architecture.ExcludeFiles...)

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
			if scanner.IsIgnored(cleanPath, combinedIgnores) {
				return filepath.SkipDir
			}
			return nil
		}

		if scanner.IsIgnored(cleanPath, combinedIgnores) {
			return nil
		}

		if maxFiles > 0 && len(filePaths) >= maxFiles {
			fmt.Printf("Warning: Reached max file limit (%d); remaining files skipped.\n", maxFiles)
			return filepath.SkipAll
		}

		if maxFileSize > 0 && info.Size() > maxFileSize {
			fmt.Printf("Warning: Skipping %s (%d bytes exceeds max_file_size %d).\n", cleanPath, info.Size(), maxFileSize)
			return nil
		}

		if maxRepoSize > 0 {
			totalBytes += info.Size()
			if totalBytes > maxRepoSize {
				fmt.Printf("Warning: Reached max repository size limit (%d bytes); remaining files skipped.\n", maxRepoSize)
				return filepath.SkipAll
			}
		}

		filePaths = append(filePaths, cleanPath)
		return nil
	})
	if walkErr != nil {
		return nil, model.AnalysisReport{}, nil, fmt.Errorf("error scanning repository: %w", walkErr)
	}

	orch := analyzer.NewOrchestrator(registry, cfg.Limits.Workers, 30*time.Second)
	if maxFileSize > 0 {
		orch.SetMaxFileSize(maxFileSize)
	}

	// Stat before reading so oversized files never allocate memory unnecessarily.
	fileProvider := func(relPath string) ([]byte, error) {
		fullPath := filepath.Join(repo.Path, filepath.FromSlash(relPath))
		if maxFileSize > 0 {
			info, err := os.Lstat(fullPath)
			if err != nil {
				return nil, err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("refusing to read symlink %s", relPath)
			}
			if info.Size() > maxFileSize {
				return nil, fmt.Errorf("file size %d exceeds limit %d", info.Size(), maxFileSize)
			}
		}
		return os.ReadFile(fullPath)
	}

	output, orchErr := orch.AnalyzeWithReport(ctx, filePaths, fileProvider)
	if orchErr != nil {
		fmt.Printf("Warning: Analysis ended with error: %v\n", orchErr)
	}

	fmt.Println("Calculating metrics, architecture graph, and health score...")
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

	analysisReport := analyzer.BuildReportWithConfig(ctx, target, repo.Path, output, srcMeta, cfg.Architecture)
	return output, analysisReport, cfg, nil
}

func runAnalysis(target, branch string, ciMode bool, format, outDir, configPath, saveBaselinePath string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	output, analysisReport, cfg, err := executePipeline(ctx, target, branch, configPath)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Analysis complete. Preparing output in %s format...\n", format)
	customOut := outDir != ""
	outputDir := outDir
	if !customOut {
		outputDir = filepath.Join(".", ".codescope", "report")
	}

	if format == "json" {
		if err := report.GenerateJSONOnly(analysisReport, outputDir); err != nil {
			fmt.Printf("Error generating JSON report: %v\n", err)
			os.Exit(1)
		}
	} else {
		singleFile := format == "html-single" || customOut
		if err := report.GenerateReportFiles(analysisReport, outputDir, singleFile, !customOut); err != nil {
			fmt.Printf("Error generating report: %v\n", err)
			os.Exit(1)
		}
	}

	if saveBaselinePath != "" && analysisReport.Architecture != nil {
		if err := saveArchBaseline(saveBaselinePath, analysisReport.Architecture); err != nil {
			fmt.Printf("Error saving baseline: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Baseline saved    : %s\n", saveBaselinePath)
	}

	printSummary(output, outputDir, !customOut && format != "json", format == "json")

	if ciMode {
		gate := cfg.QualityGate
		if gate.MinimumHealth == 0 {
			gate.MinimumHealth = 80
		}
		if err := analyzer.EvaluateQualityGate(&analysisReport, gate); err != nil {
			fmt.Printf("CI Quality Gate Failed: %v\n", err)
			os.Exit(2)
		}
		fmt.Println("CI Quality Gate Passed.")
	}
}

func printSummary(output *analyzer.AnalysisOutput, outputDir string, mirrored, jsonOnly bool) {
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
	if !jsonOnly {
		fmt.Printf("HTML report       : %s\n", filepath.Join(absOutDir, "index.html"))
	}
	fmt.Printf("JSON report       : %s\n", filepath.Join(absOutDir, "analysis.json"))
	if mirrored {
		if absCodebase, err := filepath.Abs(filepath.Join(".", ".codebase", "index.html")); err == nil {
			fmt.Printf("Mirror report     : %s\n", absCodebase)
		}
	}
}
