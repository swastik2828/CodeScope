package metrics

import (
	"fmt"

	"github.com/swastik2828/CodeScope/internal/model"
)

type HealthEngine struct {
	Weights map[string]float64
}

func NewHealthEngine() *HealthEngine {
	return &HealthEngine{
		Weights: map[string]float64{
			"Complexity":      0.25,
			"Coupling":        0.20,
			"Architecture":    0.20,
			"Maintainability": 0.15,
			"Documentation":   0.10,
			"Testing":         0.10,
		},
	}
}

func (he *HealthEngine) Calculate(files []model.FileNode, cycles [][]string) model.HealthScore {
	dimensions := make(map[string]model.Dimension)

	if len(files) == 0 {
		dimensions["Complexity"] = model.Dimension{
			Score:      0,
			Confidence: 0,
			Evidence: []model.Evidence{{
				Type:        "neutral",
				Description: "No supported source files were analyzed.",
			}},
		}
		dimensions["Coupling"] = model.Dimension{
			Score:      0,
			Confidence: 0,
			Evidence: []model.Evidence{{
				Type:        "neutral",
				Description: "Dependency graph could not be evaluated without analyzed files.",
			}},
		}
		return model.HealthScore{
			Overall:    0,
			Confidence: 0,
			Dimensions: dimensions,
		}
	}

	// 1. Calculate Complexity Dimension
	compScore, compEv := he.calculateComplexity(files)
	dimensions["Complexity"] = model.Dimension{
		Score:      compScore,
		Confidence: 90, // High confidence for static AST metrics
		Evidence:   compEv,
	}

	// 2. Calculate Coupling Dimension based on Graph cycles
	coupScore, coupEv := he.calculateCoupling(cycles)
	dimensions["Coupling"] = model.Dimension{
		Score:      coupScore,
		Confidence: 85,
		Evidence:   coupEv,
	}

	// Aggregate Overall Score
	var overall float64
	var totalWeight float64

	for name, dim := range dimensions {
		weight := he.Weights[name]
		overall += float64(dim.Score) * weight
		totalWeight += weight
	}

	// Normalize if some dimensions are missing/unknown
	finalScore := 0
	if totalWeight > 0 {
		finalScore = int(overall / totalWeight)
	}

	return model.HealthScore{
		Overall:    finalScore,
		Confidence: 80, // Aggregate confidence
		Dimensions: dimensions,
	}
}

func (he *HealthEngine) calculateComplexity(files []model.FileNode) (int, []model.Evidence) {
	highComplexityCount := 0
	totalFuncs := 0

	for _, file := range files {
		for _, fn := range file.Functions {
			totalFuncs++
			if fn.Complexity > 20 {
				highComplexityCount++
			}
		}
		for _, cls := range file.Classes {
			if cls.Complexity > 20 {
				highComplexityCount++
			}
		}
	}

	var evidence []model.Evidence
	score := 100

	if highComplexityCount > 0 {
		deduction := highComplexityCount * 5
		if deduction > 70 {
			deduction = 70
		}
		score -= deduction
		evidence = append(evidence, model.Evidence{
			Type:        "negative",
			Description: fmt.Sprintf("Found %d symbol(s) exhibiting critical complexity (>20) across %d functions/methods.", highComplexityCount, totalFuncs),
		})
	} else {
		evidence = append(evidence, model.Evidence{
			Type:        "positive",
			Description: "All analyzed functions and methods exhibit manageable cyclomatic complexity (<=20).",
		})
	}

	if score < 0 {
		score = 0
	}
	return score, evidence
}

func (he *HealthEngine) calculateCoupling(cycles [][]string) (int, []model.Evidence) {
	var evidence []model.Evidence
	score := 100

	if len(cycles) > 0 {
		score -= len(cycles) * 15 // Deduct points per cycle
		evidence = append(evidence, model.Evidence{
			Type:        "negative",
			Description: "Circular dependencies detected, indicating high coupling.",
		})
	} else {
		evidence = append(evidence, model.Evidence{
			Type:        "positive",
			Description: "No circular dependencies found.",
		})
	}

	if score < 0 {
		score = 0
	}
	return score, evidence
}
