package report

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/swastik2828/CodeScope/internal/model"
)


func GenerateJSON(result *model.AnalysisResult, outputDir string) error {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}

	outputPath := filepath.Join(outputDir, "report.json")
	file, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", " ")
	return encoder.Encode(result)

}