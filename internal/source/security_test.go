package source

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/swastik2828/CodeScope/internal/config"
)

func TestSafeExtractorRejectsZipSlipAndAbsolutePaths(t *testing.T) {
	cases := []struct {
		name string
		path string
	}{
		{"relative traversal", "../../evil.txt"},
		{"nested traversal", "repo/../../../evil.txt"},
		{"backslash traversal", `repo\..\..\evil.txt`},
		{"absolute unix", "/etc/passwd"},
		{"windows drive", "C:/Windows/System32/bad.dll"},
		{"null byte", "good\x00evil.txt"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			zipPath := filepath.Join(tmp, "bad.zip")
			writeTestZip(t, zipPath, tc.path, []byte("payload"))

			ex := NewSafeExtractor(config.ResourceLimits{
				MaxFiles: 100, MaxFileSize: 1024 * 1024, MaxRepositorySize: 10 * 1024 * 1024,
			})
			if err := ex.Extract(zipPath, filepath.Join(tmp, "out")); err == nil {
				t.Fatalf("expected error for malicious path %q, got nil", tc.path)
			}
		})
	}
}

func TestSafeExtractorEnforcesSizeLimits(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "big.zip")
	writeTestZip(t, zipPath, "repo/large.txt", bytes.Repeat([]byte("A"), 2048))

	ex := NewSafeExtractor(config.ResourceLimits{
		MaxFiles: 10, MaxFileSize: 1024, MaxRepositorySize: 4096,
	})
	if err := ex.Extract(zipPath, filepath.Join(tmp, "out")); err == nil {
		t.Fatal("expected size limit error")
	}
}

func TestSafeExtractorSanitizesModeAndExtractsSafeFile(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "ok.zip")

	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	hdr := &zip.FileHeader{Name: "repo/hello.txt", Method: zip.Deflate}
	hdr.SetMode(0777 | os.ModeSetuid)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("hello"))
	_ = zw.Close()
	_ = f.Close()

	outDir := filepath.Join(tmp, "out")
	ex := NewSafeExtractor(config.ResourceLimits{
		MaxFiles: 10, MaxFileSize: 1024, MaxRepositorySize: 4096,
	})
	if err := ex.Extract(zipPath, outDir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	info, err := os.Stat(filepath.Join(outDir, "repo", "hello.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSetuid != 0 || info.Mode().Perm()&0111 != 0 {
		t.Fatalf("expected sanitized non-executable mode, got %v", info.Mode())
	}
}

func TestParseTargetRejectsInjection(t *testing.T) {
	badTargets := []string{
		"owner/repo/tree/--upload-pack=evil",
		"../evil/repo",
		"-owner/repo",
		"owner/re;po",
		"owner/repo/tree/a..b",
	}
	for _, target := range badTargets {
		if _, _, _, err := ParseTarget(target); err == nil {
			t.Errorf("expected error for unsafe target %q", target)
		}
	}
}

func writeTestZip(t *testing.T, zipPath, entryName string, body []byte) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(entryName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
