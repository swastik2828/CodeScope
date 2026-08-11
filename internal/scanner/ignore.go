package scanner

import "strings"


var defaultIgnores = []string{
	".git", "node_modules", "vendor", "dist", " build", "coverage", ".next", "target", "bin", "obj", "__pycache__",

}

func isIgnored(path string, customIgnores []string) bool {
	for _, ignore := range defaultIgnores {
		if strings.Contains(path, "/"+ignore+"/") || strings.HasSuffix(path, "/"+ignore) || path == ignore {
			return true
		}
	}

	for _, ignore := range customIgnores {
		if strings.Contains(path, ignore) {
			return true
		}
	}
	return false
}