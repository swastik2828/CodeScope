package config

import (
	"os"

	yaml "gopkg.in/yaml.v3"
)

type Config struct {
	Version int `yaml:"version"`
	project struct {
		Name string `yaml:"name"`
	} `yaml:"analysis"`
	Ignore  []string `yaml:"ignore"`
	Metrics struct {
		Complexity   bool `yaml:"complexity"`
		Dependecies  bool `yaml:"dependecies"`
		APIDetection bool `yaml:"api_detection"`
	} `yaml:"metrics"`
	Output struct {
		Directory string `yaml:"directory"`
		Format    string `yaml:"format"`
	} `yaml:"output"`
}

func LoadConfig(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var cfg Config
	decoder := yaml.NewDecoder(file)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
