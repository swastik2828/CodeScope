package language

import "testing"

func TestDetector(t *testing.T) {
	r := NewRegistry()
	register := func(id string, exts, filenames []string) {
		if err := r.Register(&stubAnalyzer{def: LanguageDefinition{
			ID:         id,
			Name:       id,
			Extensions: exts,
			Filenames:  filenames,
		}}); err != nil {
			t.Fatalf("register %s failed: %v", id, err)
		}
	}

	register("go", []string{".go"}, nil)
	register("javascript", []string{".js", ".jsx", ".mjs", ".cjs"}, nil)
	register("typescript", []string{".ts", ".tsx", ".mts", ".cts"}, nil)
	register("python", []string{".py", ".pyw"}, []string{"SConstruct"})

	d := NewDetector(r)

	tests := []struct {
		name      string
		path      string
		content   string
		wantID    string
		wantMeth  DetectionMethod
		wantSupp  bool
	}{
		{"go file", "main.go", "", "go", DetectionMethodExtension, true},
		{"js file", "app.js", "", "javascript", DetectionMethodExtension, true},
		{"jsx file", "view.jsx", "", "javascript", DetectionMethodExtension, true},
		{"mjs file", "mod.mjs", "", "javascript", DetectionMethodExtension, true},
		{"cjs file", "mod.cjs", "", "javascript", DetectionMethodExtension, true},
		{"ts file", "service.ts", "", "typescript", DetectionMethodExtension, true},
		{"tsx file", "comp.tsx", "", "typescript", DetectionMethodExtension, true},
		{"mts file", "service.mts", "", "typescript", DetectionMethodExtension, true},
		{"cts file", "service.cts", "", "typescript", DetectionMethodExtension, true},
		{"py file", "script.py", "", "python", DetectionMethodExtension, true},
		{"pyw file", "gui.pyw", "", "python", DetectionMethodExtension, true},
		{"registered filename", "SConstruct", "", "python", DetectionMethodFilename, true},
		{"unsupported extension", "Main.java", "", "java", DetectionMethodExtension, false},
		{"unsupported filename", "Dockerfile", "", "dockerfile", DetectionMethodFilename, false},
		{"unknown extension", "data.xyz", "", LanguageUnknown, DetectionMethodUnknown, false},
		{"extensionless unknown", "README", "hello", LanguageUnknown, DetectionMethodUnknown, false},
		{"shebang python", "cli", "#!/usr/bin/env python3\nprint('hi')", "python", DetectionMethodShebang, true},
		{"shebang env -S python", "cli2", "#!/usr/bin/env -S python3 -u\n", "python", DetectionMethodShebang, true},
		{"shebang node", "tool", "#!/usr/bin/env node\nconsole.log(1)", "javascript", DetectionMethodShebang, true},
		{"shebang tsx", "toolts", "#!/usr/bin/env tsx\n", "typescript", DetectionMethodShebang, true},
		{"shebang bash unsupported", "run", "#!/bin/bash\necho hi", "shell", DetectionMethodShebang, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := d.Detect(tt.path, []byte(tt.content))
			if got.LanguageID != tt.wantID {
				t.Errorf("LanguageID = %q; want %q", got.LanguageID, tt.wantID)
			}
			if got.Method != tt.wantMeth {
				t.Errorf("Method = %q; want %q", got.Method, tt.wantMeth)
			}
			if got.Supported != tt.wantSupp {
				t.Errorf("Supported = %v; want %v", got.Supported, tt.wantSupp)
			}
		})
	}
}

func TestDetectorNilRegistry(t *testing.T) {
	d := NewDetector(nil)
	got := d.Detect("main.go", nil)
	if got.LanguageID != "go" || got.Supported {
		t.Errorf("unexpected result with nil registry: %+v", got)
	}
}
