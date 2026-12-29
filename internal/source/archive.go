package source

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/swastik2828/CodeScope/internal/config"
)

// SafeExtractor handles the decompression of downloaded repositories with strict limits.
type SafeExtractor struct {
	Limits config.ResourceLimits
}

func NewSafeExtractor(limits config.ResourceLimits) *SafeExtractor {
	return &SafeExtractor{Limits: limits}
}

// Extract safely unzips an archive to a destination directory, enforcing size, mode, and path rules.
func (e *SafeExtractor) Extract(archivePath, destDir string) error {
	maxFiles := e.Limits.MaxFiles
	if maxFiles <= 0 {
		maxFiles = 100000
	}
	maxFileSize := e.Limits.MaxFileSize
	if maxFileSize <= 0 {
		maxFileSize = 10 * 1024 * 1024
	}
	maxRepoSize := e.Limits.MaxRepositorySize
	if maxRepoSize <= 0 {
		maxRepoSize = 500 * 1024 * 1024
	}

	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return fmt.Errorf("resolve extract root: %w", err)
	}
	if err := os.MkdirAll(absDest, 0750); err != nil {
		return fmt.Errorf("create extract root: %w", err)
	}

	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()

	var totalExtractedSize int64
	var fileCount int

	for _, f := range r.File {
		fileCount++
		if fileCount > maxFiles {
			return fmt.Errorf("archive exceeds maximum file count limit of %d", maxFiles)
		}

		// Reject symlink entries in untrusted archives to prevent traversal after extraction.
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}

		targetPath, err := safeJoin(absDest, f.Name)
		if err != nil {
			return err
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(targetPath, 0750); err != nil {
				return fmt.Errorf("create directory %s: %w", f.Name, err)
			}
			continue
		}

		// Pre-check declared header size as an early rejection; extractFile enforces actual bytes read.
		if f.UncompressedSize64 > uint64(maxFileSize) {
			return fmt.Errorf("file %s exceeds maximum file size limit of %d bytes", f.Name, maxFileSize)
		}

		remainingRepo := maxRepoSize - totalExtractedSize
		if remainingRepo < 0 {
			return fmt.Errorf("repository exceeds maximum total size limit of %d bytes", maxRepoSize)
		}
		perFileCap := maxFileSize
		if remainingRepo < perFileCap {
			perFileCap = remainingRepo
		}

		written, err := e.extractFile(f, targetPath, perFileCap)
		if err != nil {
			return err
		}
		totalExtractedSize += written
		if totalExtractedSize > maxRepoSize {
			return fmt.Errorf("repository exceeds maximum total size limit of %d bytes", maxRepoSize)
		}
	}

	return nil
}

// safeJoin verifies that relName resolves strictly within absRoot, rejecting absolute paths and Zip Slip traversals.
func safeJoin(absRoot, relName string) (string, error) {
	if relName == "" || strings.ContainsRune(relName, '\x00') {
		return "", fmt.Errorf("invalid file path detected in archive: %q", relName)
	}
	// Normalize Windows-style separators so traversal cannot hide behind backslashes on Unix.
	normalized := strings.ReplaceAll(relName, `\`, "/")
	if strings.HasPrefix(normalized, "/") || filepath.IsAbs(relName) {
		return "", fmt.Errorf("absolute path detected in archive: %s", relName)
	}
	// Reject Windows drive-letter paths (e.g. "C:/foo").
	if len(normalized) >= 2 && normalized[1] == ':' {
		return "", fmt.Errorf("drive-qualified path detected in archive: %s", relName)
	}

	cleanRel := filepath.Clean(filepath.FromSlash(normalized))
	targetPath := filepath.Join(absRoot, cleanRel)

	rel, err := filepath.Rel(absRoot, targetPath)
	if err != nil {
		return "", fmt.Errorf("invalid file path detected in archive: %s", relName)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path traversal detected in archive: %s", relName)
	}
	return targetPath, nil
}

func (e *SafeExtractor) extractFile(f *zip.File, dest string, limit int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0750); err != nil {
		return 0, fmt.Errorf("create parent directory for %s: %w", f.Name, err)
	}

	src, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer src.Close()

	// Never propagate untrusted setuid/setgid/executable mode bits from downloaded archives.
	dst, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0640)
	if err != nil {
		return 0, err
	}
	defer dst.Close()

	// Read at most limit+1 bytes to detect zip bombs that lie about uncompressed size.
	written, err := io.Copy(dst, io.LimitReader(src, limit+1))
	if err != nil {
		return written, err
	}
	if written > limit {
		_ = dst.Close()
		_ = os.Remove(dest)
		return written, fmt.Errorf("file %s exceeds extraction size limit of %d bytes", f.Name, limit)
	}
	return written, dst.Close()
}
