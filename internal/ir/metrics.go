package ir

import "strings"

// CountLines computes basic total/blank/comment/code line metrics using single-line
// and optional block-comment delimiters.
func CountLines(source []byte, lineComment, blockStart, blockEnd string) LineMetrics {
	if len(source) == 0 {
		return LineMetrics{}
	}

	normalized := strings.ReplaceAll(string(source), "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	// Avoid counting a trailing empty slice after a final newline.
	normalized = strings.TrimSuffix(normalized, "\n")
	lines := strings.Split(normalized, "\n")

	var metrics LineMetrics
	metrics.Total = len(lines)
	inBlock := false

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			metrics.Blank++
			continue
		}

		if inBlock {
			metrics.Comment++
			if blockEnd != "" && strings.Contains(trimmed, blockEnd) {
				inBlock = false
			}
			continue
		}

		if lineComment != "" && strings.HasPrefix(trimmed, lineComment) {
			metrics.Comment++
			continue
		}

		if blockStart != "" && strings.HasPrefix(trimmed, blockStart) {
			metrics.Comment++
			if blockEnd != "" && !strings.Contains(trimmed[len(blockStart):], blockEnd) {
				inBlock = true
			}
			continue
		}

		metrics.Code++
	}

	return metrics
}
