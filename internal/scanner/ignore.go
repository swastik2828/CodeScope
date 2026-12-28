package scanner

import (
	"path/filepath"
	"strings"
)


var defaultIgnores = []string{
	".git", "node_modules", "vendor", "dist", "build", "coverage", ".next", "target", "bin", "obj", "__pycache__",
}

// IsIgnored reports whether path matches default or custom ignore patterns.
func IsIgnored(path string, customIgnores []string) bool {
	return isIgnored(path, customIgnores)
}

func isIgnored(path string, customIgnores []string) bool {
	cleanPath := filepath.ToSlash(path)
	for _, ignore := range defaultIgnores {
		ig := strings.TrimSpace(ignore)
		if ig == "" {
			continue
		}
		if cleanPath == ig || strings.HasPrefix(cleanPath, ig+"/") || strings.Contains(cleanPath, "/"+ig+"/") || strings.HasSuffix(cleanPath, "/"+ig) {
			return true
		}
	}

	for _, ignore := range customIgnores {
		ig := strings.TrimSpace(ignore)
		if ig == "" {
			continue
		}
		if cleanPath == ig || strings.HasPrefix(cleanPath, ig+"/") || strings.Contains(cleanPath, "/"+ig+"/") || strings.HasSuffix(cleanPath, "/"+ig) || strings.Contains(cleanPath, ig) {
			return true
		}
	}
	return false
}