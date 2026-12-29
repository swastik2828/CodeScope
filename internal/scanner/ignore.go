package scanner

import (
	"path"
	"path/filepath"
	"strings"
)

var defaultIgnores = []string{
	".git", "node_modules", "vendor", "dist", "build", "coverage", ".next", "target", "bin", "obj", "__pycache__",
}

// IsIgnored reports whether relPath matches default or custom ignore patterns.
func IsIgnored(relPath string, customIgnores []string) bool {
	return isIgnored(relPath, customIgnores)
}

func isIgnored(relPath string, customIgnores []string) bool {
	cleanPath := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(relPath)), "./")
	if cleanPath == "." || cleanPath == "" {
		return false
	}

	for _, ignore := range defaultIgnores {
		if matchesIgnorePattern(cleanPath, ignore) {
			return true
		}
	}

	for _, ignore := range customIgnores {
		if matchesIgnorePattern(cleanPath, ignore) {
			return true
		}
	}
	return false
}

func matchesIgnorePattern(cleanPath, rawPattern string) bool {
	ig := strings.TrimSpace(rawPattern)
	if ig == "" {
		return false
	}
	ig = strings.TrimPrefix(filepath.ToSlash(ig), "./")
	ig = strings.TrimSuffix(ig, "/")

	// Exact segment / directory / prefix / suffix matching.
	if cleanPath == ig || strings.HasPrefix(cleanPath, ig+"/") || strings.Contains(cleanPath, "/"+ig+"/") || strings.HasSuffix(cleanPath, "/"+ig) {
		return true
	}

	// Support glob patterns (e.g. "*.gen.go", "**/mocks/**", "gen/*.go").
	if strings.ContainsAny(ig, "*?[") {
		if matched, err := path.Match(ig, cleanPath); err == nil && matched {
			return true
		}
		if matched, err := path.Match(ig, path.Base(cleanPath)); err == nil && matched {
			return true
		}
		if strings.Contains(ig, "**") {
			return matchDoublestar(ig, cleanPath)
		}
	}
	return false
}

// matchDoublestar matches simple glob patterns containing "**" segments deterministically without regex compilation.
func matchDoublestar(pattern, target string) bool {
	patSegs := strings.Split(pattern, "/")
	tgtSegs := strings.Split(target, "/")
	return matchSegs(patSegs, tgtSegs)
}

func matchSegs(pat, tgt []string) bool {
	pi, ti := 0, 0
	starP, starT := -1, -1
	for ti < len(tgt) {
		if pi < len(pat) && pat[pi] == "**" {
			starP = pi
			starT = ti
			pi++
			continue
		}
		if pi < len(pat) {
			if ok, err := path.Match(pat[pi], tgt[ti]); err == nil && ok {
				pi++
				ti++
				continue
			}
		}
		if starP >= 0 {
			pi = starP + 1
			starT++
			ti = starT
			continue
		}
		return false
	}
	for pi < len(pat) && pat[pi] == "**" {
		pi++
	}
	return pi == len(pat)
}
