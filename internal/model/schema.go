package model

import "time"

// Schema definitions for Versioned JSON output
const (
	CurrentSchemaVersion = "2.0"
	ToolName             = "CodeScope"
	ToolVersion          = "2.0.0"
)

type AnalysisReport struct {
	SchemaVersion string           `json:"schemaVersion"`
	Tool          ToolMetadata     `json:"tool"`
	Metadata      RepoMetadata     `json:"metadata"`
	Source        SourceMetadata   `json:"source"`
	Languages     map[string]Lang  `json:"languages"`
	Files         []FileNode       `json:"files"`
	Graph         DependencyGraph  `json:"graph"`
	Issues        []Issue          `json:"issues"`
	Health        HealthScore      `json:"health"`
	Partial       bool             `json:"partial,omitempty"`
	Diagnostics   []FileDiagnostic `json:"diagnostics,omitempty"`
	SkippedFiles  int              `json:"skippedFiles,omitempty"`
}

type FileDiagnostic struct {
	Path     string `json:"path"`
	Language string `json:"language,omitempty"`
	Stage    string `json:"stage"`
	Message  string `json:"message"`
}

type ToolMetadata struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type RepoMetadata struct {
	Name            string `json:"name"`
	Root            string `json:"root"`
	FileCount       int    `json:"fileCount"`
	SourceFileCount int    `json:"sourceFileCount"`
}

type SourceMetadata struct {
	Type       string    `json:"type"` // "local" or "github"
	Path       string    `json:"path,omitempty"`
	Repository string    `json:"repository,omitempty"`
	URL        string    `json:"url,omitempty"`
	Branch     string    `json:"branch,omitempty"`
	Commit     string    `json:"commit,omitempty"`
	AnalyzedAt time.Time `json:"analyzedAt"`
}

type Lang struct {
	Percentage float64 `json:"percentage"`
	Lines      int     `json:"lines"`
	Files      int     `json:"files"`
}