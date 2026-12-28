package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/swastik2828/CodeScope/internal/analyzer"
	"github.com/swastik2828/CodeScope/internal/model"
)

func TestMultiLanguagePipelineIntegration(t *testing.T) {
	dir := t.TempDir()

	files := map[string]string{
		"main.go": `package main

import "fmt"

func Greet(name string) string {
	if name == "" {
		return "world"
	}
	return fmt.Sprintf("hi %s", name)
}
`,
		"web/app.js": `import { format } from './util.ts';

export const APP_NAME = "codescope";

export function run(input) {
  if (input && input.length > 0) {
    return format(input);
  }
  return APP_NAME;
}
`,
		"web/util.ts": `export interface Formatter {
  format(value: string): string;
}

export type Output = string;

export enum Mode {
  Fast = "fast",
  Full = "full",
}

export function format(value: string): Output {
  return value.trim();
}
`,
		"scripts/worker.py": `import os
from pathlib import Path

MAX_JOBS = 4

class Worker:
    def __init__(self, name):
        self.name = name

    async def execute(self, items):
        for item in items:
            if item:
                return item
        return None
`,
		"legacy/Main.java": `public class Main { public static void main(String[] args) {} }`,
		"broken.js":        `export function broken( {`,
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

	if out.Discovered != 6 {
		t.Errorf("Discovered = %d; want 6", out.Discovered)
	}
	if out.Analyzed != 4 {
		t.Errorf("Analyzed = %d; want 4 (go, js, ts, py)", out.Analyzed)
	}
	if !out.Partial {
		t.Errorf("expected Partial=true because broken.js failed")
	}
	if len(out.Diagnostics) != 1 || out.Diagnostics[0].Path != "broken.js" {
		t.Errorf("unexpected Diagnostics: %+v", out.Diagnostics)
	}
	if len(out.Skipped) != 1 || out.Skipped[0].Path != "legacy/Main.java" {
		t.Errorf("unexpected Skipped: %+v", out.Skipped)
	}

	rep := analyzer.BuildReport("mixed-repo", dir, out, model.SourceMetadata{Type: "local"})
	for _, lang := range []string{"Go", "JavaScript", "TypeScript", "Python"} {
		info, ok := rep.Languages[lang]
		if !ok || info.Files != 1 {
			t.Errorf("expected Languages[%q].Files == 1, got %+v", lang, rep.Languages)
		}
	}
	if len(rep.Graph.Edges) == 0 {
		t.Errorf("expected at least one resolved import edge (web/app.js -> web/util.ts)")
	}
	if rep.Health.Overall <= 0 {
		t.Errorf("expected positive health score, got %d", rep.Health.Overall)
	}
}
