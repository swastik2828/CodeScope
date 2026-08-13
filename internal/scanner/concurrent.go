package scanner

import (
	"context"
	"runtime"
	"sync"

	"github.com/swastik2828/CodeScope/internal/model"
)

type FileTask struct {
	Path    string
	Content string
}

type ScanResult struct {
	FileNode model.FileNode
	Error    error
}

// ConcurrentScanner manages a bounded worker pool for parsing files.
type ConcurrentScanner struct {
	Workers int
}

func NewConcurrentScanner(workers int) *ConcurrentScanner {
	if workers <= 0 {
		workers = runtime.NumCPU() // Default to number of available CPU cores
	}
	return &ConcurrentScanner{Workers: workers}
}

func (cs *ConcurrentScanner) Run(ctx context.Context, tasks <-chan FileTask) <-chan ScanResult {
	results := make(chan ScanResult)
	var wg sync.WaitGroup

	// Launch bounded workers
	for i := 0; i < cs.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range tasks {
				// 1. Check Cache (Phase 8 addition)
				// 2. Parse file to AST
				// 3. Extract metrics and symbols
				
				// Stubbed processing:
				node := model.FileNode{
					Path: task.Path,
					// Populated by actual parser...
				}

				select {
				case results <- ScanResult{FileNode: node}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	// Close results channel when all workers finish
	go func() {
		wg.Wait()
		close(results)
	}()

	return results
}