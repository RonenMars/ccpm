// Package repos handles discovery and configuration of the managed plugin repos.
package repos

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// The three repos ccpm manages. Order matters for display.
var ManagedNames = []string{
	"npm-registry-manager",
	"npm-package-owner",
	"claude-marketplace",
}

// Kind classifies a repo so version logic knows how to treat it.
type Kind int

const (
	KindPlugin Kind = iota // has .claude-plugin/plugin.json
	KindMarketplace        // has .claude-plugin/marketplace.json
)

func (k Kind) String() string {
	if k == KindMarketplace {
		return "marketplace"
	}
	return "plugin"
}

// Repo is one managed repository on disk.
type Repo struct {
	Name string
	Path string
	Kind Kind
}

// Config is the optional persisted config (paths override).
type Config struct {
	// Paths maps repo name -> absolute path. Overrides auto-discovery.
	Paths map[string]string `json:"paths"`
}

// configPath returns the path to ccpm's config file.
func configPath() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "ccpm", "config.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "ccpm", "config.json")
}

// loadConfig reads the config file if present. Missing file is not an error.
func loadConfig() (*Config, error) {
	p := configPath()
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{Paths: map[string]string{}}, nil
		}
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p, err)
	}
	if c.Paths == nil {
		c.Paths = map[string]string{}
	}
	return &c, nil
}

// SaveConfig writes the config file, creating the directory if needed.
func SaveConfig(c *Config) error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// classify inspects a directory and returns its Kind, or false if it's not a
// managed plugin/marketplace repo.
func classify(path string) (Kind, bool) {
	if _, err := os.Stat(filepath.Join(path, ".claude-plugin", "marketplace.json")); err == nil {
		return KindMarketplace, true
	}
	if _, err := os.Stat(filepath.Join(path, ".claude-plugin", "plugin.json")); err == nil {
		return KindPlugin, true
	}
	return KindPlugin, false
}

// Discover finds the three managed repos. Resolution order per repo:
//  1. explicit path from config
//  2. sibling directory of ccpm (shared parent)
//  3. sibling directory of the current working directory's parent
//
// It returns the repos it found, plus a list of names it couldn't locate.
func Discover() ([]Repo, []string, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, nil, err
	}

	// Candidate parent directories to scan for siblings.
	var parents []string
	if exe, err := os.Executable(); err == nil {
		// parent of the dir containing the binary
		parents = append(parents, filepath.Dir(filepath.Dir(exe)))
	}
	if wd, err := os.Getwd(); err == nil {
		parents = append(parents, wd, filepath.Dir(wd))
	}

	var found []Repo
	var missing []string

	for _, name := range ManagedNames {
		// 1. config override
		if p, ok := cfg.Paths[name]; ok && p != "" {
			if kind, valid := classify(p); valid {
				found = append(found, Repo{Name: name, Path: p, Kind: kind})
				continue
			}
		}

		// 2 + 3. scan candidate parents for a matching sibling dir
		var located bool
		for _, parent := range parents {
			cand := filepath.Join(parent, name)
			if kind, valid := classify(cand); valid {
				abs, _ := filepath.Abs(cand)
				found = append(found, Repo{Name: name, Path: abs, Kind: kind})
				located = true
				break
			}
		}
		if !located {
			missing = append(missing, name)
		}
	}

	return found, missing, nil
}
