package model

type Metrics struct {
	TotalFiles        int
	TotalLines        int
	TotalFunctions    int
	TotalDependencies int
	TotalComplexity   int
	HealthScore       int
}

type AnalysisResult struct {
	RepositoryName string
	Files          []ParsedFile
	Languages      []Language
	Metrics        Metrics
	Cycles         [][]string
}