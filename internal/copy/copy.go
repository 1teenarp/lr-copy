// Package copy performs the parallel, exact file copy and applies dedupe
// policy on conflicts.
//
// The copy primitive is byte-for-byte exact and never re-encodes the file
// contents. On Linux it uses copy_file_range(2) so data moves entirely in the
// kernel (see copy_linux.go); on other platforms it falls back to a portable
// copy with identical output (see copy_other.go).
package copy

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Job is a single planned file operation.
type Job struct {
	Src  string
	Dst  string
	Size int64
	Info os.FileInfo
}

// Mode is the dedupe policy for a destination that already exists.
type Mode int

const (
	// Skip leaves the existing destination untouched.
	Skip Mode = iota
	// Replace overwrites the existing destination.
	Replace
	// Rename writes to a free auto-incremented name (_1, _2, ...).
	Rename
	// Ask prompts the user per conflict (with batch "all" options).
	Ask
)

// ParseMode converts a string to a Mode.
func ParseMode(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "skip":
		return Skip, nil
	case "replace", "overwrite":
		return Replace, nil
	case "rename":
		return Rename, nil
	case "ask":
		return Ask, nil
	}
	return Skip, fmt.Errorf("unknown dedupe mode %q (want skip|replace|rename|ask)", s)
}

func (m Mode) String() string {
	switch m {
	case Replace:
		return "replace"
	case Rename:
		return "rename"
	case Ask:
		return "ask"
	default:
		return "skip"
	}
}

// Action is the outcome recorded for one job.
type Action string

const (
	ActionCopy    Action = "copied"
	ActionReplace Action = "replaced"
	ActionRename  Action = "renamed"
	ActionSkip    Action = "skipped"
	ActionError   Action = "error"
)

// Result records the outcome of a single job.
type Result struct {
	Job      Job
	Action   Action
	FinalDst string
	Err      error
}

// Report aggregates all results.
type Report struct {
	Copied   int
	Replaced int
	Renamed  int
	Skipped  int
	Errors   int
	Results  []Result
}

// Options controls an Execute run.
type Options struct {
	Mode    Mode
	Workers int
	DryRun  bool
	Verbose bool
	// In is used for Ask-mode prompts; Out for output. nil falls back to
	// os.Stdin/os.Stdout.
	In  io.Reader
	Out io.Writer
}

// Execute copies all jobs respecting dedupe policy, running up to Workers
// concurrent kernel copies.
func Execute(jobs []Job, opts Options) Report {
	workers := opts.Workers
	if workers < 1 {
		workers = 1
	}
	if workers > 32 {
		workers = 32
	}
	in := opts.In
	if in == nil {
		in = os.Stdin
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	r := &resolver{
		mode:     opts.Mode,
		in:       in,
		out:      out,
		reserved: map[string]bool{},
	}
	rep := Report{}

	queue := make(chan Job)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				res := r.run(j, opts)
				rep.add(res)
				if opts.Verbose {
					fmt.Fprintf(out, "%-8s %s\n", res.Action, res.FinalDst)
				}
			}
		}()
	}
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	wg.Wait()
	return rep
}

func (r *Report) add(res Result) {
	r.Results = append(r.Results, res)
	switch res.Action {
	case ActionCopy:
		r.Copied++
	case ActionReplace:
		r.Replaced++
	case ActionRename:
		r.Renamed++
	case ActionSkip:
		r.Skipped++
	case ActionError:
		r.Errors++
	}
}

// resolver serializes conflict decisions and rename-name generation so that
// concurrent workers never pick the same name.
type resolver struct {
	mu     sync.Mutex
	mode   Mode
	in     io.Reader
	out    io.Writer
	all    Action // batch override once set
	hasAll bool
	// reserved tracks destinations we've committed to writing this run so
	// in-plan collisions don't clobber each other.
	reserved map[string]bool
}

func (r *resolver) run(j Job, opts Options) Result {
	action, dst := r.decide(j)
	if action == ActionSkip || opts.DryRun {
		return Result{Job: j, Action: action, FinalDst: dst}
	}
	return r.copy(j, action, dst)
}

// decide returns the action and final destination for j, applying dedupe.
func (r *resolver) decide(j Job) (Action, string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	dst := j.Dst
	exists := r.exists(dst) || r.reserved[dst]

	if !exists {
		r.reserved[dst] = true
		return ActionCopy, dst
	}

	switch r.mode {
	case Replace:
		return ActionReplace, dst
	case Rename:
		final := r.nextFree(j.Dst)
		r.reserved[final] = true
		return ActionRename, final
	case Ask:
		action := r.ask(j, dst)
		switch action {
		case ActionReplace:
			return ActionReplace, dst
		case ActionRename:
			final := r.nextFree(j.Dst)
			r.reserved[final] = true
			return ActionRename, final
		default:
			return ActionSkip, dst
		}
	default: // Skip
		return ActionSkip, dst
	}
}

// ask prompts the user for a conflict decision, honoring a prior batch choice.
func (r *resolver) ask(j Job, dst string) Action {
	if r.hasAll {
		return r.all
	}
	fmt.Fprintf(r.out, "Destination exists: %s\n", dst)
	fmt.Fprint(r.out, "  [s]kip [r]eplace re[n]ame | [S]kip-all [R]eplace-all [N]ame-all: ")
	var line string
	fmt.Fscanln(r.in, &line)
	switch strings.TrimSpace(line) {
	case "r":
		return ActionReplace
	case "n":
		return ActionRename
	case "S":
		r.hasAll = true
		r.all = ActionSkip
		return ActionSkip
	case "R":
		r.hasAll = true
		r.all = ActionReplace
		return ActionReplace
	case "N":
		r.hasAll = true
		r.all = ActionRename
		return ActionRename
	default: // includes "s"
		return ActionSkip
	}
}

// nextFree returns a destination path with an unused _N suffix, checking both
// the filesystem and this run's reserved set.
func (r *resolver) nextFree(dst string) string {
	dir := filepath.Dir(dst)
	base := filepath.Base(dst)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s_%d%s", stem, i, ext))
		if !r.exists(candidate) && !r.reserved[candidate] {
			return candidate
		}
	}
}

func (r *resolver) exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func (r *resolver) copy(j Job, action Action, dst string) Result {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return Result{Job: j, Action: ActionError, FinalDst: dst, Err: err}
	}
	if err := kernelCopy(j.Src, dst); err != nil {
		return Result{Job: j, Action: ActionError, FinalDst: dst, Err: err}
	}
	if j.Info != nil {
		_ = os.Chmod(dst, j.Info.Mode().Perm())
		_ = os.Chtimes(dst, j.Info.ModTime(), j.Info.ModTime())
	}
	return Result{Job: j, Action: action, FinalDst: dst}
}
