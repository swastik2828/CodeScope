package model

type HealthScore struct {
	Overall    int                 `json:"overall"`
	Confidence int                 `json:"confidence"`
	Dimensions map[string]Dimension `json:"dimensions"`
}

type Dimension struct {
	Score      int        `json:"score"`
	Confidence int        `json:"confidence"`
	Evidence   []Evidence `json:"evidence"`
}

type Evidence struct {
	Type        string `json:"type"` // "positive", "negative", "neutral"
	Description string `json:"description"`
}

type Issue struct {
	ID             string `json:"id"`
	Rule           string `json:"rule"`
	Severity       string `json:"severity"` // "critical", "high", "medium", "low", "info"
	Category       string `json:"category"`
	File           string `json:"file"`
	Symbol         string `json:"symbol,omitempty"`
	Description    string `json:"description"`
	Recommendation string `json:"recommendation"`
}