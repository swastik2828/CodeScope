package tests

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/swastik2828/CodeScope/internal/analyzer"
	"github.com/swastik2828/CodeScope/internal/model"
	"github.com/swastik2828/CodeScope/internal/report"
)

func runPipelineOnFiles(t *testing.T, name string, files map[string]string) (*analyzer.AnalysisOutput, model.AnalysisReport, string) {
	t.Helper()
	dir := t.TempDir()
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

	reg, err := analyzer.NewDefaultRegistry()
	if err != nil {
		t.Fatalf("NewDefaultRegistry failed: %v", err)
	}
	orch := analyzer.NewOrchestrator(reg, 4, 10*time.Second)
	out, err := orch.AnalyzeWithReport(context.Background(), paths, func(rel string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	})
	if err != nil {
		t.Fatalf("AnalyzeWithReport failed: %v", err)
	}

	rep := analyzer.BuildReport(name, dir, out, model.SourceMetadata{Type: "local"})
	return out, rep, dir
}

func TestSingleLanguageEndToEnd(t *testing.T) {
	cases := []struct {
		name      string
		lang      string
		wantCycle bool
		files     map[string]string
	}{
		{
			name:      "go-with-cycle",
			lang:      "Go",
			wantCycle: true,
			files: map[string]string{
				"go.mod":  "module example.com/gocycle\n\ngo 1.26\n",
				"a/a.go":  "package a\nimport \"example.com/gocycle/b\"\nfunc A() { b.B() }\n",
				"b/b.go":  "package b\nimport \"example.com/gocycle/a\"\nfunc B() { a.A() }\n",
			},
		},
		{
			name:      "javascript-with-cycle",
			lang:      "JavaScript",
			wantCycle: true,
			files: map[string]string{
				"a.js": "import { b } from './b.js';\nexport function a() { return b(); }\n",
				"b.js": "import { a } from './a.js';\nexport const b = () => a();\n",
			},
		},
		{
			name:      "typescript-with-types",
			lang:      "TypeScript",
			wantCycle: false,
			files: map[string]string{
				"types.ts":   "export interface User { id: string; }\nexport type ID = string;\nexport enum Role { Admin = 'admin' }\n",
				"service.ts": "import type { User } from './types.js';\nexport class UserService {\n  get(id: string): { id: string; user: User | null } { return { id, user: null }; }\n}\n",
			},
		},
		{
			name:      "python-with-cycle",
			lang:      "Python",
			wantCycle: true,
			files: map[string]string{
				"pkg/__init__.py": "",
				"pkg/a.py":        "from . import b\ndef fn_a():\n    return b.fn_b()\n",
				"pkg/b.py":        "from . import a\ndef fn_b():\n    return a.fn_a()\n",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, rep, _ := runPipelineOnFiles(t, tc.name, tc.files)
			if len(out.Diagnostics) > 0 {
				t.Fatalf("unexpected diagnostics: %+v", out.Diagnostics)
			}
			langStat, ok := rep.Languages[tc.lang]
			if !ok || langStat.Files == 0 {
				t.Fatalf("expected Languages[%q] populated, got %+v", tc.lang, rep.Languages)
			}
			if tc.wantCycle && len(rep.Issues) == 0 {
				t.Errorf("expected cycle issue for %s, got edges=%+v", tc.name, rep.Graph.Edges)
			}
			if !tc.wantCycle && len(rep.Issues) > 0 {
				t.Errorf("unexpected cycle issues for %s: %+v", tc.name, rep.Issues)
			}
			if rep.Health.Overall <= 0 {
				t.Errorf("expected positive health score, got %d", rep.Health.Overall)
			}
		})
	}
}

func TestFullPipelineJSONAndHTMLReports(t *testing.T) {
	files := map[string]string{
		"go.mod":            "module example.com/full\n\ngo 1.26\n",
		"backend/main.go":   "package main\ntype Config struct{ Name string }\nfunc main() {}\n",
		"frontend/app.js":   "import { fmt } from './util.ts';\nexport const run = (x) => fmt(x);\n",
		"frontend/util.ts":  "export interface Fmt { (x: string): string }\nexport const fmt: Fmt = (x) => x.trim();\n",
		"scripts/build.py":  "import os\ndef build():\n    return os.getcwd()\n",
		"scripts/empty.py":  "\n# empty\n",
		"broken.ts":         "export interface Broken { id: string\n",
		"legacy/App.java":   "public class App {}\n",
		"README.md":         "# readme\n",
	}

	_, rep, dir := runPipelineOnFiles(t, "full-mixed", files)
	if !rep.Partial {
		t.Errorf("expected Partial=true due to broken.ts")
	}
	if rep.SupportedFiles != 6 {
		t.Errorf("SupportedFiles = %d; want 6", rep.SupportedFiles)
	}
	if rep.UnsupportedFiles != 1 {
		t.Errorf("UnsupportedFiles = %d; want 1 (App.java)", rep.UnsupportedFiles)
	}
	if rep.UnknownFiles != 2 {
		t.Errorf("UnknownFiles = %d; want 2 (go.mod, README.md)", rep.UnknownFiles)
	}
	if rep.Metadata.SourceFileCount != 5 {
		t.Errorf("SourceFileCount = %d; want 5", rep.Metadata.SourceFileCount)
	}
	if rep.Languages["Go"].Structs != 1 {
		t.Errorf("expected Go Structs=1, got %+v", rep.Languages["Go"])
	}
	if rep.Languages["TypeScript"].Interfaces != 1 {
		t.Errorf("expected TypeScript Interfaces=1, got %+v", rep.Languages["TypeScript"])
	}

	reportDir := filepath.Join(dir, "out")
	if err := report.GenerateReportFiles(rep, reportDir, true, false); err != nil {
		t.Fatalf("GenerateReportFiles failed: %v", err)
	}

	jsonBytes, err := os.ReadFile(filepath.Join(reportDir, "analysis.json"))
	if err != nil {
		t.Fatalf("read analysis.json failed: %v", err)
	}
	var decoded model.AnalysisReport
	if err := json.Unmarshal(jsonBytes, &decoded); err != nil {
		t.Fatalf("invalid analysis.json: %v", err)
	}
	if !decoded.Partial || len(decoded.Diagnostics) != 1 || len(decoded.Skipped) != 3 {
		t.Errorf("unexpected decoded JSON diagnostics/skipped: partial=%v diags=%+v skipped=%+v",
			decoded.Partial, decoded.Diagnostics, decoded.Skipped)
	}

	htmlBytes, err := os.ReadFile(filepath.Join(reportDir, "index.html"))
	if err != nil {
		t.Fatalf("read index.html failed: %v", err)
	}
	html := string(htmlBytes)
	for _, want := range []string{"\"Go\"", "\"JavaScript\"", "\"TypeScript\"", "\"Python\"", "\"diagnostics\"", "\"skipped\"", "broken.ts", "legacy/App.java"} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML report missing %q", want)
		}
	}
}
