package architecture

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"path/filepath"
	"strings"
)

// matchGlob matches a slash-normalized path against a glob pattern supporting "*", "?", and "**".
func matchGlob(pattern, target string) bool {
	pat := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(pattern)), "./")
	pat = strings.TrimSuffix(pat, "/")
	tgt := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(target)), "./")
	if pat == "" {
		return false
	}
	if pat == tgt {
		return true
	}
	if !strings.ContainsAny(pat, "*?[") {
		return tgt == pat || strings.HasPrefix(tgt, pat+"/") || strings.Contains(tgt, "/"+pat+"/") || strings.HasSuffix(tgt, "/"+pat)
	}
	if !strings.Contains(pat, "**") {
		if ok, err := path.Match(pat, tgt); err == nil && ok {
			return true
		}
		if ok, err := path.Match(pat, path.Base(tgt)); err == nil && ok {
			return true
		}
		return false
	}
	patSegs := strings.Split(pat, "/")
	tgtSegs := strings.Split(tgt, "/")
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

func isTestFile(relPath string) bool {
	lower := strings.ToLower(filepath.ToSlash(relPath))
	base := path.Base(lower)
	switch {
	case strings.HasSuffix(base, "_test.go"):
		return true
	case strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"):
		return true
	case strings.HasSuffix(base, "_test.py"):
		return true
	case strings.Contains(base, ".test.") || strings.Contains(base, ".spec."):
		return true
	case strings.Contains(lower, "/__tests__/") || strings.HasPrefix(lower, "__tests__/"):
		return true
	case strings.Contains(lower, "/tests/") || strings.HasPrefix(lower, "tests/"):
		return true
	case strings.Contains(lower, "/testdata/") || strings.HasPrefix(lower, "testdata/"):
		return true
	default:
		return false
	}
}

func stableHash(parts ...string) string {
	h := sha256.New()
	for i, p := range parts {
		if i > 0 {
			_, _ = h.Write([]byte{'|'})
		}
		_, _ = h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func severityRank(sev string) int {
	switch normalizeSeverity(sev) {
	case SeverityCritical:
		return 5
	case SeverityHigh:
		return 4
	case SeverityMedium:
		return 3
	case SeverityLow:
		return 2
	case SeverityInformational:
		return 1
	default:
		return 0
	}
}

func normalizeSeverity(sev string) string {
	switch strings.ToLower(strings.TrimSpace(sev)) {
	case "critical":
		return SeverityCritical
	case "high":
		return SeverityHigh
	case "medium":
		return SeverityMedium
	case "low":
		return SeverityLow
	case "info", "informational":
		return SeverityInformational
	default:
		return SeverityMedium
	}
}

func moduleDir(relPath string) string {
	dir := filepath.ToSlash(path.Dir(filepath.ToSlash(relPath)))
	if dir == "." || dir == "" || dir == "/" {
		return "root"
	}
	return strings.TrimPrefix(dir, "./")
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clamp100(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func capitalize(s string) string {
	if s == "" {
		return ""
	}
	words := strings.Fields(strings.ReplaceAll(s, "_", " "))
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}
