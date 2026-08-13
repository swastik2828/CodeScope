package source

import "context"

// ResolvedRepository represents a repository ready for the scanner.
type ResolvedRepository struct {
	Path     string
	Metadata map[string]string // e.g., branch, commit, repo name
	Cleanup  func()            // Executed via defer to remove temporary remote clones
}

// Resolver is the common interface for fetching repository data.
type Resolver interface {
	Resolve(ctx context.Context, target string) (*ResolvedRepository, error)
}