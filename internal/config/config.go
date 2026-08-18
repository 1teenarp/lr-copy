// Package config defines lr-copy's configuration model: defaults, YAML
// loading, and normalization. CLI flags are merged on top of this.
package config

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the full set of import options. Zero-valued / absent fields in a
// YAML file keep their defaults (yaml only overwrites keys it finds).
type Config struct {
	Source      string    `yaml:"source"`
	Destination string    `yaml:"destination"`
	Strategy    Strategy  `yaml:"strategy"`
	FileTypes   FileTypes `yaml:"file_types"`
	Dedupe      Dedupe    `yaml:"dedupe"`
	Workers     int       `yaml:"workers"`
	DryRun      bool      `yaml:"dry_run"`
	Verbose     bool      `yaml:"verbose"`
	NoConfirm   bool      `yaml:"no_confirm"`
}

// Strategy controls destination layout and filename modification. When
// Enabled is false the built-in default structure is used:
//
//	<destination>/<YYYY>/<YYYY-MM-DD>/<prefix><name><suffix>.<ext>
type Strategy struct {
	Enabled   bool   `yaml:"enabled"`
	Structure string `yaml:"structure"`
	Prefix    string `yaml:"prefix"`
	Suffix    string `yaml:"suffix"`
}

// FileTypes lists the media extensions (with leading dot, lower-case) to
// import, grouped by kind for reporting.
type FileTypes struct {
	Images []string `yaml:"images"`
	Videos []string `yaml:"videos"`
}

// Dedupe holds the conflict policy.
type Dedupe struct {
	Mode string `yaml:"mode"` // skip | replace | rename | ask
}

// Default returns the built-in configuration.
func Default() *Config {
	return &Config{
		Strategy: Strategy{
			Enabled:   false,
			Structure: "{{BASE}}/{{YYYY}}/{{YYYY-MM-DD}}",
		},
		FileTypes: FileTypes{
			Images: []string{".jpg", ".jpeg", ".png", ".tif", ".tiff", ".dng", ".cr2", ".nef", ".arw", ".heic", ".gif", ".bmp", ".webp"},
			Videos: []string{".mp4", ".mov", ".m4v", ".avi", ".mkv"},
		},
		Dedupe:    Dedupe{Mode: "skip"},
		Workers:   runtime.NumCPU(),
		DryRun:    false,
		Verbose:   false,
		NoConfirm: false,
	}
}

// Normalize lower-cases extensions and the dedupe mode and clamps workers.
func (c *Config) Normalize() {
	for i := range c.FileTypes.Images {
		c.FileTypes.Images[i] = strings.ToLower(c.FileTypes.Images[i])
	}
	for i := range c.FileTypes.Videos {
		c.FileTypes.Videos[i] = strings.ToLower(c.FileTypes.Videos[i])
	}
	c.Dedupe.Mode = strings.ToLower(strings.TrimSpace(c.Dedupe.Mode))
	if c.Dedupe.Mode == "" {
		c.Dedupe.Mode = "skip"
	}
	if c.Workers < 1 {
		c.Workers = runtime.NumCPU()
	}
	if c.Workers > 32 {
		c.Workers = 32
	}
	if c.Strategy.Enabled && strings.TrimSpace(c.Strategy.Structure) == "" {
		c.Strategy.Structure = Default().Strategy.Structure
	}
}

// AllExtensions returns the set of accepted extensions (lower-case, with dot).
func (c *Config) AllExtensions() map[string]bool {
	set := make(map[string]bool)
	for _, e := range c.FileTypes.Images {
		set[e] = true
	}
	for _, e := range c.FileTypes.Videos {
		set[e] = true
	}
	return set
}

// Load reads a YAML config file on top of Default(). A missing or empty path
// returns the defaults unchanged. Unknown keys are ignored by yaml.
func Load(path string) (*Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	cfg.Normalize()
	return cfg, nil
}

// Merge applies explicit CLI overrides. Only fields whose corresponding flag
// was set are applied, so config file values win otherwise.
func (c *Config) Merge(o *Overrides) {
	if o.SourceSet {
		c.Source = o.Source
	}
	if o.DestinationSet {
		c.Destination = o.Destination
	}
	if o.WorkersSet {
		c.Workers = o.Workers
	}
	if o.DedupeSet {
		c.Dedupe.Mode = o.Dedupe
	}
	if o.DryRunSet {
		c.DryRun = o.DryRun
	}
	if o.VerboseSet {
		c.Verbose = o.Verbose
	}
	if o.NoConfirmSet {
		c.NoConfirm = o.NoConfirm
	}
	if o.ExtensionsSet {
		c.FileTypes = FileTypes{Images: o.Extensions}
	}
	c.Normalize()
}

// Overrides carries explicitly-set CLI flag values.
type Overrides struct {
	Source         string
	SourceSet      bool
	Destination    string
	DestinationSet bool
	Workers        int
	WorkersSet     bool
	Dedupe         string
	DedupeSet      bool
	DryRun         bool
	DryRunSet      bool
	Verbose        bool
	VerboseSet     bool
	NoConfirm      bool
	NoConfirmSet   bool
	Extensions     []string
	ExtensionsSet  bool
}
