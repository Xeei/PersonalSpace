// Package config reads the owner's settings file. It never holds secrets.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// DefaultPort is the port the Dashboard listens on when the config file sets none.
const DefaultPort = 8765

// Config is the owner's settings.
type Config struct {
	Port     int      `toml:"port"`
	Calendar Calendar `toml:"calendar"`
}

// Calendar holds the Calendar Widget's settings.
type Calendar struct {
	// IDs are the Google calendars to show; "primary" is the owner's own.
	IDs []string `toml:"ids"`
}

func defaults() Config {
	return Config{Port: DefaultPort, Calendar: Calendar{IDs: []string{"primary"}}}
}

// Load reads the config file at path. A missing file gives the defaults; a file
// that can't be read or holds bad values is an error that names the file.
func Load(path string) (Config, error) {
	cfg := defaults()

	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("config file %s: %w", path, err)
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("config file %s: port %d is not between 1 and 65535", path, cfg.Port)
	}
	if len(cfg.Calendar.IDs) == 0 {
		return Config{}, fmt.Errorf("config file %s: calendar ids is empty; list at least one calendar, such as \"primary\"", path)
	}
	return cfg, nil
}

// DefaultPath is where the config file lives: ~/.config/personalspace/config.toml.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("finding the home folder for the config file: %w", err)
	}
	return filepath.Join(home, ".config", "personalspace", "config.toml"), nil
}
