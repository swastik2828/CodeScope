package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config represents the overall application settings.
type Config struct {
	Profiles     map[string]Profile `yaml:"profiles"`
	Limits       ResourceLimits     `yaml:"limits"`
	QualityGate  QualityGate        `yaml:"qualityGate"`
	Ignore       []string           `yaml:"ignore"`
	Architecture ArchitectureConfig `yaml:"architecture"`
}

type Profile struct {
	Complexity   bool `yaml:"complexity"`
	Dependencies bool `yaml:"dependencies"`
	DeepGraph    bool `yaml:"deep_graph"`
	Centrality   bool `yaml:"centrality"`
	Cycles       bool `yaml:"cycles"`
}

type ResourceLimits struct {
	MaxFiles          int   `yaml:"max_files"`
	MaxFileSize       int64 `yaml:"max_file_size"`
	MaxRepositorySize int64 `yaml:"max_repository_size"`
	Workers           int   `yaml:"workers"`
}

type QualityGate struct {
	MinimumHealth     int `yaml:"minimumHealth"`
	MaxCriticalIssues int `yaml:"maxCriticalIssues"` // -1 means unlimited
	MaxHighIssues     int `yaml:"maxHighIssues"`     // -1 means unlimited
	MaxCycles         int `yaml:"maxCycles"`         // -1 means unlimited
}

// ArchitectureConfig defines user-customizable architecture analysis rules and thresholds.
type ArchitectureConfig struct {
	Layers             []LayerRule         `yaml:"layers"`
	DependencyRules    []DependencyRule    `yaml:"dependency_rules"`
	ForbiddenImports   []ForbiddenImport   `yaml:"forbidden_imports"`
	EntryPoints        []string            `yaml:"entry_points"`
	ExcludeDirs        []string            `yaml:"exclude_dirs"`
	ExcludeFiles       []string            `yaml:"exclude_files"`
	ModuleBoundaries   []ModuleBoundary    `yaml:"module_boundaries"`
	SeverityOverrides  map[string]string   `yaml:"severity_overrides"`
	CouplingThresholds CouplingThresholds  `yaml:"coupling_thresholds"`
	Limits             ArchitectureLimits  `yaml:"limits"`
	MinLayerConfidence float64             `yaml:"min_layer_confidence"`
}

type LayerRule struct {
	Name     string   `yaml:"name"`
	Patterns []string `yaml:"patterns"`
}

type DependencyRule struct {
	From        string   `yaml:"from"`
	MayDependOn []string `yaml:"may_depend_on"`
	Severity    string   `yaml:"severity"`
}

type ForbiddenImport struct {
	From     string `yaml:"from"`
	Target   string `yaml:"target"`
	Reason   string `yaml:"reason"`
	Severity string `yaml:"severity"`
}

type ModuleBoundary struct {
	Name     string   `yaml:"name"`
	Patterns []string `yaml:"patterns"`
	Public   []string `yaml:"public"`
}

type CouplingThresholds struct {
	MaxFanOut            int     `yaml:"max_fan_out"`
	MaxFanIn             int     `yaml:"max_fan_in"`
	MaxCrossModule       int     `yaml:"max_cross_module"`
	HighInstability      float64 `yaml:"high_instability"`
	LowCohesion          float64 `yaml:"low_cohesion"`
	HighConcentration    float64 `yaml:"high_concentration"`
	MinCouplingForHotspot int    `yaml:"min_coupling_for_hotspot"`
}

type ArchitectureLimits struct {
	MaxChains          int `yaml:"max_chains"`
	MaxChainDepth      int `yaml:"max_chain_depth"`
	MaxGraphRenderNode int `yaml:"max_graph_render_nodes"`
	MaxTransitiveNodes int `yaml:"max_transitive_nodes"`
}

// DefaultConfig returns a Config initialized with sensible, safe defaults.
func DefaultConfig() *Config {
	return &Config{
		Profiles: map[string]Profile{
			"default": {Complexity: true, Dependencies: true, DeepGraph: true, Cycles: true},
			"fast":    {Complexity: true, Dependencies: true, DeepGraph: false, Cycles: false},
		},
		Limits: ResourceLimits{
			MaxFiles:          100000,
			MaxFileSize:       10 * 1024 * 1024,
			MaxRepositorySize: 500 * 1024 * 1024,
		},
		QualityGate: QualityGate{
			MinimumHealth:     0,
			MaxCriticalIssues: -1,
			MaxHighIssues:     -1,
			MaxCycles:         -1,
		},
		Ignore: []string{".git", "node_modules", "vendor", "dist", "build"},
		Architecture: ArchitectureConfig{
			MinLayerConfidence: 0.65,
			CouplingThresholds: CouplingThresholds{
				MaxFanOut:             12,
				MaxFanIn:              15,
				MaxCrossModule:        10,
				HighInstability:       0.80,
				LowCohesion:           0.30,
				HighConcentration:     0.50,
				MinCouplingForHotspot: 5,
			},
			Limits: ArchitectureLimits{
				MaxChains:          15,
				MaxChainDepth:      8,
				MaxGraphRenderNode: 250,
				MaxTransitiveNodes: 5000,
			},
		},
	}
}

