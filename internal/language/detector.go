// this file implements the priotized detection startegy
package language

import (
	"bytes"
	"path/filepath"
	"strings"
)

type DetectionMethod string 

const (
	DetectionMethodExplicit DetectionMethod = "explicit"
	DetectionMethodFilename DetectionMethod = "filename"
	DetectionMethodExtension DetectionMethod = "extension"
	DetectionMethodShebang DetectionMethod = "shebang"
	DetectionMethodHeuristic DetectionMethod = "heuristic"
	DetectionMethodUnknown DetectionMethod = "unknown"
)

type DetectionResult struct {
	LanguageID string `json:"language"`
	Confidence float32 `json:"confidence"`
	Method DetectionMethod `json:"method"`
}

type Detector struct {
	registry *Registry
}

func NewDetector(registry *Registry) *Detector {
	return &Detector{registry: registry}
}

func (d *Detector) Detect(path string, content []byte) DetectionResult {
	d.registry.mu.RLock()
	defer d.registry.mu.RUnlock()

	baseName := strings.ToLower(filepath.Base(path))

	if langID, ok := d.registry.filenameMap[baseName]; ok {
		return DetectionResult{
			LanguageID: langID,
			Confidence: 1.0,
			Method: DetectionMethodFilename,
		}
	}

	if bytes.HasPrefix(content, []byte("#!")) {
		firstLine := string(bytes.SplitN(content, []byte("\n"), 2)[0])
		if strings.Contains(firstLine, "python") {
			return DetectionResult{LanguageID: "python", Confidence: 0.95, Method: DetectionMethodShebang}
		}
		if strings.Contains(firstLine, "node") {
			return DetectionResult{LanguageID: "javascript", Confidence: 0.95, Method: DetectionMethodShebang}
		}
		if strings.Contains(firstLine, "bash") || strings.Contains(firstLine, "sh") {
			return DetectionResult{LanguageID: "shell", Confidence: 0.95, Method: DetectionMethodShebang}
		}
	}
	return DetectionResult{LanguageID: "unknown", Confidence: 0.0, Method: DetectionMethodUnknown}
}