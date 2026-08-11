package metrics

import "github.com/swastik2828/CodeScope/internal/model"

type Engine struct {
	Result *model.AnalysisResult
}

func NewEngine(result *model.AnalysisResult) *Engine {
	return &Engine{Result: result}
}

func (e *Engine) Calculate() {
	var totalLines, totalFunctions, totalComplexity int

	for _, file := range e.Result.Files {
		totalLines += file.Lines
		totalFunctions += len(file.Functions)
		totalComplexity += file.Complexity
	}

	e.Result.Metrics.TotalFiles = len(e.Result.Files)
	e.Result.Metrics.TotalLines = totalLines
	e.Result.Metrics.TotalFunctions = totalFunctions
	e.Result.Metrics.TotalComplexity = totalComplexity


	score := 100
	score -= len(e.Result.Cycles) * 10

	if totalFunctions > 0 {
		avgComplexity := float64(totalComplexity) / float64(totalFunctions)
		if avgComplexity > 10 {
			score -= 15
		} else if avgComplexity > 5 {
			score -= 5
		}
	}

	if score < 0 {
		score = 0
	} else if score > 100 {
		score = 100
	}

	e.Result.Metrics.HealthScore = score
}
