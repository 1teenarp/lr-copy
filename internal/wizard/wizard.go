// Package wizard provides an interactive walkthrough for setting up an
// import strategy (source, destination, and optional custom layout).
package wizard

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/1teenarp/lr-copy/internal/config"
)

// Run interactively fills in missing fields on cfg. Fields already set are
// shown and left untouched unless the user overrides them. It returns the
// (possibly modified) cfg.
func Run(cfg *config.Config, in io.Reader, out io.Writer) (*config.Config, error) {
	rd := bufio.NewReader(in)

	prompt := func(label, current string) (string, error) {
		if current != "" {
			fmt.Fprintf(out, "%s [%s]: ", label, current)
		} else {
			fmt.Fprintf(out, "%s: ", label)
		}
		line, err := rd.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			return current, nil
		}
		return line, nil
	}

	src, err := prompt("Source (external media path)", cfg.Source)
	if err != nil {
		return nil, err
	}
	dst, err := prompt("Destination base directory", cfg.Destination)
	if err != nil {
		return nil, err
	}
	cfg.Source = src
	cfg.Destination = dst

	fmt.Fprintln(out, "\nImport strategy (default: <dest>/YYYY/YYYY-MM-DD/<name>.<ext>)")
	custom, err := prompt("Use a custom structure? [y/N]", "")
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(custom, "y") || strings.EqualFold(custom, "yes") {
		structure, err := prompt("Structure (tokens: {{BASE}} {{YYYY}} {{YYYY-MM}} {{YYYY-MM-DD}})", config.Default().Strategy.Structure)
		if err != nil {
			return nil, err
		}
		prefix, err := prompt("Filename prefix", "")
		if err != nil {
			return nil, err
		}
		suffix, err := prompt("Filename suffix", "")
		if err != nil {
			return nil, err
		}
		cfg.Strategy.Enabled = true
		cfg.Strategy.Structure = structure
		cfg.Strategy.Prefix = prefix
		cfg.Strategy.Suffix = suffix
	}

	mode, err := prompt("Dedupe mode [skip/replace/rename/ask]", cfg.Dedupe.Mode)
	if err != nil {
		return nil, err
	}
	cfg.Dedupe.Mode = mode

	cfg.Normalize()
	return cfg, nil
}
