package scanner

import (
	"testing"
)

func TestIsIgnored(t *testing.T) {
	tests := []struct {
		name string
		path string
		customIgnores []string
		expected bool
	}{
		{
			name:          "Ignore node_modules",
			path:          "project/node_modules/lib/index.js",
			customIgnores: nil,
			expected:      true,
		},
		{
			name:          "Ignore .git",
			path:          ".git/config",
			customIgnores: nil,
			expected:      true,
		},
		{
			name:          "Do not ignore standard source",
			path:          "src/main.go",
			customIgnores: nil,
			expected:      false,
		},
		{
			name:          "Custom ignore pattern",
			path:          "src/generated/api.go",
			customIgnores: []string{"generated"},
			expected:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isIgnored(tt.path, tt.customIgnores)
			if result != tt.expected {
				t.Errorf("isIgnored(%q) = %v; want %v", tt.path, result, tt.expected)
			}
		})
	}
}