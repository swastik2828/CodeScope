package config

import (
	"os"
	"gopkg.in/yaml.v3"
)

// Config represents the overall application settings
type Config struct {
	Profiles    map[string]Profile `yaml:"profiles"`
	Limits      ResourceLimits     `yaml:"limits"`
	QualityGate QualityGate        `yaml:"qualityGate"`
	Ignore      []string           `yaml:"ignore"` // Added to satisfy scanner.go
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
	MaxCriticalIssues int `yaml:"maxCriticalIssues"`
	MaxHighIssues     int `yaml:"maxHighIssues"`
	MaxCycles         int `yaml:"maxCycles"`
}

// LoadConfig returns *Config to maintain backward compatibility
func LoadConfig(path string) (*Config, error) {
	cfg := &Config{
		Profiles: map[string]Profile{
			"default": {Complexity: true, Dependencies: true, DeepGraph: true, Cycles: true},
			"fast":    {Complexity: true, Dependencies: true, DeepGraph: false, Cycles: false},
		},
		Limits: ResourceLimits{
			MaxFiles:          100000,
			MaxFileSize:       10 * 1024 * 1024,
			MaxRepositorySize: 500 * 1024 * 1024,
		},
		// Provide default ignore patterns for the scanner
		Ignore: []string{".git", "node_modules", "vendor", "dist", "build"},
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	err = yaml.Unmarshal(data, cfg)
	return cfg, err
}