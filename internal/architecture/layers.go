package architecture

import (
	"path"
	"sort"
	"strings"

	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/ir"
)

type conventionRule struct {
	layer    string
	dirTerms []string
	fileHint []string
	impHint  []string
}

var defaultLayerConventions = []conventionRule{
	{
		layer:    "testing",
		dirTerms: []string{"test", "tests", "testing", "__tests__", "spec", "fixtures", "testdata", "mocks"},
		fileHint: []string{"_test.go", "_test.py", ".test.", ".spec."},
	},
	{
		layer:    "presentation",
		dirTerms: []string{"presentation", "ui", "view", "views", "pages", "components", "frontend", "web", "templates", "screens"},
		fileHint: []string{".tsx", ".jsx", "view.", "page.", "component."},
		impHint:  []string{"react", "vue", "svelte", "angular", "html/template"},
	},
	{
		layer:    "api",
		dirTerms: []string{"api", "handler", "handlers", "controller", "controllers", "route", "routes", "router", "http", "grpc", "rest", "graphql", "transport", "endpoints", "cmd", "cli"},
		fileHint: []string{"handler", "controller", "router", "route", "endpoint"},
		impHint:  []string{"net/http", "gin", "fiber", "echo", "chi", "express", "fastify", "fastapi", "flask", "django"},
	},
	{
		layer:    "application",
		dirTerms: []string{"application", "app", "service", "services", "usecase", "usecases", "workflow", "orchestrator", "analyzer", "engine"},
		fileHint: []string{"service", "usecase", "orchestrator", "manager"},
	},
	{
		layer:    "domain",
		dirTerms: []string{"domain", "entity", "entities", "model", "models", "core", "ir", "aggregate", "valueobject", "schema"},
		fileHint: []string{"entity", "model", "domain", "schema"},
	},
	{
		layer:    "data",
		dirTerms: []string{"repository", "repositories", "repo", "repos", "dao", "store", "stores", "storage", "persistence", "data", "db", "database", "migrations", "sql"},
		fileHint: []string{"repository", "repo", "store", "dao", "migration"},
		impHint:  []string{"database/sql", "gorm", "pgx", "prisma", "mongoose", "sequelize", "sqlalchemy", "sqlite3", "psycopg"},
	},
	{
		layer:    "infrastructure",
		dirTerms: []string{"infrastructure", "infra", "adapter", "adapters", "client", "clients", "gateway", "gateways", "external", "provider", "providers", "queue", "cache", "source", "report", "logging", "telemetry", "metrics"},
		fileHint: []string{"adapter", "client", "gateway", "cache", "logger"},
	},
	{
		layer:    "config",
		dirTerms: []string{"config", "configs", "configuration", "settings", "env", "flags"},
		fileHint: []string{"config", "settings"},
	},
	{
		layer:    "utilities",
		dirTerms: []string{"util", "utils", "utility", "utilities", "helper", "helpers", "common", "shared", "lib", "pkg"},
		fileHint: []string{"util", "helper", "common"},
	},
}

// DetectLayers assigns architectural layers using user-defined configuration overrides
// first, then multi-signal conventions (directory names, file names, imports, declarations).
func DetectLayers(rg *ResolvedGraphs, cfg config.ArchitectureConfig) ([]LayerAssignment, []LayerSummary, map[string]LayerAssignment) {
	mods := make([]string, 0, len(rg.ModuleFiles))
	for m := range rg.ModuleFiles {
		mods = append(mods, m)
	}
	sort.Strings(mods)

	assignments := make([]LayerAssignment, 0, len(mods))
	byMod := make(map[string]LayerAssignment, len(mods))
	grouped := make(map[string][]string)

	for _, mod := range mods {
		mfiles := rg.ModuleFiles[mod]
		assignment := classifyModuleLayer(mod, mfiles, cfg.Layers)
		assignments = append(assignments, assignment)
		byMod[mod] = assignment
		grouped[assignment.Layer] = append(grouped[assignment.Layer], mod)
	}

	layerNames := make([]string, 0, len(grouped))
	for l := range grouped {
		layerNames = append(layerNames, l)
	}
	sort.Strings(layerNames)

	summaries := make([]LayerSummary, 0, len(layerNames))
	for _, l := range layerNames {
		list := grouped[l]
		sort.Strings(list)
		summaries = append(summaries, LayerSummary{
			Layer:   l,
			Modules: list,
			Count:   len(list),
		})
	}

	return assignments, summaries, byMod
}

