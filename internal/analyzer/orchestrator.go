// The Orchestrator processes the queue using bounded concurrency, validates file limits, applies detection, delegates to the appropriate adapter and enforces timeouts

package analyzer

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
)

type Orchestrator struct {
	registry *language.Registry
	detector  *language.Detector
	workers int
	timeout time.Duration
}


func NewOrchestrator(registry *language.Registry, workers int, fileTimeout time.Duration) *Orchestrator {
	return &Orchestrator{
		registry: registry,
		detector: language.NewDetector(registry),
		workers: workers,
		timeout: fileTimeout,
	}
}

func (o *Orchestrator) Analyze(ctx context.Context, filePaths []string, fileProvider func(string) ([]byte, error)) ([]*ir.File, error) {
	pathsCh := make(chan string, len(filePaths))
	resultsCh := make(chan *ir.File, len(filePaths))
	var wg sync.WaitGroup

	for i := 0; i < o.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range pathsCh {
				res, err := o.analyzeFile(ctx, path, fileProvider)
				if err == nil && res != nil {
					resultsCh <- res
				}
			}
		}()
	}

	for _, path := range filePaths {
		pathsCh <- path
	}
	close(pathsCh)

	go func ()  {
		wg.Wait()
		close(resultsCh)
	}()

	var irFiles []*ir.File
	for res := range resultsCh {
		irFiles = append(irFiles, res)
	}

	return irFiles, nil

}

func (o *Orchestrator) analyzeFile(ctx context.Context, path string, provider func(string) ([]byte, error)) (*ir.File, error) {
	fileCtx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()

	source, err := provider(path)
	if err != nil {
		return nil, fmt.Errorf("read error: %w", err)
	}

	detection := o.detector.Detect(path, source)
	if detection.LanguageID == "unknown" {
		return nil, nil
	}

	langAnalyzer, ok := o.registry.Get(detection.LanguageID)
	if !ok {
		return nil, fmt.Errorf("no analyzer registered for %s", detection.LanguageID)
	}

	parsed, err := langAnalyzer.Parse(fileCtx, source)
	if err != nil {
		return nil, fmt.Errorf("parse errorL %w", err)
	}

	irFile, err := langAnalyzer.Extract(fileCtx, parsed)
	if err != nil {
		return nil, fmt.Errorf("extraction error: %w", err)
	}

	irFile.Path = path
	return irFile, nil
}