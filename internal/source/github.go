package source

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/swastik2828/CodeScope/internal/config"
)

type GitHubResolver struct {
	Token  string
	Branch string
}

func NewGitHubResolver(token string) *GitHubResolver {
	return &GitHubResolver{Token: token}
}

func NewGitHubResolverWithBranch(token, branch string) *GitHubResolver {
	return &GitHubResolver{Token: token, Branch: branch}
}

// ParseTarget extracts owner, repo name, and optional branch from a repository specification string.
func ParseTarget(target string) (owner, repo, branch string, err error) {
	clean := strings.TrimSpace(target)
	if idx := strings.IndexAny(clean, "?#"); idx >= 0 {
		clean = clean[:idx]
	}
	clean = strings.TrimPrefix(clean, "https://")
	clean = strings.TrimPrefix(clean, "http://")
	clean = strings.TrimPrefix(clean, "git@github.com:")
	clean = strings.TrimPrefix(clean, "www.github.com/")
	clean = strings.TrimPrefix(clean, "github.com/")
	clean = strings.TrimSuffix(clean, ".git")
	clean = strings.TrimSuffix(clean, "/")

	parts := strings.Split(clean, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", fmt.Errorf("invalid github repository format %q, expected 'owner/repo' or 'github.com/owner/repo'", target)
	}

	owner = parts[0]
	repo = parts[1]

	if len(parts) >= 4 && parts[2] == "tree" {
		branch = strings.Join(parts[3:], "/")
	}

	return owner, repo, branch, nil
}

func (r *GitHubResolver) Resolve(ctx context.Context, target string) (*ResolvedRepository, error) {
	owner, repo, parsedBranch, err := ParseTarget(target)
	if err != nil {
		return nil, err
	}

	branch := r.Branch
	if branch == "" {
		branch = parsedBranch
	}

	tempDir, err := os.MkdirTemp("", "codescope-github-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp directory: %w", err)
	}

	repoURL := fmt.Sprintf("https://github.com/%s/%s.git", owner, repo)

	targetCloneDir := filepath.Join(tempDir, "repo")

	// Strategy 1: Git clone
	cloneSuccess := false
	if _, lookErr := exec.LookPath("git"); lookErr == nil {
		args := []string{"clone", "--depth", "1", "--single-branch"}
		if branch != "" {
			args = append(args, "-b", branch)
		}
		args = append(args, repoURL, targetCloneDir)

		cmd := exec.CommandContext(ctx, "git", args...)
		if err := cmd.Run(); err == nil {
			cloneSuccess = true
		} else if branch != "" {
			// Fall back to cloning the repository's default branch if the requested branch was not found.
			_ = os.RemoveAll(targetCloneDir)
			cmdFallback := exec.CommandContext(ctx, "git", "clone", "--depth", "1", repoURL, targetCloneDir)
			if cmdFallback.Run() == nil {
				cloneSuccess = true
				branch = ""
			}
		}
	}

	if cloneSuccess {
		if branch == "" {
			branch = "default"
		}
		return &ResolvedRepository{
			Path: targetCloneDir,
			Metadata: map[string]string{
				"type":       "github",
				"repository": fmt.Sprintf("%s/%s", owner, repo),
				"branch":     branch,
			},
			Cleanup: func() {
				os.RemoveAll(tempDir)
			},
		}, nil
	}

	// Strategy 2: Download Zip archive over HTTP
	var branchesToTry []string
	if branch != "" {
		branchesToTry = append(branchesToTry, branch)
	}
	if branch != "main" {
		branchesToTry = append(branchesToTry, "main")
	}
	if branch != "master" {
		branchesToTry = append(branchesToTry, "master")
	}

	var zipBytes []byte
	var downloadErr error

	token := r.Token
	if token == "" {
		token = os.Getenv("GITHUB_TOKEN")
	}

	for _, b := range branchesToTry {
		zipURL := fmt.Sprintf("https://github.com/%s/%s/archive/refs/heads/%s.zip", owner, repo, b)
		zipBytes, downloadErr = downloadFile(ctx, zipURL, token)
		if downloadErr == nil {
			branch = b
			break
		}
		apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/zipball/%s", owner, repo, b)
		zipBytes, downloadErr = downloadFile(ctx, apiURL, token)
		if downloadErr == nil {
			branch = b
			break
		}
	}

	if downloadErr != nil || len(zipBytes) == 0 {
		os.RemoveAll(tempDir)
		return nil, fmt.Errorf("failed to fetch github repository %s/%s via git or zip download: %v", owner, repo, downloadErr)
	}

	zipFilePath := filepath.Join(tempDir, "repo.zip")
	if err := os.WriteFile(zipFilePath, zipBytes, 0644); err != nil {
		os.RemoveAll(tempDir)
		return nil, fmt.Errorf("failed to save repository zip file: %w", err)
	}

	extractDir := filepath.Join(tempDir, "src")
	if err := os.MkdirAll(extractDir, 0755); err != nil {
		os.RemoveAll(tempDir)
		return nil, fmt.Errorf("failed to create extract directory: %w", err)
	}

	extractor := NewSafeExtractor(config.ResourceLimits{
		MaxFiles:          100000,
		MaxFileSize:       10 * 1024 * 1024,
		MaxRepositorySize: 500 * 1024 * 1024,
	})

	if err := extractor.Extract(zipFilePath, extractDir); err != nil {
		os.RemoveAll(tempDir)
		return nil, fmt.Errorf("failed to extract repository zip: %w", err)
	}

	repoPath := extractDir
	entries, readErr := os.ReadDir(extractDir)
	if readErr == nil && len(entries) == 1 && entries[0].IsDir() {
		repoPath = filepath.Join(extractDir, entries[0].Name())
	}

	return &ResolvedRepository{
		Path: repoPath,
		Metadata: map[string]string{
			"type":       "github",
			"repository": fmt.Sprintf("%s/%s", owner, repo),
			"branch":     branch,
		},
		Cleanup: func() {
			os.RemoveAll(tempDir)
		},
	}, nil
}

func downloadFile(ctx context.Context, url, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "CodeScope-CLI")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP GET %s returned status %d", url, resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}