func classifyModuleLayer(mod string, files []*ir.File, userLayers []config.LayerRule) LayerAssignment {
	// 1. Explicit user-defined layer rules always take precedence with confidence 1.0.
	for _, rule := range userLayers {
		for _, pat := range rule.Patterns {
			if matchGlob(pat, mod) {
				return LayerAssignment{
					Module:     mod,
					Layer:      strings.ToLower(strings.TrimSpace(rule.Name)),
					Confidence: 1.0,
					Source:     "config",
					Signals:    []string{"matched user pattern " + pat + " on module " + mod},
				}
			}
			for _, f := range files {
				if matchGlob(pat, f.Path) {
					return LayerAssignment{
						Module:     mod,
						Layer:      strings.ToLower(strings.TrimSpace(rule.Name)),
						Confidence: 1.0,
						Source:     "config",
						Signals:    []string{"matched user pattern " + pat + " on file " + f.Path},
					}
				}
			}
		}
	}

	// 2. Multi-signal convention inference.
	dirSegs := strings.Split(strings.ToLower(mod), "/")
	dirSet := make(map[string]bool, len(dirSegs))
	for _, seg := range dirSegs {
		dirSet[seg] = true
	}

	allTest := len(files) > 0
	for _, f := range files {
		if !isTestFile(f.Path) {
			allTest = false
			break
		}
	}
	if allTest {
		return LayerAssignment{
			Module:     mod,
			Layer:      "testing",
			Confidence: 0.95,
			Source:     "convention",
			Signals:    []string{"all files in module follow test naming/directory conventions"},
		}
	}

	type candidate struct {
		layer   string
		score   float64
		signals []string
	}
	best := candidate{layer: "unknown", score: 0}

	for _, conv := range defaultLayerConventions {
		score := 0.0
		var signals []string

		for _, term := range conv.dirTerms {
			if dirSet[term] {
				score += 0.65
				signals = append(signals, "directory segment '"+term+"'")
				break
			}
		}

		// Check file naming hints.
		fileHits := 0
		for _, f := range files {
			base := strings.ToLower(path.Base(f.Path))
			for _, hint := range conv.fileHint {
				if strings.Contains(base, hint) {
					fileHits++
					break
				}
			}
		}
		if len(files) > 0 && fileHits > 0 {
			ratio := float64(fileHits) / float64(len(files))
			score += 0.25 * ratio
			signals = append(signals, "file naming matches "+conv.layer+" conventions")
		}

		// Check import hints.
		for _, f := range files {
			hit := false
			for _, imp := range f.Imports {
				lowImp := strings.ToLower(imp.Source)
				for _, hint := range conv.impHint {
					if strings.Contains(lowImp, hint) {
						score += 0.20
						signals = append(signals, "import '"+imp.Source+"' suggests "+conv.layer)
						hit = true
						break
					}
				}
				if hit {
					break
				}
			}
			if hit {
				break
			}
		}

		// Structural declaration signal for domain layer (structs/interfaces/classes with few functions).
		if conv.layer == "domain" && len(files) > 0 {
			typeDecls := 0
			funcDecls := 0
			for _, f := range files {
				for _, s := range f.Symbols {
					switch s.Kind {
					case ir.KindStruct, ir.KindInterface, ir.KindClass, ir.KindEnum, ir.KindTypeAlias:
						typeDecls++
					case ir.KindFunction, ir.KindMethod:
						funcDecls++
					}
				}
			}
			if typeDecls >= 2 && typeDecls >= funcDecls {
				score += 0.15
				signals = append(signals, "type-heavy declarations suggest domain/model layer")
			}
		}

		if score > 0.95 {
			score = 0.95
		}
		if score > best.score || (score == best.score && conv.layer < best.layer && score > 0) {
			best = candidate{layer: conv.layer, score: round3(score), signals: signals}
		}
	}

	if best.score < 0.35 {
		return LayerAssignment{
			Module:     mod,
			Layer:      "unknown",
			Confidence: 0.0,
			Source:     "unknown",
		}
	}

	return LayerAssignment{
		Module:     mod,
		Layer:      best.layer,
		Confidence: best.score,
		Source:     "convention",
		Signals:    best.signals,
	}
}
