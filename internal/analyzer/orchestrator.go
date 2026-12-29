// Package analyzer orchestrates concurrent multi-language parsing with bounded workers,
// per-file timeouts, resource limits, and structured diagnostics.
package analyzer

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
)

var (
	reErrLineCol = regexp.MustCompile(`at\s+(\d+):(\d+)`)
	reErrLine    = regexp.MustCompile(`(?:line\s+|:)(\d+)(?::(\d+))?`)
)

const (
	defaultFileTimeout = 30 * time.Second
	maxAllowedWorkers  = 64
	defaultMaxFileSize = 10 * 1024 * 1024 // 10 MiB
)

// FileDiagnostic captures a file-level error encountered during analysis.
type FileDiagnostic struct {
	Path     string `json:"path"`
	Language string `json:"language,omitempty"`
	Stage    string `json:"stage"`
	Category string `json:"category,omitempty"`
	Status   string `json:"status,omitempty"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Message  string `json:"message"`
	Err      error  `json:"-"`
}

// SkippedFile records a file that was not analyzed and why.
type SkippedFile struct {
	Path     string `json:"path"`
	Language string `json:"language,omitempty"`
	Category string `json:"category,omitempty"`
	Reason   string `json:"reason"`
}

// AnalysisOutput contains extracted IR alongside full run diagnostics.
type AnalysisOutput struct {
	Files             []*ir.File       `json:"files"`
	Diagnostics       []FileDiagnostic `json:"diagnostics,omitempty"`
	Skipped           []SkippedFile    `json:"skipped,omitempty"`
	LanguagesDetected map[string]int   `json:"languagesDetected,omitempty"`
	Discovered        int              `json:"discovered"`
	SupportedFiles    int              `json:"supportedFiles"`
	UnsupportedFiles  int              `json:"unsupportedFiles"`
	UnknownFiles      int              `json:"unknownFiles"`
	Analyzed          int              `json:"analyzed"`
	Partial           bool             `json:"partial"`
	Duration          time.Duration    `json:"duration"`
}

type fileOutcome struct {
	file        *ir.File
	detected    string
	supported   bool
	unsupported bool
	unknown     bool
	diagnostic  *FileDiagnostic
	skipped     *SkippedFile
}

type Orchestrator struct {
	registry    *language.Registry
	detector    *language.Detector
	workers     int
	timeout     time.Duration
	maxFileSize int64
}

func NewOrchestrator(registry *language.Registry, workers int, fileTimeout time.Duration) *Orchestrator {
	if workers <= 0 {
		workers = runtime.NumCPU()
		if workers < 1 {
			workers = 1
		}
	}
	if workers > maxAllowedWorkers {
		workers = maxAllowedWorkers
	}
	if fileTimeout <= 0 {
		fileTimeout = defaultFileTimeout
	}
	return &Orchestrator{
		registry:    registry,
		detector:    language.NewDetector(registry),
		workers:     workers,
		timeout:     fileTimeout,
		maxFileSize: defaultMaxFileSize,
	}
}

// SetMaxFileSize configures the maximum allowed file size in bytes (<= 0 disables the limit).
func (o *Orchestrator) SetMaxFileSize(bytes int64) {
	o.maxFileSize = bytes
}

// Analyze preserves backward compatibility by returning extracted IR files.
// Partial errors are returned only if the parent context is cancelled.
func (o *Orchestrator) Analyze(ctx context.Context, filePaths []string, fileProvider func(string) ([]byte, error)) ([]*ir.File, error) {
	out, err := o.AnalyzeWithReport(ctx, filePaths, fileProvider)
	if out == nil {
		return nil, err
	}
	return out.Files, err
}

// AnalyzeWithReport executes the multi-language pipeline and returns extracted IR plus diagnostics.
func (o *Orchestrator) AnalyzeWithReport(ctx context.Context, filePaths []string, fileProvider func(string) ([]byte, error)) (*AnalysisOutput, error) {
	start := time.Now()
	if ctx == nil {
		ctx = context.Background()
	}

	output := &AnalysisOutput{
		LanguagesDetected: make(map[string]int),
		Discovered:        len(filePaths),
	}

	if o.registry == nil || fileProvider == nil {
		output.Partial = true
		output.Duration = time.Since(start)
		return output, fmt.Errorf("orchestrator requires non-nil registry and fileProvider")
	}

	if len(filePaths) == 0 {
		output.Duration = time.Since(start)
		return output, ctx.Err()
	}

	workerCount := o.workers
	if workerCount <= 0 {
		workerCount = 1
	}
	if workerCount > len(filePaths) {
		workerCount = len(filePaths)
	}

	pathsCh := make(chan string)
	resultsCh := make(chan fileOutcome, workerCount)
	var wg sync.WaitGroup

	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range pathsCh {
				if err := ctx.Err(); err != nil {
					return
				}
				outcome := o.analyzeFile(ctx, path, fileProvider)
				select {
				case resultsCh <- outcome:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	go func() {
		defer close(pathsCh)
		for _, path := range filePaths {
			select {
			case pathsCh <- path:
			case <-ctx.Done():
				return
			}
		}
	}()

	go func() {
		wg.Wait()
		close(resultsCh)
	}()

	for outcome := range resultsCh {
		if outcome.detected != "" && outcome.detected != language.LanguageUnknown {
			output.LanguagesDetected[outcome.detected]++
		}
		if outcome.supported {
			output.SupportedFiles++
		}
		if outcome.unsupported {
			output.UnsupportedFiles++
		}
		if outcome.unknown {
			output.UnknownFiles++
		}
		if outcome.file != nil {
			output.Files = append(output.Files, outcome.file)
			if outcome.file.Partial {
				output.Partial = true
			}
		}
		if outcome.diagnostic != nil {
			output.Diagnostics = append(output.Diagnostics, *outcome.diagnostic)
			output.Partial = true
		}
		if outcome.skipped != nil {
			output.Skipped = append(output.Skipped, *outcome.skipped)
		}
	}

	// Deterministic ordering across runs.
	sort.Slice(output.Files, func(i, j int) bool {
		return output.Files[i].Path < output.Files[j].Path
	})
	sort.Slice(output.Diagnostics, func(i, j int) bool {
		return output.Diagnostics[i].Path < output.Diagnostics[j].Path
	})
	sort.Slice(output.Skipped, func(i, j int) bool {
		return output.Skipped[i].Path < output.Skipped[j].Path
	})

	output.Analyzed = len(output.Files)
	output.Duration = time.Since(start)

	if err := ctx.Err(); err != nil {
		output.Partial = true
		return output, err
	}

	return output, nil
}

func (o *Orchestrator) analyzeFile(ctx context.Context, path string, provider func(string) ([]byte, error)) fileOutcome {
	fileCtx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()

	if err := fileCtx.Err(); err != nil {
		return fileOutcome{
			diagnostic: &FileDiagnostic{
				Path:     path,
				Stage:    "timeout",
				Category: "timeout",
				Status:   "failed",
				Message:  err.Error(),
				Err:      err,
			},
		}
	}

	source, err := provider(path)
	if err != nil {
		return fileOutcome{
			diagnostic: &FileDiagnostic{
				Path:     path,
				Stage:    "read",
				Category: "io",
				Status:   "failed",
				Message:  fmt.Sprintf("read error: %v", err),
				Err:      err,
			},
		}
	}

	if o.maxFileSize > 0 && int64(len(source)) > o.maxFileSize {
		return fileOutcome{
			skipped: &SkippedFile{
				Path:     path,
				Category: "size_limit",
				Reason:   fmt.Sprintf("file size %d exceeds limit %d", len(source), o.maxFileSize),
			},
		}
	}

	detection := o.detector.Detect(path, source)
	if detection.LanguageID == language.LanguageUnknown {
		return fileOutcome{
			detected: detection.LanguageID,
			unknown:  true,
			skipped: &SkippedFile{
				Path:     path,
				Language: detection.LanguageID,
				Category: "unknown",
				Reason:   "unknown language",
			},
		}
	}

	langAnalyzer, ok := o.registry.Get(detection.LanguageID)
	if !ok {
		return fileOutcome{
			detected:    detection.LanguageID,
			unsupported: true,
			skipped: &SkippedFile{
				Path:     path,
				Language: detection.LanguageID,
				Category: "unsupported",
				Reason:   fmt.Sprintf("recognized language %q has no registered analyzer", detection.LanguageID),
			},
		}
	}

	if bytes.IndexByte(source, 0) >= 0 {
		return fileOutcome{
			detected:  detection.LanguageID,
			supported: true,
			diagnostic: &FileDiagnostic{
				Path:     path,
				Language: detection.LanguageID,
				Stage:    "decode",
				Category: "encoding",
				Status:   "skipped",
				Message:  "binary content detected (NUL byte); file skipped",
			},
			skipped: &SkippedFile{
				Path:     path,
				Language: detection.LanguageID,
				Category: "binary",
				Reason:   "binary content detected (NUL byte)",
			},
		}
	}

	var parsed *language.ParsedUnit
	if pa, ok := langAnalyzer.(language.PathAwareAnalyzer); ok {
		parsed, err = pa.ParseFile(fileCtx, path, source)
	} else {
		parsed, err = langAnalyzer.Parse(fileCtx, source)
	}
	if err != nil {
		stage := "parse"
		category := "syntax"
		if fileCtx.Err() != nil {
			stage = "timeout"
			category = "timeout"
		}
		lineNum, colNum := extractErrorLocation(err.Error())
		return fileOutcome{
			detected:  detection.LanguageID,
			supported: true,
			diagnostic: &FileDiagnostic{
				Path:     path,
				Language: detection.LanguageID,
				Stage:    stage,
				Category: category,
				Status:   "failed",
				Line:     lineNum,
				Column:   colNum,
				Message:  fmt.Sprintf("parse error: %v", err),
				Err:      err,
			},
		}
	}
	if parsed == nil {
		return fileOutcome{
			detected:  detection.LanguageID,
			supported: true,
			diagnostic: &FileDiagnostic{
				Path:     path,
				Language: detection.LanguageID,
				Stage:    "parse",
				Category: "internal",
				Status:   "failed",
				Message:  "adapter returned nil parsed unit",
			},
		}
	}
	parsed.Path = path

	irFile, err := langAnalyzer.Extract(fileCtx, parsed)
	if err != nil {
		stage := "extract"
		category := "internal"
		if fileCtx.Err() != nil {
			stage = "timeout"
			category = "timeout"
		}
		return fileOutcome{
			detected:  detection.LanguageID,
			supported: true,
			diagnostic: &FileDiagnostic{
				Path:     path,
				Language: detection.LanguageID,
				Stage:    stage,
				Category: category,
				Status:   "failed",
				Message:  fmt.Sprintf("extraction error: %v", err),
				Err:      err,
			},
		}
	}
	if irFile == nil {
		return fileOutcome{
			detected:  detection.LanguageID,
			supported: true,
			diagnostic: &FileDiagnostic{
				Path:     path,
				Language: detection.LanguageID,
				Stage:    "extract",
				Category: "internal",
				Status:   "failed",
				Message:  "adapter returned nil IR file",
			},
		}
	}

	irFile.Path = path
	if irFile.Language == "" {
		irFile.Language = detection.LanguageID
	}

	var diag *FileDiagnostic
	if !utf8.Valid(source) {
		irFile.Partial = true
		irFile.Diagnostics = append(irFile.Diagnostics, "file contains invalid UTF-8 byte sequences")
		diag = &FileDiagnostic{
			Path:     path,
			Language: detection.LanguageID,
			Stage:    "decode",
			Category: "encoding",
			Status:   "partial",
			Message:  "file contains invalid UTF-8 byte sequences",
		}
	}

	return fileOutcome{
		detected:   detection.LanguageID,
		supported:  true,
		file:       irFile,
		diagnostic: diag,
	}
}

func extractErrorLocation(msg string) (int, int) {
	if m := reErrLineCol.FindStringSubmatch(msg); len(m) == 3 {
		l, _ := strconv.Atoi(m[1])
		c, _ := strconv.Atoi(m[2])
		return l, c
	}
	if m := reErrLine.FindStringSubmatch(msg); len(m) >= 2 {
		l, _ := strconv.Atoi(m[1])
		c := 0
		if len(m) == 3 && m[2] != "" {
			c, _ = strconv.Atoi(m[2])
		}
		return l, c
	}
	return 0, 0
}
