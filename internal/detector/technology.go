package detector

import (
	"os"
	"path/filepath"
	// "strings"

	// "github.com/swastik2828/CodeScope/internal/model"
)

// TechDetector analyzes manifest files to build a technology inventory.
type TechDetector struct {
	Stack map[string]string // e.g., "React": "Library", "PostgreSQL": "Database"
}

func NewTechDetector() *TechDetector {
	return &TechDetector{
		Stack: make(map[string]string),
	}
}

// AnalyzeManifest looks for common manifest files to infer technologies.
func (t *TechDetector) AnalyzeManifest(rootPath string) {
	// Example: Check for Go modules
	if _, err := os.Stat(filepath.Join(rootPath, "go.mod")); err == nil {
		t.Stack["Go Modules"] = "Build"
		t.Stack["Go Testing"] = "Testing"
		
		// In a full implementation, you would parse the go.mod file
		// to find specific libraries like Gin, GORM, or driver/postgres.
	}

	// Example: Check for Node.js
	if _, err := os.Stat(filepath.Join(rootPath, "package.json")); err == nil {
		t.Stack["NPM/Yarn/PNPM"] = "Package Manager"
	}
	
	// Example: Check for Docker
	if _, err := os.Stat(filepath.Join(rootPath, "Dockerfile")); err == nil {
		t.Stack["Docker"] = "Infrastructure"
	}
}

// Export returns the detected technologies for the JSON report.
func (t *TechDetector) Export() map[string][]string {
	result := make(map[string][]string)
	for tech, category := range t.Stack {
		result[category] = append(result[category], tech)
	}
	return result
}