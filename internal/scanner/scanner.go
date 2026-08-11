package scanner

import (
	"os"
	"path/filepath"

	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/model"
)

type Scanner struct {
	RootPath string
	ConfigPath string
	Cfg *config.Config
}

func NewScanner(rootPath string, configPath string) *Scanner {
	cfg := &config.Config{}
	if configPath != "" {
		loadedCfg, err := config.LoadConfig(configPath)
		if err == nil {
			cfg = loadedCfg
		}
	}
	return &Scanner{
		RootPath: rootPath,
		ConfigPath: configPath,
		Cfg: cfg,
	}
}

func (s *Scanner) Scan() (*model.Repository, error) {
	repo := &model.Repository{
		Root: s.RootPath,
	}

	var files []model.File
	languageMap := make(map[string]int)

	err := filepath.Walk(s.RootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}

		if info.IsDir() {
			if isIgnored(path, s.Cfg.Ignore) {
				return filepath.SkipDir
			}
			return nil
		}

		if isIgnored(path, s.Cfg.Ignore) {
			return nil
		}

		lang := detectLanguage(info.Name())
		if lang != "Unknown" {
			languageMap[lang]++
			files = append(files, model.File{
				Path: path, 
				Language: lang,
			})
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	repo.Files = files
	for name, count := range languageMap {
		repo.Languages = append(repo.Languages, model.Language{
			Name: name,
			Count: count,
		})
	}
	return repo, nil
}