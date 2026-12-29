package architecture

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/ir"
)

func TestMultiFileGoPackageHasNoFalseCycle(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/pkgtest\n\ngo 1.26\n"), 0644)

	files := []*ir.File{
		{Path: "pkg/a.go", Language: "go", Package: "pkg", Lines: ir.LineMetrics{Total: 20}, Imports: []ir.Import{{Source: "fmt"}}},
		{Path: "pkg/b.go", Language: "go", Package: "pkg", Lines: ir.LineMetrics{Total: 30}, Imports: []ir.Import{{Source: "strings"}}},
		{Path: "pkg/c.go", Language: "go", Package: "pkg", Lines: ir.LineMetrics{Total: 25}},
		{Path: "cmd/app/main.go", Language: "go", Package: "main", Lines: ir.LineMetrics{Total: 15}, Imports: []ir.Import{{Source: "example.com/pkgtest/pkg"}}},
	}

	rep, err := NewEngine().Analyze(context.Background(), AnalyzeInput{
		Project: "pkgtest", RepoRoot: dir, Files: files,
		DiscoveredFiles: 4, SupportedFiles: 4, Config: config.DefaultConfig().Architecture,
	})
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}
	if len(rep.Cycles) != 0 {
		t.Fatalf("expected 0 cycles for multi-file Go package, got %+v", rep.Cycles)
	}
	if rep.GraphSummary.InternalDependencies != 3 {
		t.Errorf("expected 3 internal file edges from main.go to pkg/{a,b,c}.go, got %d", rep.GraphSummary.InternalDependencies)
	}
	if rep.GraphSummary.StdlibDependencies != 2 {
		t.Errorf("expected 2 stdlib edges (fmt, strings), got %d", rep.GraphSummary.StdlibDependencies)
	}
}

