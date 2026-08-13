package report

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/swastik2828/CodeScope/internal/model"
)

// ExportMarkdown generates a CI/CD friendly markdown summary for GitHub PRs or READMEs.
func ExportMarkdown(report model.AnalysisReport, outputDir string) error {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("# CodeScope Analysis: %s\n\n", report.Metadata.Name))
	sb.WriteString(fmt.Sprintf("**Health Score:** %d/100 (Confidence: %d%%)\n\n", report.Health.Overall, report.Health.Confidence))
	
	sb.WriteString("## Critical Issues\n")
	for _, issue := range report.Issues {
		if issue.Severity == "critical" {
			sb.WriteString(fmt.Sprintf("- **%s** in `%s`: %s\n", issue.Rule, issue.File, issue.Description))
		}
	}

	outPath := filepath.Join(outputDir, "codescope-summary.md")
	return os.WriteFile(outPath, []byte(sb.String()), 0644)
}