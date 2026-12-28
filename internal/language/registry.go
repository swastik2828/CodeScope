// Package language provides a concurrency-safe registry mapping language IDs, file extensions, and filenames to adapters.
package language

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

type Registry struct {
	mu           sync.RWMutex
	analyzers    map[string]Analyzer
	extensionMap map[string]string
	filenameMap  map[string]string
}

func NewRegistry() *Registry {
	return &Registry{
		analyzers:    make(map[string]Analyzer),
		extensionMap: make(map[string]string),
		filenameMap:  make(map[string]string),
	}
}

func normalizeExt(ext string) string {
	e := strings.ToLower(strings.TrimSpace(ext))
	if e != "" && !strings.HasPrefix(e, ".") {
		e = "." + e
	}
	return e
}

func (r *Registry) Register(analyzer Analyzer) error {
	if analyzer == nil {
		return fmt.Errorf("cannot register nil analyzer")
	}

	def := analyzer.Definitions()
	id := strings.ToLower(strings.TrimSpace(def.ID))
	if id == "" {
		return fmt.Errorf("analyzer language ID must not be empty")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.analyzers[id]; exists {
		return fmt.Errorf("analyzer for language %s already registered", id)
	}

	// Validate extensions and filenames before mutating state so failed registrations stay atomic.
	normalizedExts := make([]string, 0, len(def.Extensions))
	seenExts := make(map[string]struct{}, len(def.Extensions))
	for _, rawExt := range def.Extensions {
		ext := normalizeExt(rawExt)
		if ext == "" {
			continue
		}
		if _, dup := seenExts[ext]; dup {
			continue
		}
		if owner, exists := r.extensionMap[ext]; exists && owner != id {
			return fmt.Errorf("extension %s is already registered for language %s", ext, owner)
		}
		seenExts[ext] = struct{}{}
		normalizedExts = append(normalizedExts, ext)
	}

	normalizedNames := make([]string, 0, len(def.Filenames))
	seenNames := make(map[string]struct{}, len(def.Filenames))
	for _, rawName := range def.Filenames {
		fn := strings.ToLower(strings.TrimSpace(rawName))
		if fn == "" {
			continue
		}
		if _, dup := seenNames[fn]; dup {
			continue
		}
		if owner, exists := r.filenameMap[fn]; exists && owner != id {
			return fmt.Errorf("filename %s is already registered for language %s", fn, owner)
		}
		seenNames[fn] = struct{}{}
		normalizedNames = append(normalizedNames, fn)
	}

	r.analyzers[id] = analyzer
	for _, ext := range normalizedExts {
		r.extensionMap[ext] = id
	}
	for _, fn := range normalizedNames {
		r.filenameMap[fn] = id
	}

	return nil
}

func (r *Registry) Get(id string) (Analyzer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	analyzer, ok := r.analyzers[strings.ToLower(strings.TrimSpace(id))]
	return analyzer, ok
}

func (r *Registry) LookupByExtension(ext string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	langID, ok := r.extensionMap[normalizeExt(ext)]
	return langID, ok
}

func (r *Registry) LookupByFilename(filename string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	langID, ok := r.filenameMap[strings.ToLower(strings.TrimSpace(filename))]
	return langID, ok
}

func (r *Registry) GetByExtension(ext string) (Analyzer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	langID, ok := r.extensionMap[normalizeExt(ext)]
	if !ok {
		return nil, false
	}
	analyzer, ok := r.analyzers[langID]
	return analyzer, ok
}

func (r *Registry) GetByFilename(filename string) (Analyzer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	langID, ok := r.filenameMap[strings.ToLower(strings.TrimSpace(filename))]
	if !ok {
		return nil, false
	}
	analyzer, ok := r.analyzers[langID]
	return analyzer, ok
}

func (r *Registry) IsSupported(id string) bool {
	_, ok := r.Get(id)
	return ok
}

func (r *Registry) List() []LanguageDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	defs := make([]LanguageDefinition, 0, len(r.analyzers))
	for _, a := range r.analyzers {
		defs = append(defs, a.Definitions())
	}
	sort.Slice(defs, func(i, j int) bool {
		return defs[i].ID < defs[j].ID
	})
	return defs
}
