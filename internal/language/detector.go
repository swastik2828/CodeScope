// Package language implements prioritized language detection (filename, extension, shebang).
package language

import (
	"bytes"
	"path/filepath"
	"strings"
)

type DetectionMethod string

const (
	DetectionMethodExplicit  DetectionMethod = "explicit"
	DetectionMethodFilename  DetectionMethod = "filename"
	DetectionMethodExtension DetectionMethod = "extension"
	DetectionMethodShebang   DetectionMethod = "shebang"
	DetectionMethodHeuristic DetectionMethod = "heuristic"
	DetectionMethodUnknown   DetectionMethod = "unknown"
)

const LanguageUnknown = "unknown"

type DetectionResult struct {
	LanguageID string          `json:"language"`
	Confidence float32         `json:"confidence"`
	Method     DetectionMethod `json:"method"`
	Supported  bool            `json:"supported"`
}

// knownExtensions lists widely recognized extensions so the detector can distinguish
// "recognized but unsupported" from "unknown" files without claiming parser support.
var knownExtensions = map[string]string{
	".go":   "go",
	".js":   "javascript",
	".jsx":  "javascript",
	".mjs":  "javascript",
	".cjs":  "javascript",
	".ts":   "typescript",
	".tsx":  "typescript",
	".mts":  "typescript",
	".cts":  "typescript",
	".py":   "python",
	".pyw":  "python",
	".java": "java",
	".c":    "c",
	".h":    "c",
	".cpp":  "cpp",
	".cc":   "cpp",
	".cxx":  "cpp",
	".hpp":  "cpp",
	".rs":   "rust",
	".php":  "php",
	".cs":   "csharp",
	".rb":   "ruby",
	".kt":   "kotlin",
	".swift": "swift",
	".sql":  "sql",
	".sh":   "shell",
	".bash": "shell",
	".html": "html",
	".htm":  "html",
	".css":  "css",
}

// knownFilenames lists extensionless filenames recognized as specific languages/formats.
var knownFilenames = map[string]string{
	"dockerfile": "dockerfile",
	"makefile":   "makefile",
	"jenkinsfile": "groovy",
	"rakefile":   "ruby",
	"gemfile":    "ruby",
}

type Detector struct {
	registry *Registry
}

func NewDetector(registry *Registry) *Detector {
	return &Detector{registry: registry}
}

func (d *Detector) isSupported(langID string) bool {
	if d.registry == nil || langID == "" || langID == LanguageUnknown {
		return false
	}
	return d.registry.IsSupported(langID)
}

func (d *Detector) Detect(path string, content []byte) DetectionResult {
	baseName := strings.ToLower(filepath.Base(path))
	ext := strings.ToLower(filepath.Ext(baseName))

	// 1. Registered exact filename mappings.
	if d.registry != nil {
		if langID, ok := d.registry.LookupByFilename(baseName); ok {
			return DetectionResult{
				LanguageID: langID,
				Confidence: 1.0,
				Method:     DetectionMethodFilename,
				Supported:  d.isSupported(langID),
			}
		}
	}

	// 2. Registered extension mappings.
	if d.registry != nil && ext != "" {
		if langID, ok := d.registry.LookupByExtension(ext); ok {
			return DetectionResult{
				LanguageID: langID,
				Confidence: 1.0,
				Method:     DetectionMethodExtension,
				Supported:  d.isSupported(langID),
			}
		}
	}

	// 3. Known (but possibly unsupported) filename mappings.
	if langID, ok := knownFilenames[baseName]; ok {
		return DetectionResult{
			LanguageID: langID,
			Confidence: 0.9,
			Method:     DetectionMethodFilename,
			Supported:  d.isSupported(langID),
		}
	}

	// 4. Known (but possibly unsupported) extension mappings.
	if ext != "" {
		if langID, ok := knownExtensions[ext]; ok {
			return DetectionResult{
				LanguageID: langID,
				Confidence: 0.9,
				Method:     DetectionMethodExtension,
				Supported:  d.isSupported(langID),
			}
		}
	}

	// 5. Shebang detection (useful for extensionless scripts).
	if bytes.HasPrefix(content, []byte("#!")) {
		if langID := detectShebang(content); langID != "" {
			return DetectionResult{
				LanguageID: langID,
				Confidence: 0.95,
				Method:     DetectionMethodShebang,
				Supported:  d.isSupported(langID),
			}
		}
	}

	return DetectionResult{
		LanguageID: LanguageUnknown,
		Confidence: 0.0,
		Method:     DetectionMethodUnknown,
		Supported:  false,
	}
}

func detectShebang(content []byte) string {
	line := string(bytes.SplitN(content, []byte("\n"), 2)[0])
	line = strings.TrimSpace(strings.TrimPrefix(line, "#!"))
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}

	interp := filepath.Base(fields[0])
	if interp == "env" && len(fields) > 1 {
		// Handle flags like `#!/usr/bin/env -S python3`.
		for _, f := range fields[1:] {
			if strings.HasPrefix(f, "-") {
				continue
			}
			interp = filepath.Base(f)
			break
		}
	}

	interp = strings.ToLower(interp)
	switch {
	case strings.HasPrefix(interp, "python"):
		return "python"
	case interp == "node" || interp == "nodejs" || interp == "deno" || interp == "bun":
		return "javascript"
	case interp == "ts-node" || interp == "tsx":
		return "typescript"
	case interp == "bash" || interp == "sh" || interp == "zsh" || interp == "dash":
		return "shell"
	case interp == "ruby":
		return "ruby"
	default:
		return ""
	}
}

// KnownLanguageForExtension returns the recognized language ID for an extension, if known.
func KnownLanguageForExtension(ext string) (string, bool) {
	lang, ok := knownExtensions[normalizeExt(ext)]
	return lang, ok
}