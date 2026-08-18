// Package importer encapsulates the lr-copy pipeline (scan -> plan -> preview
// -> copy) so both the CLI and the HTTP server share the same import logic.
package importer

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/1teenarp/lr-copy/internal/config"
	"github.com/1teenarp/lr-copy/internal/copy"
	"github.com/1teenarp/lr-copy/internal/exif"
	"github.com/1teenarp/lr-copy/internal/path"
	"github.com/1teenarp/lr-copy/internal/preview"
	"github.com/1teenarp/lr-copy/internal/scanner"
)

// Options controls an import run.
type Options struct {
	Mode    copy.Mode
	Workers int
	DryRun  bool
	Verbose bool
	In      io.Reader
	Out     io.Writer
}

// Result is the outcome of an import run.
type Result struct {
	Files        int
	TotalBytes   int64
	UsedFallback int
	Preview      string
	Summary      string
	Report       copy.Report
	DryRun       bool
}

// ValidatePath rejects URI-style values (e.g. smb://, afp://, nfs://, file://)
// that are not real filesystem paths. Go's os package cannot address SMB/NFS
// shares by URL; users must use the mounted path instead.
func ValidatePath(p, label string) error {
	if i := strings.Index(p, "://"); i > 0 {
		return fmt.Errorf("%s %q is a URL (scheme %q), not a filesystem path - mount the share first and pass the mounted path, e.g. /Volumes/Gringotts/Backups/Cameras/x-t4", label, p, p[:i])
	}
	return nil
}

// Run executes a full import for cfg. When opts.DryRun is true it only builds
// the plan and preview; otherwise it copies the files.
func Run(cfg *config.Config, opts Options) (*Result, error) {
	in := opts.In
	if in == nil {
		in = os.Stdin
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	if err := ValidatePath(cfg.Source, "--source"); err != nil {
		return nil, err
	}
	if err := ValidatePath(cfg.Destination, "--destination"); err != nil {
		return nil, err
	}
	if cfg.Source == "" || cfg.Destination == "" {
		return nil, fmt.Errorf("source and destination are required")
	}
	if info, err := os.Stat(cfg.Source); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("source %q is not a readable directory", cfg.Source)
	}

	files, err := scanner.Scan(cfg.Source, cfg.AllExtensions())
	if err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}

	plan, usedFallback := buildPlan(cfg, files)
	pv := previewFiles(cfg, plan, opts.Mode)
	res := &Result{
		Files:        len(plan),
		UsedFallback: usedFallback,
		Preview:      preview.Render(cfg.Destination, pv),
		Summary:      summaryString(pv),
		DryRun:       opts.DryRun,
	}
	for _, it := range plan {
		res.TotalBytes += it.job.Size
	}
	if opts.DryRun {
		return res, nil
	}

	rep := copy.Execute(planJobs(plan), copy.Options{
		Mode:    opts.Mode,
		Workers: opts.Workers,
		DryRun:  false,
		Verbose: opts.Verbose,
		In:      in,
		Out:     out,
	})
	res.Report = rep
	return res, nil
}

// DurationLabel formats an elapsed time for reports.
func DurationLabel(d time.Duration) string {
	return d.Round(time.Millisecond).String()
}

func summaryString(pv []preview.File) string {
	var added preview.Counts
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
	return fmt.Sprintf("+%d added (%d new, %d replaced), %d skipped",
		added.Added(), added.New, added.Replaced, added.Skipped)
}

type planItem struct {
	job copy.Job
	dst string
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
