package analyzer

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/swastik2828/CodeScope/internal/ir"
	"github.com/swastik2828/CodeScope/internal/language"
	"github.com/swastik2828/CodeScope/internal/language/golang"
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
