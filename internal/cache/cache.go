package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/swastik2828/CodeScope/internal/model"
)

type CacheManager struct {
	CacheDir string
}

func NewCacheManager() (*CacheManager, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	
	cacheDir := filepath.Join(home, ".codescope", "cache")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return nil, err
	}

	return &CacheManager{CacheDir: cacheDir}, nil
}

// HashFile generates a SHA-256 hash of a file's contents for cache invalidation.
func (c *CacheManager) HashFile(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

// Get retrieves a cached FileNode if the hash matches.
func (c *CacheManager) Get(fileHash string) (*model.FileNode, bool) {
	cachePath := filepath.Join(c.CacheDir, fileHash+".json")
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return nil, false
	}

	var node model.FileNode
	if err := json.Unmarshal(data, &node); err != nil {
		return nil, false
	}

	return &node, true
}

// Set stores a parsed FileNode in the cache.
func (c *CacheManager) Set(fileHash string, node model.FileNode) error {
	cachePath := filepath.Join(c.CacheDir, fileHash+".json")
	data, err := json.Marshal(node)
	if err != nil {
		return err
	}
	return os.WriteFile(cachePath, data, 0644)
}