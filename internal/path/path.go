// Package path computes destination paths and filenames from a capture date
// and the configured strategy.
package path

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/1teenarp/lr-copy/internal/config"
)

// DefaultStructure is used when strategy.Enabled is false or structure empty.
const DefaultStructure = "{{BASE}}/{{YYYY}}/{{YYYY-MM-DD}}"

// FileName applies the configured prefix/suffix to the original base name.
// name is the original basename without its extension; ext includes the dot.
func FileName(cfg *config.Config, name, ext string) string {
	return cfg.Strategy.Prefix + name + cfg.Strategy.Suffix + ext
}

// TargetDir computes the destination directory for a capture date.
func TargetDir(cfg *config.Config, t time.Time) string {
	structure := cfg.Strategy.Structure
	if !cfg.Strategy.Enabled || strings.TrimSpace(structure) == "" {
		structure = DefaultStructure
	}
	r := strings.NewReplacer(
		"{{BASE}}", cfg.Destination,
		"{{YYYY}}", t.Format("2006"),
		"{{YYYY-MM}}", t.Format("2006-01"),
		"{{YYYY-MM-DD}}", t.Format("2006-01-02"),
	)
	return r.Replace(structure)
}

// TargetPath computes the full destination file path.
func TargetPath(cfg *config.Config, t time.Time, name, ext string) string {
	return filepath.Join(TargetDir(cfg, t), FileName(cfg, name, ext))
}

// SplitBase splits a path into base name (no extension) and extension (with
// dot, lower-cased). Files with no extension return ("name", "").
func SplitBase(p string) (name, ext string) {
	ext = filepath.Ext(p)
	name = strings.TrimSuffix(filepath.Base(p), ext)
	return name, strings.ToLower(ext)
}
