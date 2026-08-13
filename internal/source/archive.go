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

// Extract safely unzips an archive to a destination directory, enforcing size and path rules.
func (e *SafeExtractor) Extract(archivePath, destDir string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()

	var totalExtractedSize int64
	var fileCount int

	for _, f := range r.File {
		fileCount++
		if fileCount > e.Limits.MaxFiles {
			return fmt.Errorf("archive exceeds maximum file count limit of %d", e.Limits.MaxFiles)
		}

		// Prevent path traversal vulnerabilities (Zip Slip)
		cleanPath := filepath.Clean(f.Name)
		if strings.Contains(cleanPath, "..") {
			return fmt.Errorf("invalid file path detected in archive: %s", f.Name)
		}

		targetPath := filepath.Join(destDir, cleanPath)

		if f.FileInfo().IsDir() {
			os.MkdirAll(targetPath, f.Mode())
			continue
		}

		// Enforce individual file size limit
		if f.FileInfo().Size() > e.Limits.MaxFileSize {
			return fmt.Errorf("file %s exceeds maximum file size limit", f.Name)
		}

		totalExtractedSize += f.FileInfo().Size()
		if totalExtractedSize > e.Limits.MaxRepositorySize {
			return fmt.Errorf("repository exceeds maximum total size limit of %d bytes", e.Limits.MaxRepositorySize)
		}

		if err := e.extractFile(f, targetPath); err != nil {
			return err
		}
	}

	return nil
}

func (e *SafeExtractor) extractFile(f *zip.File, dest string) error {
	os.MkdirAll(filepath.Dir(dest), 0755)
	
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
	if err != nil {
		return err
	}
	defer dst.Close()

	// Use io.CopyN to guarantee we never read more than the stated uncompressed size
	_, err = io.CopyN(dst, src, f.FileInfo().Size())
	return err
}