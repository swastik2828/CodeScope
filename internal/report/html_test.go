package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swastik2828/CodeScope/internal/model"
)

func TestHTMLTemplateSupportsMultiLanguageThemesAndLegend(t *testing.T) {
	html := getHTMLTemplate("initApp({});")

	forbidden := []string{
		"> Go File</div>",
		"file.language || 'Go'",
		"f.language || 'Go'",
		"<p class=\"value gradient-text\">",
	}
	for _, s := range forbidden {
		if strings.Contains(html, s) {
			t.Errorf("template should not hardcode Go fallback/legend %q", s)
		}
	}

	required := []string{
		"const LANG_THEMES =",
		"'go':",
		"'javascript':",
		"'typescript':",
		"'python':",
		"'java':",
		"'rust':",
		"function applyLanguageTheme(",
		"function renderGraphLegend(",
		"function computeLanguageStats(",
		"id=\"language-breakdown\"",
		"<th>Language</th>",
		"id=\"active-theme-indicator\"",
		"health-bar-track",
		"background-clip: text;",
		"function downloadHTMLReport(",
		"function downloadJSONReport(",
		"id=\"partial-banner\"",
		"id=\"language-stats-table\"",
		"id=\"diagnostics-panel\"",
		"id=\"skipped-panel\"",
		"id=\"detail-structures\"",
		"function renderDiagnosticsAndSkipped(",
	}
	for _, s := range required {
		if !strings.Contains(html, s) {
			t.Errorf("template missing expected multi-language feature %q", s)
		}
	}
}

func TestGenerateViewerInTempDir(t *testing.T) {
	tmp := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	rep := model.AnalysisReport{
		SchemaVersion: model.CurrentSchemaVersion,
		Metadata:      model.RepoMetadata{Name: "mixed-repo", FileCount: 3, SourceFileCount: 3},
		Files: []model.FileNode{
			{Path: "main.go", Language: "Go", Package: "main", Lines: 20, Complexity: 2},
			{Path: "app.py", Language: "Python", Package: "root", Lines: 40, Complexity: 4},
			{Path: "web/index.ts", Language: "TypeScript", Package: "web", Lines: 30, Complexity: 3},
		},
		Graph: model.DependencyGraph{
			Edges: []model.Edge{{ID: "app.py->main.go", From: "app.py", To: "main.go", Type: "import", Weight: 1}},
		},
	}

	outDir := filepath.Join(tmp, ".codescope", "report")
	if err := GenerateViewer(rep, outDir, true); err != nil {
		t.Fatalf("GenerateViewer failed: %v", err)
	}

	for _, name := range []string{"index.html", "codescope-report.html", "analysis.json"} {
		data, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("expected %s to exist: %v", name, err)
		}
		if !strings.Contains(string(data), "\"Python\"") || !strings.Contains(string(data), "\"TypeScript\"") {
			t.Errorf("%s missing expected multi-language JSON payload", name)
		}
	}
}

func TestGenerateReportFilesNoMirror(t *testing.T) {
	tmp := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	customOut := filepath.Join(tmp, "exports", "my-report")
	rep := model.AnalysisReport{
		SchemaVersion: model.CurrentSchemaVersion,
		Metadata:      model.RepoMetadata{Name: "custom-out"},
		Files:         []model.FileNode{{Path: "a</script>.js", Language: "JavaScript", Lines: 10, Complexity: 1}},
	}
	if err := GenerateReportFiles(rep, customOut, true, false); err != nil {
		t.Fatalf("GenerateReportFiles failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".codebase")); !os.IsNotExist(err) {
		t.Errorf("expected .codebase not to be created when mirrorCodebase=false")
	}
	htmlBytes, err := os.ReadFile(filepath.Join(customOut, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(htmlBytes), `a</script>.js`) {
		t.Errorf("expected embedded </script> sequence to be escaped")
	}
	if !strings.Contains(string(htmlBytes), `a\u003c\/script\u003e.js`) && !strings.Contains(string(htmlBytes), `a<\/script>.js`) && !strings.Contains(string(htmlBytes), `a\u003c/script\u003e.js`) {
		t.Errorf("expected escaped script tag inside embedded JSON")
	}
}
