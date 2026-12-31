package config

import (
	"os"
	"path/filepath"
)

func Dir() string {
	if dir := os.Getenv("DCS_CONFIG_DIR"); dir != "" {
		return dir
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "dcs")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".dcs")
	}
	return filepath.Join(home, ".dcs")
}

func FilePath() string {
	return filepath.Join(Dir(), "config.json")
}

func ProjectFilePath(dir string) string {
	return filepath.Join(dir, ".dcs.json")
}
