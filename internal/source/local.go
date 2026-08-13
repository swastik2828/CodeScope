package source

import (
	"context"
	"os"
	"path/filepath"
)

type LocalResolver struct{}

func NewLocalResolver() *LocalResolver {
	return &LocalResolver{}
}

func (r *LocalResolver) Resolve(ctx context.Context, target string) (*ResolvedRepository, error) {
	absPath, err := filepath.Abs(target)
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		return nil, os.ErrNotExist
	}

	return &ResolvedRepository{
		Path: absPath,
		Metadata: map[string]string{
			"type": "local",
		},
		Cleanup: func() {}, // No-op for local paths
	}, nil
}