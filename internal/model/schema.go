package model

import (
	"time"

	"github.com/swastik2828/CodeScope/internal/architecture"
)

// Schema definitions for Versioned JSON output.
const (
	CurrentSchemaVersion = "2.1"
	ToolName             = "CodeScope"
	ToolVersion          = "2.1.0"
)

type AnalysisReport struct {
	SchemaVersion     string               `json:"schemaVersion"`
	Tool              ToolMetadata         `json:"tool"`
	Metadata          RepoMetadata         `json:"metadata"`
	Source            SourceMetadata       `json:"source"`
	Languages         map[string]Lang      `json:"languages"`
	LanguagesDetected map[string]int       `json:"languagesDetected,omitempty"`
	Files             []FileNode           `json:"files"`
	Graph             DependencyGraph      `json:"graph"`
	Issues            []Issue              `json:"issues"`
	Health            HealthScore          `json:"health"`
	Architecture      *architecture.Report `json:"architecture,omitempty"`
	Partial           bool                 `json:"partial,omitempty"`
	Diagnostics       []FileDiagnostic     `json:"diagnostics,omitempty"`
	Skipped           []SkippedFile        `json:"skipped,omitempty"`
	SkippedFiles      int                  `json:"skippedFiles,omitempty"`
	SupportedFiles    int                  `json:"supportedFiles,omitempty"`
	UnsupportedFiles  int                  `json:"unsupportedFiles,omitempty"`
	UnknownFiles      int                  `json:"unknownFiles,omitempty"`
}

type FileDiagnostic struct {
	Path     string `json:"path"`
	Language string `json:"language,omitempty"`
	Stage    string `json:"stage"`
	Category string `json:"category,omitempty"`
	Status   string `json:"status,omitempty"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Message  string `json:"message"`
}

type SkippedFile struct {
	Path     string `json:"path"`
	Language string `json:"language,omitempty"`
	Category string `json:"category,omitempty"`
	Reason   string `json:"reason"`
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
	Percentage  float64 `json:"percentage"`
	Lines       int     `json:"lines"`
	Files       int     `json:"files"`
	Functions   int     `json:"functions,omitempty"`
	Methods     int     `json:"methods,omitempty"`
	Classes     int     `json:"classes,omitempty"`
	Structs     int     `json:"structs,omitempty"`
	Interfaces  int     `json:"interfaces,omitempty"`
	Enums       int     `json:"enums,omitempty"`
	TypeAliases int     `json:"typeAliases,omitempty"`
	Imports     int     `json:"imports,omitempty"`
	Exports     int     `json:"exports,omitempty"`
	Complexity  int     `json:"complexity,omitempty"`
}