// LoadConfig loads YAML configuration from path, falling back to DefaultConfig if the file does not exist.
func LoadConfig(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return cfg, nil
}

// Validate checks configuration values for invalid ranges, missing names, or unknown severities.
func (c *Config) Validate() error {
	if c.Limits.MaxFiles < 0 {
		return fmt.Errorf("limits.max_files must be >= 0")
	}
	if c.Limits.MaxFileSize < 0 {
		return fmt.Errorf("limits.max_file_size must be >= 0")
	}
	if c.Limits.MaxRepositorySize < 0 {
		return fmt.Errorf("limits.max_repository_size must be >= 0")
	}
	if c.Limits.Workers < 0 || c.Limits.Workers > 64 {
		return fmt.Errorf("limits.workers must be between 0 and 64")
	}
	if c.QualityGate.MinimumHealth < 0 || c.QualityGate.MinimumHealth > 100 {
		return fmt.Errorf("qualityGate.minimumHealth must be between 0 and 100")
	}
	if c.QualityGate.MaxCriticalIssues < -1 {
		return fmt.Errorf("qualityGate.maxCriticalIssues must be >= -1")
	}
	if c.QualityGate.MaxHighIssues < -1 {
		return fmt.Errorf("qualityGate.maxHighIssues must be >= -1")
	}
	if c.QualityGate.MaxCycles < -1 {
		return fmt.Errorf("qualityGate.maxCycles must be >= -1")
	}
	return c.Architecture.Validate()
}

// Validate checks architecture configuration sections.
func (a *ArchitectureConfig) Validate() error {
	layerNames := make(map[string]struct{}, len(a.Layers))
	for i, l := range a.Layers {
		name := strings.ToLower(strings.TrimSpace(l.Name))
		if name == "" {
			return fmt.Errorf("architecture.layers[%d].name must not be empty", i)
		}
		if len(l.Patterns) == 0 {
			return fmt.Errorf("architecture.layers[%d] (%s) must define at least one pattern", i, l.Name)
		}
		if _, dup := layerNames[name]; dup {
			return fmt.Errorf("architecture.layers[%d] duplicates layer name %q", i, l.Name)
		}
		layerNames[name] = struct{}{}
	}

	for i, r := range a.DependencyRules {
		if strings.TrimSpace(r.From) == "" {
			return fmt.Errorf("architecture.dependency_rules[%d].from must not be empty", i)
		}
		if r.Severity != "" && !isValidSeverity(r.Severity) {
			return fmt.Errorf("architecture.dependency_rules[%d].severity %q is invalid", i, r.Severity)
		}
	}

	for i, f := range a.ForbiddenImports {
		if strings.TrimSpace(f.From) == "" || strings.TrimSpace(f.Target) == "" {
			return fmt.Errorf("architecture.forbidden_imports[%d] requires both 'from' and 'target'", i)
		}
		if f.Severity != "" && !isValidSeverity(f.Severity) {
			return fmt.Errorf("architecture.forbidden_imports[%d].severity %q is invalid", i, f.Severity)
		}
	}

	for ruleID, sev := range a.SeverityOverrides {
		if !isValidSeverity(sev) {
			return fmt.Errorf("architecture.severity_overrides[%q] = %q is invalid", ruleID, sev)
		}
	}

	if a.MinLayerConfidence < 0 || a.MinLayerConfidence > 1 {
		return fmt.Errorf("architecture.min_layer_confidence must be between 0 and 1")
	}

	ct := a.CouplingThresholds
	if ct.MaxFanOut < 0 || ct.MaxFanIn < 0 || ct.MaxCrossModule < 0 || ct.MinCouplingForHotspot < 0 {
		return fmt.Errorf("architecture.coupling_thresholds counts must be >= 0")
	}
	if ct.HighInstability < 0 || ct.HighInstability > 1 {
		return fmt.Errorf("architecture.coupling_thresholds.high_instability must be between 0 and 1")
	}
	if ct.LowCohesion < 0 || ct.LowCohesion > 1 {
		return fmt.Errorf("architecture.coupling_thresholds.low_cohesion must be between 0 and 1")
	}
	if ct.HighConcentration < 0 || ct.HighConcentration > 1 {
		return fmt.Errorf("architecture.coupling_thresholds.high_concentration must be between 0 and 1")
	}

	al := a.Limits
	if al.MaxChains < 0 || al.MaxChainDepth < 0 || al.MaxGraphRenderNode < 0 || al.MaxTransitiveNodes < 0 {
		return fmt.Errorf("architecture.limits values must be >= 0")
	}
	return nil
}

func isValidSeverity(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical", "high", "medium", "low", "informational", "info":
		return true
	default:
		return false
	}
}
