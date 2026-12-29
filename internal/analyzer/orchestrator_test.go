package analyzer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
	"github.com/swastik2828/CodeScope/internal/language/golang"
	"github.com/swastik2828/CodeScope/internal/model"
)

type mockAdapter struct {
	def      language.LanguageDefinition
	parseErr error
	delay    time.Duration
}

func (m *mockAdapter) Definitions() language.LanguageDefinition { return m.def }
func (m *mockAdapter) Parse(ctx context.Context, src []byte) (*language.ParsedUnit, error) {
	if m.delay > 0 {
		select {
		case <-time.After(m.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if m.parseErr != nil {
		return nil, m.parseErr
	}
	return &language.ParsedUnit{Data: src}, nil
}
func (m *mockAdapter) Extract(_ context.Context, parsed *language.ParsedUnit) (*ir.File, error) {
	return &ir.File{Path: parsed.Path, Language: m.def.ID}, nil
}

func TestOrchestratorMixedAndDiagnostics(t *testing.T) {
	reg := language.NewRegistry()
	if err := reg.Register(golang.NewGoAnalyzer()); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(&mockAdapter{def: language.LanguageDefinition{
		ID:         "python",
		Name:       "Python",
		Extensions: []string{".py"},
	}}); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"main.go":     "package main\nfunc main() {}\n",
		"broken.go":   "package broken\nfunc (\n",
		"app.py":      "def run():\n    pass\n",
		"Main.java":   "class Main {}",
		"unknown.xyz": "???",
	}
	paths := []string{"main.go", "broken.go", "app.py", "Main.java", "unknown.xyz"}

	// workers=0 and timeout=0 must use safe defaults and not deadlock or immediately expire.
	orch := NewOrchestrator(reg, 0, 0)
	out, err := orch.AnalyzeWithReport(context.Background(), paths, func(p string) ([]byte, error) {
		return []byte(files[p]), nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if out.Discovered != 5 {
		t.Errorf("Discovered = %d; want 5", out.Discovered)
	}
	if out.Analyzed != 2 {
		t.Errorf("Analyzed = %d; want 2 (main.go, app.py)", out.Analyzed)
	}
	if !out.Partial {
		t.Errorf("expected Partial=true because broken.go failed")
	}
	if len(out.Diagnostics) != 1 || out.Diagnostics[0].Path != "broken.go" || out.Diagnostics[0].Stage != "parse" {
		t.Errorf("unexpected diagnostics: %+v", out.Diagnostics)
	}
	if len(out.Skipped) != 2 {
		t.Errorf("Skipped = %+v; want 2 (Main.java, unknown.xyz)", out.Skipped)
	}
	if out.LanguagesDetected["go"] != 2 || out.LanguagesDetected["python"] != 1 || out.LanguagesDetected["java"] != 1 {
		t.Errorf("unexpected LanguagesDetected: %+v", out.LanguagesDetected)
	}
}

func TestOrchestratorContextCancellation(t *testing.T) {
	reg := language.NewRegistry()
	_ = reg.Register(&mockAdapter{
		def:   language.LanguageDefinition{ID: "python", Extensions: []string{".py"}},
		delay: 2 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	orch := NewOrchestrator(reg, 2, 5*time.Second)
	out, err := orch.AnalyzeWithReport(ctx, []string{"a.py", "b.py"}, func(_ string) ([]byte, error) {
		return []byte("pass"), nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
	if !out.Partial {
		t.Errorf("expected Partial=true on cancelled run")
	}
}

func TestOrchestratorMaxFileSize(t *testing.T) {
	reg := language.NewRegistry()
	_ = reg.Register(golang.NewGoAnalyzer())

	orch := NewOrchestrator(reg, 1, time.Second)
	orch.SetMaxFileSize(10)

	out, err := orch.AnalyzeWithReport(context.Background(), []string{"big.go"}, func(_ string) ([]byte, error) {
		return []byte("package main\nfunc main() {}\n"), nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Analyzed != 0 || len(out.Skipped) != 1 {
		t.Fatalf("expected big.go to be skipped, got analyzed=%d skipped=%+v", out.Analyzed, out.Skipped)
	}
}

func TestOrchestratorPassesTSXAndJSXPathsToParser(t *testing.T) {
	reg, err := NewDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"src/DashboardView.tsx": `export function DashboardView() { return (<p>Don't worry (ok) — https://example.com</p>); }`,
		"src/Card.jsx":          `export const Card = () => <div>It's fine! <span>a</span><span>b</span></div>;`,
	}

	orch := NewOrchestrator(reg, 2, 5*time.Second)
	out, err := orch.AnalyzeWithReport(context.Background(), []string{"src/DashboardView.tsx", "src/Card.jsx"}, func(p string) ([]byte, error) {
		return []byte(files[p]), nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Diagnostics) > 0 {
		t.Fatalf("expected no diagnostics, got %+v", out.Diagnostics)
	}
	if out.Analyzed != 2 {
		t.Fatalf("expected 2 analyzed files, got %d", out.Analyzed)
	}
}

func TestOrchestratorBinaryInvalidUTF8AndCounts(t *testing.T) {
	reg, err := NewDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}

	files := map[string][]byte{
		"main.go":     []byte("package main\nfunc main() {}\n"),
		"broken.js":   []byte("function bad( {\n"),
		"binary.js":   {0x61, 0x00, 0x62},
		"latin.py":    {0x64, 0x65, 0x66, 0x20, 0x66, 0x28, 0x29, 0x3a, 0x0a, 0x20, 0x20, 0x20, 0x20, 0x23, 0x20, 0xff, 0x0a, 0x20, 0x20, 0x20, 0x20, 0x70, 0x61, 0x73, 0x73, 0x0a},
		"Main.java":   []byte("class Main {}"),
		"notes.weird": []byte("hello"),
	}
	paths := []string{"main.go", "broken.js", "binary.js", "latin.py", "Main.java", "notes.weird"}

	orch := NewOrchestrator(reg, 2, 5*time.Second)
	out, err := orch.AnalyzeWithReport(context.Background(), paths, func(p string) ([]byte, error) {
		return files[p], nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if out.Discovered != 6 || out.SupportedFiles != 4 || out.UnsupportedFiles != 1 || out.UnknownFiles != 1 {
		t.Errorf("unexpected counts: discovered=%d supported=%d unsupported=%d unknown=%d",
			out.Discovered, out.SupportedFiles, out.UnsupportedFiles, out.UnknownFiles)
	}
	if out.Analyzed != 2 {
		t.Errorf("Analyzed = %d; want 2 (main.go, latin.py)", out.Analyzed)
	}
	if !out.Partial {
		t.Errorf("expected Partial=true")
	}

	diagByPath := map[string]FileDiagnostic{}
	for _, d := range out.Diagnostics {
		diagByPath[d.Path] = d
	}
	if d, ok := diagByPath["binary.js"]; !ok || d.Category != "encoding" || d.Status != "skipped" {
		t.Errorf("unexpected binary.js diagnostic: %+v", d)
	}
	if d, ok := diagByPath["latin.py"]; !ok || d.Category != "encoding" || d.Status != "partial" {
		t.Errorf("unexpected latin.py diagnostic: %+v", d)
	}
	if d, ok := diagByPath["broken.js"]; !ok || d.Category != "syntax" || d.Status != "failed" || d.Line == 0 {
		t.Errorf("unexpected broken.js diagnostic: %+v", d)
	}
}

func TestBuildReportImportResolutionAndGoMod(t *testing.T) {
	reg, err := NewDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	files := map[string]string{
		"go.mod":             "module example.com/demo\n\ngo 1.26\n",
		"main.go":            "package main\nimport (\n\t\"encoding/json\"\n\t\"example.com/demo/internal/svc\"\n)\nfunc main() { _ = json.Marshal; svc.Run() }\n",
		"json/helper.go":     "package json\nfunc Help() {}\n",
		"internal/svc/s.go":  "package svc\nfunc Run() {}\n",
		"web/a.ts":           "import { b } from './b.js';\nexport const a = () => b();\n",
		"web/b.ts":           "import { a } from './a.js';\nexport const b = () => a();\n",
		"pypkg/__init__.py":  "from . import helper\n",
		"pypkg/helper.py":    "def run():\n    return 1\n",
	}

	var paths []string
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, rel)
	}

	orch := NewOrchestrator(reg, 4, 5*time.Second)
	out, err := orch.AnalyzeWithReport(context.Background(), paths, func(rel string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	})
	if err != nil {
		t.Fatal(err)
	}

	rep := BuildReport("demo", dir, out, model.SourceMetadata{Type: "local"})

	edgeSet := map[string]bool{}
	for _, e := range rep.Graph.Edges {
		edgeSet[e.From+"->"+e.To] = true
	}

	if !edgeSet["main.go->internal/svc/s.go"] {
		t.Errorf("expected Go module import edge main.go->internal/svc/s.go, got %+v", rep.Graph.Edges)
	}
	if edgeSet["main.go->json/helper.go"] {
		t.Errorf("stdlib encoding/json must not collide with local json/helper.go: %+v", rep.Graph.Edges)
	}
	if !edgeSet["web/a.ts->web/b.ts"] || !edgeSet["web/b.ts->web/a.ts"] {
		t.Errorf("expected NodeNext .js->.ts edges between web/a.ts and web/b.ts, got %+v", rep.Graph.Edges)
	}
	if !edgeSet["pypkg/__init__.py->pypkg/helper.py"] {
		t.Errorf("expected Python relative import edge pypkg/__init__.py->pypkg/helper.py, got %+v", rep.Graph.Edges)
	}
	if len(rep.Issues) == 0 {
		t.Errorf("expected circular dependency issue between web/a.ts and web/b.ts")
	}
	if rep.Languages["TypeScript"].Functions == 0 || rep.Languages["TypeScript"].Exports == 0 {
		t.Errorf("expected rich TypeScript stats, got %+v", rep.Languages["TypeScript"])
	}
}