func TestDependencyClassificationAcrossLanguages(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/demo\n"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(`{
		"compilerOptions": {
			"baseUrl": ".",
			"paths": { "@lib/*": ["web/lib/*"] }
		}
	}`), 0644)

	files := []*ir.File{
		{
			Path: "svc/s.go", Language: "go", Package: "svc",
			Imports: []ir.Import{
				{Source: "fmt"},                                 // stdlib
				{Source: "github.com/pkg/errors"},               // external
				{Source: "example.com/demo/model"},              // internal
				{Source: "example.com/demo/does_not_exist"},     // unresolved
			},
		},
		{Path: "model/m.go", Language: "go", Package: "model"},
		{
			Path: "web/app.ts", Language: "typescript",
			Imports: []ir.Import{
				{Source: "node:fs"},                             // stdlib
				{Source: "react"},                               // external
				{Source: "@lib/util"},                           // internal via tsconfig alias
				{Source: "https://cdn.example.com/mod.js"},      // unsupported
			},
		},
		{Path: "web/lib/util.ts", Language: "typescript"},
		{
			Path: "py/app.py", Language: "python",
			Imports: []ir.Import{
				{Source: "os"},                                  // stdlib
				{Source: "requests"},                            // external
				{Source: ".helper"},                             // internal
				{Source: ".missing"},                            // unresolved
			},
		},
		{Path: "py/helper.py", Language: "python"},
	}

	rg := ResolveDependencies(dir, files)
	if rg.Summary.InternalDependencies != 3 {
		t.Errorf("InternalDependencies = %d; want 3", rg.Summary.InternalDependencies)
	}
	if rg.Summary.StdlibDependencies != 3 {
		t.Errorf("StdlibDependencies = %d; want 3", rg.Summary.StdlibDependencies)
	}
	if rg.Summary.ExternalDependencies != 3 {
		t.Errorf("ExternalDependencies = %d; want 3", rg.Summary.ExternalDependencies)
	}
	if rg.Summary.UnresolvedDependencies != 2 {
		t.Errorf("UnresolvedDependencies = %d; want 2", rg.Summary.UnresolvedDependencies)
	}
	if rg.Summary.UnsupportedDeps != 1 {
		t.Errorf("UnsupportedDeps = %d; want 1", rg.Summary.UnsupportedDeps)
	}
}

func TestCycleDetectionDeterminismAndIndirectCycles(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/cyc\n"), 0644)

	files := []*ir.File{
		{Path: "a/a.go", Language: "go", Package: "a", Imports: []ir.Import{{Source: "example.com/cyc/b"}}},
		{Path: "b/b.go", Language: "go", Package: "b", Imports: []ir.Import{{Source: "example.com/cyc/c"}}},
		{Path: "c/c.go", Language: "go", Package: "c", Imports: []ir.Import{{Source: "example.com/cyc/a"}}},
		{Path: "d/d.go", Language: "go", Package: "d", Imports: []ir.Import{{Source: "example.com/cyc/a"}}},
		{Path: "e/e.go", Language: "go", Package: "e", Imports: []ir.Import{{Source: "example.com/cyc/ext_missing"}}},
	}

	fixedTime := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	eng := NewEngine()
	in := AnalyzeInput{
		Project: "cyc", RepoRoot: dir, Files: files,
		DiscoveredFiles: 5, SupportedFiles: 5,
		Config: config.DefaultConfig().Architecture, Now: fixedTime,
	}

	r1, err := eng.Analyze(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := eng.Analyze(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}

	b1, _ := json.Marshal(r1)
	b2, _ := json.Marshal(r2)
	if string(b1) != string(b2) {
		t.Fatalf("expected byte-identical deterministic JSON output across runs")
	}

	// Must report exactly 1 module cycle (a,b,c) and 1 file cycle (a/a.go,b/b.go,c/c.go).
	modCycles, fileCycles := 0, 0
	for _, c := range r1.Cycles {
		if c.Scope == "module" {
			modCycles++
			if c.NodeCount != 3 || c.InternalEdgeCount != 3 {
				t.Errorf("unexpected module cycle metrics: %+v", c)
			}
			if len(c.RepresentativePath) != 4 || c.RepresentativePath[0] != c.RepresentativePath[3] {
				t.Errorf("expected closed 4-node cycle path, got %v", c.RepresentativePath)
			}
		} else {
			fileCycles++
		}
	}
	if modCycles != 1 || fileCycles != 1 {
		t.Errorf("expected 1 module cycle and 1 file cycle, got mod=%d file=%d", modCycles, fileCycles)
	}
}

func TestCouplingInstabilitySafeZeroDivision(t *testing.T) {
	files := []*ir.File{
		{Path: "iso/only.py", Language: "python", Symbols: []ir.Symbol{{Name: "f", Kind: ir.KindFunction}}},
		{Path: "src/a.js", Language: "javascript", Imports: []ir.Import{{Source: "../lib/b.js"}}},
		{Path: "lib/b.js", Language: "javascript"},
	}

	rg := ResolveDependencies("", files)
	coup, _ := ComputeCoupling(rg, config.DefaultConfig().Architecture.CouplingThresholds)
	byMod := map[string]CouplingMetrics{}
	for _, c := range coup {
		byMod[c.Module] = c
	}

	if byMod["iso"].Instability != nil || byMod["iso"].InstabilityStatus != "undefined" {
		t.Errorf("expected undefined instability for Ca=Ce=0 module, got %+v", byMod["iso"])
	}
	if byMod["src"].Instability == nil || *byMod["src"].Instability != 1.0 {
		t.Errorf("expected Instability=1.0 for src (Ca=0,Ce=1), got %+v", byMod["src"])
	}
	if byMod["lib"].Instability == nil || *byMod["lib"].Instability != 0.0 {
		t.Errorf("expected Instability=0.0 for lib (Ca=1,Ce=0), got %+v", byMod["lib"])
	}
}

func TestLayeredArchitectureValidAndViolated(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/clean\n"), 0644)

	cfg := config.DefaultConfig().Architecture
	cfg.Layers = []config.LayerRule{
		{Name: "presentation", Patterns: []string{"presentation", "presentation/**"}},
		{Name: "application", Patterns: []string{"application", "application/**"}},
		{Name: "domain", Patterns: []string{"domain", "domain/**"}},
		{Name: "infrastructure", Patterns: []string{"infrastructure", "infrastructure/**"}},
	}
	cfg.DependencyRules = []config.DependencyRule{
		{From: "presentation", MayDependOn: []string{"application", "domain"}},
		{From: "application", MayDependOn: []string{"domain", "infrastructure"}},
		{From: "domain", MayDependOn: []string{}},
		{From: "infrastructure", MayDependOn: []string{"domain"}},
	}

	// Valid layered dependencies: presentation -> application -> domain <- infrastructure.
	validFiles := []*ir.File{
		{Path: "presentation/handler.go", Language: "go", Package: "presentation", Imports: []ir.Import{{Source: "example.com/clean/application"}}},
		{Path: "application/service.go", Language: "go", Package: "application", Imports: []ir.Import{{Source: "example.com/clean/domain"}, {Source: "example.com/clean/infrastructure"}}},
		{Path: "domain/entity.go", Language: "go", Package: "domain"},
		{Path: "infrastructure/repository.go", Language: "go", Package: "infrastructure", Imports: []ir.Import{{Source: "example.com/clean/domain"}}},
	}

	validRep, err := NewEngine().Analyze(context.Background(), AnalyzeInput{
		Project: "clean", RepoRoot: dir, Files: validFiles,
		DiscoveredFiles: 4, SupportedFiles: 4, Config: cfg,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(validRep.Violations) != 0 {
		t.Fatalf("expected 0 violations in valid layered architecture, got %+v", validRep.Violations)
	}

	// Intentionally introduce domain -> presentation and presentation -> infrastructure violations.
	badFiles := []*ir.File{
		{Path: "presentation/handler.go", Language: "go", Package: "presentation", Imports: []ir.Import{{Source: "example.com/clean/infrastructure"}}},
		{Path: "application/service.go", Language: "go", Package: "application", Imports: []ir.Import{{Source: "example.com/clean/domain"}}},
		{Path: "domain/entity.go", Language: "go", Package: "domain", Imports: []ir.Import{{Source: "example.com/clean/presentation"}}},
		{Path: "infrastructure/repository.go", Language: "go", Package: "infrastructure"},
	}

	badRep, err := NewEngine().Analyze(context.Background(), AnalyzeInput{
		Project: "bad", RepoRoot: dir, Files: badFiles,
		DiscoveredFiles: 4, SupportedFiles: 4, Config: cfg,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(badRep.Violations) < 2 {
		t.Fatalf("expected >= 2 dependency_rules violations, got %+v", badRep.Violations)
	}
	if badRep.ArchitectureHealth.Score >= validRep.ArchitectureHealth.Score {
		t.Errorf("expected violated architecture health (%d) < valid architecture health (%d)",
			badRep.ArchitectureHealth.Score, validRep.ArchitectureHealth.Score)
	}
}

func TestForbiddenImportAndCoverageCap(t *testing.T) {
	cfg := config.DefaultConfig().Architecture
	cfg.ForbiddenImports = []config.ForbiddenImport{
		{From: "domain/**", Target: "database/*", Reason: "domain must remain DB-agnostic", Severity: "critical"},
	}

	files := []*ir.File{
		{Path: "domain/user.go", Language: "go", Package: "domain", Imports: []ir.Import{{Source: "database/sql"}}},
	}

	rep, err := NewEngine().Analyze(context.Background(), AnalyzeInput{
		Project: "sparse", Files: files,
		DiscoveredFiles: 10, SupportedFiles: 10, FailedFiles: 9,
		Config: cfg,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Violations) != 1 || rep.Violations[0].Severity != SeverityCritical {
		t.Fatalf("expected 1 critical forbidden import violation, got %+v", rep.Violations)
	}
	if rep.ArchitectureHealth.Score > 60 {
		t.Errorf("expected health score capped <= 60 when file coverage is 0.10, got %d", rep.ArchitectureHealth.Score)
	}
	if rep.Coverage.Confidence != ConfidenceLow {
		t.Errorf("expected Low confidence on 10%% file coverage, got %s", rep.Coverage.Confidence)
	}
}

func TestIsolatedComponentsAndEntryPoints(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/iso\n"), 0644)

	files := []*ir.File{
		{Path: "cmd/app/main.go", Language: "go", Package: "main", Imports: []ir.Import{{Source: "example.com/iso/used"}}},
		{Path: "used/u.go", Language: "go", Package: "used"},
		{Path: "orphan/o.go", Language: "go", Package: "orphan"},
		{Path: "used/u_test.go", Language: "go", Package: "used"},
	}

	rep, err := NewEngine().Analyze(context.Background(), AnalyzeInput{
		Project: "iso", RepoRoot: dir, Files: files,
		DiscoveredFiles: 4, SupportedFiles: 4, Config: config.DefaultConfig().Architecture,
	})
	if err != nil {
		t.Fatal(err)
	}

	labels := map[string]string{}
	for _, iso := range rep.IsolatedComponents {
		labels[iso.Module] = iso.Label
	}
	if labels["cmd/app"] != "entry_point" {
		t.Errorf("expected cmd/app labeled entry_point, got %q", labels["cmd/app"])
	}
	if labels["orphan"] != "isolated" {
		t.Errorf("expected orphan labeled isolated, got %q", labels["orphan"])
	}
	if _, flagged := labels["used"]; flagged {
		t.Errorf("used module should not be flagged isolated, got %q", labels["used"])
	}
}

func TestBaselineSaveLoadAndCompare(t *testing.T) {
	tmp := t.TempDir()
	basePath := filepath.Join(tmp, "baseline.json")

	b1 := &Baseline{
		SchemaVersion: SchemaVersion,
		Project:       "demo",
		HealthScore:   82,
		CycleIDs:      []string{"cycle-old"},
		ViolationIDs:  []string{"viol-fixed"},
		Coupling: map[string]CouplingSnapshot{
			"svc": {Ca: 1, Ce: 2},
		},
	}
	if err := SaveBaseline(basePath, b1); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadBaseline(basePath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.CycleIDs, b1.CycleIDs) || loaded.HealthScore != 82 {
		t.Fatalf("loaded baseline mismatch: %+v", loaded)
	}

	b2 := &Baseline{
		SchemaVersion: SchemaVersion,
		Project:       "demo",
		HealthScore:   70,
		CycleIDs:      []string{"cycle-new"},
		ViolationIDs:  []string{"viol-new"},
		Coupling: map[string]CouplingSnapshot{
			"svc": {Ca: 1, Ce: 6},
		},
	}
	cmp := Compare(loaded, b2)
	if !cmp.Regressed {
		t.Errorf("expected Regressed=true")
	}
	if cmp.HealthDelta != -12 {
		t.Errorf("HealthDelta = %d; want -12", cmp.HealthDelta)
	}
	if !reflect.DeepEqual(cmp.NewCycles, []string{"cycle-new"}) || !reflect.DeepEqual(cmp.ResolvedCycles, []string{"cycle-old"}) {
		t.Errorf("unexpected cycle diff: +%v -%v", cmp.NewCycles, cmp.ResolvedCycles)
	}
	if !reflect.DeepEqual(cmp.NewViolations, []string{"viol-new"}) || !reflect.DeepEqual(cmp.ResolvedViolations, []string{"viol-fixed"}) {
		t.Errorf("unexpected violation diff: +%v -%v", cmp.NewViolations, cmp.ResolvedViolations)
	}
	if len(cmp.CouplingChanges) != 1 || cmp.CouplingChanges[0].Delta != 4 {
		t.Errorf("unexpected coupling changes: %+v", cmp.CouplingChanges)
	}
}

func TestContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewEngine().Analyze(ctx, AnalyzeInput{Project: "cancel"})
	if err == nil {
		t.Fatal("expected context cancellation error")
	}
}

func TestGoTestFilesNeverCreateProductionCyclesOrTargetEdges(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/testiso // inline comment\n"), 0644)

	files := []*ir.File{
		{Path: "svc/svc.go", Language: "go", Package: "svc", Imports: []ir.Import{{Source: "example.com/testiso/util"}}},
		{Path: "util/util.go", Language: "go", Package: "util"},
		{Path: "util/util_test.go", Language: "go", Package: "util_test", Imports: []ir.Import{{Source: "example.com/testiso/svc"}}},
	}

	rep, err := NewEngine().Analyze(context.Background(), AnalyzeInput{
		Project: "testiso", RepoRoot: dir, Files: files,
		DiscoveredFiles: 3, SupportedFiles: 3, Config: config.DefaultConfig().Architecture,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Cycles) != 0 {
		t.Fatalf("test file importing svc must not create cycle with util: %+v", rep.Cycles)
	}
	for _, e := range rep.Graph.Edges {
		if filepath.Base(e.To) == "util_test.go" {
			t.Errorf("production import must never target *_test.go: %+v", e)
		}
	}
}

func TestTSConfigCommentsAndPythonStdlibAndExcludedCoverage(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(`{
		/* block comment */
		"compilerOptions": {
			"baseUrl": ".", // trailing comment
			"paths": { "@core/*": ["src/core/*"] }
		}
	}`), 0644)

	cfg := config.DefaultConfig().Architecture
	cfg.ExcludeDirs = []string{"generated"}

	files := []*ir.File{
		{Path: "src/app.ts", Language: "typescript", Imports: []ir.Import{{Source: "@core/x"}}},
		{Path: "src/core/x.ts", Language: "typescript"},
		{Path: "py/mod.py", Language: "python", Imports: []ir.Import{{Source: "__future__"}, {Source: "concurrent.futures"}}},
		{Path: "generated/gen.ts", Language: "typescript"},
	}

	rep, err := NewEngine().Analyze(context.Background(), AnalyzeInput{
		Project: "comments", RepoRoot: dir, Files: files,
		DiscoveredFiles: 4, SupportedFiles: 4, Config: cfg,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.GraphSummary.InternalDependencies != 1 {
		t.Errorf("expected @core/x alias resolved as 1 internal edge, got %+v", rep.GraphSummary)
	}
	if rep.GraphSummary.StdlibDependencies != 2 || rep.GraphSummary.ExternalDependencies != 0 {
		t.Errorf("expected __future__ and concurrent.futures as stdlib, got %+v", rep.GraphSummary)
	}
	if rep.Coverage.FileCoverage != 1.0 {
		t.Errorf("expected excluded files not to penalize FileCoverage, got %v", rep.Coverage.FileCoverage)
	}
}
