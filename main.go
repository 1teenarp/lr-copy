// Command lr-copy imports photographs/videos from external media into a
// date-based library, reading EXIF capture dates and deduplicating conflicts.
//
// It also exposes a lightweight HTTP API ("lr-copy serve") so a host script
// (e.g. an Unraid "disk mounted" hook) can trigger imports.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/1teenarp/lr-copy/internal/config"
	"github.com/1teenarp/lr-copy/internal/copy"
	"github.com/1teenarp/lr-copy/internal/importer"
	"github.com/1teenarp/lr-copy/internal/server"
	"github.com/1teenarp/lr-copy/internal/wizard"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout))
}

func run(args []string, in *os.File, out *os.File) int {
	if len(args) > 0 && args[0] == "serve" {
		return runServe(args[1:], out)
	}

	fs := flag.NewFlagSet("lr-copy", flag.ContinueOnError)
	fs.SetOutput(out)
	source := fs.String("source", "", "source directory (external media)")
	dest := fs.String("destination", "", "destination base directory")
	configPath := fs.String("config", "lr-copy.yaml", "path to YAML config file (optional)")
	useWizard := fs.Bool("wizard", false, "run interactive setup wizard")
	dryRun := fs.Bool("dry-run", false, "preview without copying anything")
	dedupe := fs.String("dedupe", "", "conflict policy: skip|replace|rename|ask")
	workers := fs.Int("workers", 0, "parallel copy workers (default: NumCPU)")
	extensions := fs.String("extensions", "", "comma-separated extensions to import")
	verbose := fs.Bool("verbose", false, "log every file copied")
	noConfirm := fs.Bool("yes", false, "skip the confirmation prompt")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	over := &config.Overrides{
		Source:         *source,
		SourceSet:      fs.Lookup("source").Value.String() != "",
		Destination:    *dest,
		DestinationSet: fs.Lookup("destination").Value.String() != "",
		Workers:        *workers,
		WorkersSet:     fs.Lookup("workers").Value.String() != "0",
		Dedupe:         *dedupe,
		DedupeSet:      fs.Lookup("dedupe").Value.String() != "",
		DryRun:         *dryRun,
		DryRunSet:      true,
		Verbose:        *verbose,
		VerboseSet:     true,
		NoConfirm:      *noConfirm,
		NoConfirmSet:   true,
	}
	if *extensions != "" {
		parts := strings.Split(*extensions, ",")
		exts := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.ToLower(strings.TrimSpace(p))
			if p != "" {
				if !strings.HasPrefix(p, ".") {
					p = "." + p
				}
				exts = append(exts, p)
			}
		}
		over.Extensions = exts
		over.ExtensionsSet = true
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(out, "error: %v\n", err)
		return 1
	}
	cfg.Merge(over)

	if *useWizard {
		if cfg, err = wizard.Run(cfg, in, out); err != nil {
			fmt.Fprintf(out, "error: %v\n", err)
			return 1
		}
	}

	mode, err := copy.ParseMode(cfg.Dedupe.Mode)
	if err != nil {
		fmt.Fprintf(out, "error: %v\n", err)
		return 1
	}

	if cfg.Source == "" || cfg.Destination == "" {
		fmt.Fprintf(out, "error: --source and --destination are required (or use --wizard)\n")
		fs.Usage()
		return 2
	}

	// Preview first (dry-run) to show what would be imported.
	preview, err := importer.Run(cfg, importer.Options{
		Mode:    mode,
		Workers: cfg.Workers,
		DryRun:  true,
		Verbose: cfg.Verbose,
		In:      in,
		Out:     out,
	})
	if err != nil {
		fmt.Fprintf(out, "error: %v\n", err)
		return 1
	}
	if preview.Files == 0 {
		fmt.Fprintf(out, "no matching files found in %q\n", cfg.Source)
		return 0
	}
	fmt.Fprintf(out, "\nFound %d files (~%s), %d without EXIF date (used file mtime)\n",
		preview.Files, humanBytes(preview.TotalBytes), preview.UsedFallback)
	fmt.Fprint(out, preview.Preview)
	fmt.Fprintf(out, "Summary: %s\n", preview.Summary)

	if cfg.DryRun {
		fmt.Fprintf(out, "\n[dry-run] no files were copied.\n")
		return 0
	}

	if !cfg.NoConfirm {
		if !confirm(in, out, preview.Files) {
			fmt.Fprintf(out, "aborted.\n")
			return 0
		}
	}

	start := time.Now()
	res, err := importer.Run(cfg, importer.Options{
		Mode:    mode,
		Workers: cfg.Workers,
		DryRun:  false,
		Verbose: cfg.Verbose,
		In:      in,
		Out:     out,
	})
	if err != nil {
		fmt.Fprintf(out, "error: %v\n", err)
		return 1
	}
	fmt.Fprint(out, reportString(res.Report, res.Files, time.Since(start)))
	return 0
}

// runServe starts the HTTP API server.
func runServe(args []string, out *os.File) int {
	fs := flag.NewFlagSet("lr-copy serve", flag.ContinueOnError)
	fs.SetOutput(out)
	listen := fs.String("listen", ":8080", "HTTP listen address")
	dest := fs.String("destination", "", "default destination base directory")
	configPath := fs.String("config", "lr-copy.yaml", "path to YAML config file")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(out, "error: %v\n", err)
		return 1
	}
	if *dest != "" {
		cfg.Destination = *dest
	}
	cfg.Normalize()

	srv := server.New(cfg)
	fmt.Fprintf(out, "lr-copy serving on %s (default destination: %s)\n", *listen, cfg.Destination)
	if err := http.ListenAndServe(*listen, srv.Handler()); err != nil {
		fmt.Fprintf(out, "error: %v\n", err)
		return 1
	}
	return 0
}

// loadConfig loads the config file if it exists (explicit path errors out).
func loadConfig(cfgPath string) (*config.Config, error) {
	if _, err := os.Stat(cfgPath); err != nil {
		return config.Default(), nil
	}
	return config.Load(cfgPath)
}

func confirm(in *os.File, out *os.File, n int) bool {
	rd := bufio.NewReader(in)
	fmt.Fprintf(out, "\nImport %d files? [y/N] ", n)
	line, _ := rd.ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}

func reportString(rep copy.Report, total int, d time.Duration) string {
	var b strings.Builder
	b.WriteString("\nDone in " + d.Round(time.Millisecond).String() + "\n")
	b.WriteString(fmt.Sprintf("  copied:   %d\n", rep.Copied))
	b.WriteString(fmt.Sprintf("  replaced: %d\n", rep.Replaced))
	b.WriteString(fmt.Sprintf("  renamed:  %d\n", rep.Renamed))
	b.WriteString(fmt.Sprintf("  skipped:  %d\n", rep.Skipped))
	b.WriteString(fmt.Sprintf("  errors:   %d\n", rep.Errors))
	if rep.Errors > 0 {
		b.WriteString("\nErrors:\n")
		for _, r := range rep.Results {
			if r.Action == copy.ActionError {
				b.WriteString(fmt.Sprintf("  %s -> %s: %v\n", r.Job.Src, r.FinalDst, r.Err))
			}
		}
	}
	return b.String()
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
