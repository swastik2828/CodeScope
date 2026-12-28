package scanner

import (
	"path/filepath"

	"github.com/swastik2828/CodeScope/internal/language"
)

var languageDisplayNames = map[string]string{
	"go":         "Go",
	"javascript": "JavaScript",
	"typescript": "TypeScript",
	"python":     "Python",
	"java":       "Java",
	"c":          "C",
	"cpp":        "C++",
	"rust":       "Rust",
	"php":        "PHP",
	"csharp":     "C#",
	"sql":        "SQL",
	"shell":      "Shell",
	"ruby":       "Ruby",
	"kotlin":     "Kotlin",
	"swift":      "Swift",
	"html":       "HTML",
	"css":        "CSS",
}

func detectLanguage(filename string) string {
	ext := filepath.Ext(filename)
	if langID, ok := language.KnownLanguageForExtension(ext); ok {
		if display, exists := languageDisplayNames[langID]; exists {
			return display
		}
		return langID
	}
	return "Unknown"
}