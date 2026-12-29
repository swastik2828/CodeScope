package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigDefaultsAndValidation(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatalf("unexpected error for missing file: %v", err)
	}
	if cfg.QualityGate.MaxCycles != -1 {
		t.Errorf("expected default MaxCycles=-1 (unlimited), got %d", cfg.QualityGate.MaxCycles)
	}
	if cfg.Architecture.MinLayerConfidence <= 0 {
		t.Errorf("expected positive default MinLayerConfidence")
	}

	validYAML := `
limits:
  workers: 4
qualityGate:
  minimumHealth: 75
  maxCycles: 0
architecture:
  layers:
    - name: domain
      patterns:
        - "domain/**"
  dependency_rules:
    - from: domain
      may_depend_on: []
  severity_overrides:
    ARCH-DEP-RULE: critical
`
	p := filepath.Join(t.TempDir(), ".codescope.yaml")
	if err := os.WriteFile(p, []byte(validYAML), 0644); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(p)
	if err != nil {
		t.Fatalf("expected valid YAML to load, got %v", err)
	}
	if loaded.QualityGate.MaxCycles != 0 || loaded.Limits.Workers != 4 {
		t.Errorf("unexpected loaded config: %+v", loaded)
	}

	invalidYAML := `
architecture:
  layers:
    - name: domain
      patterns: []
`
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	_ = os.WriteFile(bad, []byte(invalidYAML), 0644)
	if _, err := LoadConfig(bad); err == nil {
		t.Fatal("expected validation error for empty layer patterns")
	}
}
