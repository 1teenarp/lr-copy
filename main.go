// Command lr-copy imports photographs/videos from external media into a
// date-based library, reading EXIF capture dates and deduplicating conflicts.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/1teenarp/lr-copy/internal/config"
	"github.com/1teenarp/lr-copy/internal/copy"
	"github.com/1teenarp/lr-copy/internal/exif"
	"github.com/1teenarp/lr-copy/internal/path"
	"github.com/1teenarp/lr-copy/internal/preview"
	"github.com/1teenarp/lr-copy/internal/scanner"
	"github.com/1teenarp/lr-copy/internal/wizard"
)

type planItem struct {
	job copy.Job
	dst string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout))
}

func run(args []string, in *os.File, out *os.File) int {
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
	if err := requireFilesystemPath(cfg.Source, "--source"); err != nil {
		fmt.Fprintf(out, "error: %v\n", err)
		return 1
	}
	if err := requireFilesystemPath(cfg.Destination, "--destination"); err != nil {
		fmt.Fprintf(out, "error: %v\n", err)
		return 1
	}
	if info, err := os.Stat(cfg.Source); err != nil || !info.IsDir() {
		fmt.Fprintf(out, "error: source %q is not a readable directory\n", cfg.Source)
		return 1
	}

	files, err := scanner.Scan(cfg.Source, cfg.AllExtensions())
	if err != nil {
		fmt.Fprintf(out, "error: scan: %v\n", err)
		return 1
	}
	if len(files) == 0 {
		fmt.Fprintf(out, "no matching files found in %q\n", cfg.Source)
		return 0
	}

	plan, usedFallback := buildPlan(cfg, files)
	var totalBytes int64
	for _, it := range plan {
		totalBytes += it.job.Size
	}

	pv := previewFiles(cfg, plan, mode)
	added := preview.Counts{}
	for _, f := range pv {
		switch f.Status {
		case preview.StatusReplaced:
			added.Replaced++
		case preview.StatusSkipped:
			added.Skipped++
		default:
			added.New++
		}
	}

	fmt.Fprintf(out, "\nFound %d files (~%s), %d without EXIF date (used file mtime)\n",
		len(plan), humanBytes(totalBytes), usedFallback)
	fmt.Fprint(out, preview.Render(cfg.Destination, pv))
	fmt.Fprintf(out, "Summary: +%d added (%d new, %d replaced), %d skipped\n",
		added.Added(), added.New, added.Replaced, added.Skipped)

	if cfg.DryRun {
		fmt.Fprintf(out, "\n[dry-run] no files were copied.\n")
		return 0
	}

	if !cfg.NoConfirm {
		if !confirm(in, out, len(plan)) {
			fmt.Fprintf(out, "aborted.\n")
			return 0
		}
	}

	start := time.Now()
	rep := copy.Execute(planJobs(plan), copy.Options{
		Mode:    mode,
		Workers: cfg.Workers,
		DryRun:  false,
		Verbose: cfg.Verbose,
		In:      in,
		Out:     out,
	})
	fmt.Fprint(out, reportString(rep, len(plan), time.Since(start)))
	return 0
}

// requireFilesystemPath rejects URI-style values (e.g. smb://, afp://,
// nfs://, file://) that are not real filesystem paths. Go's os package cannot
// address SMB/NFS shares by URL; users must use the mounted path instead.
func requireFilesystemPath(p, flag string) error {
	i := strings.Index(p, "://")
	if i > 0 {
		return fmt.Errorf("%s %q is a URL (scheme %q), not a filesystem path - mount the share first and pass the mounted path, e.g. /Volumes/Gringotts/Backups/Cameras/x-t4", flag, p, p[:i])
	}
	return nil
}

// loadConfig loads the config file if it exists (explicit path errors out).
func loadConfig(cfgPath string) (*config.Config, error) {
	if _, err := os.Stat(cfgPath); err != nil {
		return config.Default(), nil
	}
	return config.Load(cfgPath)
}

// buildPlan reads EXIF for each file and computes its destination.
func buildPlan(cfg *config.Config, files []string) ([]planItem, int) {
	plan := make([]planItem, 0, len(files))
	usedFallback := 0
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			continue
		}
		date, found, err := exif.CaptureDate(f, info.ModTime())
		if err != nil {
			continue
		}
		if !found {
			usedFallback++
		}
		name, ext := path.SplitBase(f)
		dst := path.TargetPath(cfg, date, name, ext)
		plan = append(plan, planItem{
			job: copy.Job{Src: f, Dst: dst, Size: info.Size(), Info: info},
			dst: dst,
		})
	}
	return plan, usedFallback
}

func planJobs(plan []planItem) []copy.Job {
	jobs := make([]copy.Job, 0, len(plan))
	for _, it := range plan {
		jobs = append(jobs, it.job)
	}
	return jobs
}

// previewFiles converts the plan into preview files with a status determined
// by whether the destination already exists and the dedupe mode.
func previewFiles(cfg *config.Config, plan []planItem, mode copy.Mode) []preview.File {
	files := make([]preview.File, 0, len(plan))
	for _, it := range plan {
		rel := strings.TrimPrefix(strings.TrimPrefix(it.dst, cfg.Destination), "/")
		files = append(files, preview.File{Rel: rel, Status: planStatus(it.dst, mode)})
	}
	return files
}

// planStatus decides the operation for a destination given the dedupe mode.
func planStatus(dst string, mode copy.Mode) preview.Status {
	_, err := os.Lstat(dst)
	exists := err == nil
	if !exists {
		return preview.StatusNew
	}
	switch mode {
	case copy.Replace:
		return preview.StatusReplaced
	case copy.Rename:
		// A renamed conflict still writes a new file into the subtree.
		return preview.StatusNew
	default: // skip, and ask (conflicts are prompted at runtime)
		return preview.StatusSkipped
	}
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
