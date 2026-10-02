// THis component provides a concurrent-safe registry to map file extensions and IDs to their respective language adaters

package language

import (
	"fmt"
	"strings"
	"sync"
)

type Registry struct {
	mu sync.RWMutex
	analyzers map[string]Analyzer
	extensionMap map[string]string
	filenameMap map[string]string
}

func NewRegistry() *Registry {
	return &Registry{
		analyzers: make(map[string]Analyzer),
		extensionMap: make(map[string]string),
		filenameMap: make(map[string]string),
	}
}

func (r *Registry) Register(analyzer Analyzer) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	def := analyzer.Definitions()
	if _, exists := r.analyzers[def.ID]; exists {
		return fmt.Errorf("analyzer for language %s already registered", def.ID)
	}

	r.analyzers[def.ID] = analyzer

	for _, ext := range def.Extensions {
		r.extensionMap[strings.ToLower(ext)] = def.ID
	}
	for _, fn := range def.Filenames {
		r.filenameMap[strings.ToLower(fn)] = def.ID
	}

	return nil
}

func (r *Registry) Get(id string) (Analyzer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	analyzer, ok := r.analyzers[id]
	return analyzer, ok
}
