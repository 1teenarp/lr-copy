package copy

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writePattern(t *testing.T, path string, size int) []byte {
	t.Helper()
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(i*31 + 7)
	}
	if err := os.WriteFile(path, b, 0o640); err != nil {
		t.Fatalf("write source %s: %v", path, err)
	}
	return b
}

func statInfo(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func TestCopyIntegrity(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	content := writePattern(t, src, 256*1024)

	mtime := time.Date(2021, 6, 15, 12, 34, 56, 0, time.UTC)
	if err := os.Chtimes(src, mtime, mtime); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	info := statInfo(t, src)

	dst := filepath.Join(dir, "dst.bin")
	rep := Execute([]Job{{Src: src, Dst: dst, Size: int64(len(content)), Info: info}}, Options{Mode: Skip})

	if rep.Copied != 1 {
		t.Fatalf("Copied = %d, want 1 (report %+v)", rep.Copied, rep)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("destination missing: %v", err)
	}
	if got := readFile(t, dst); !bytes.Equal(got, content) {
		t.Fatalf("destination bytes differ from source")
	}
	dstInfo := statInfo(t, dst)
	if diff := dstInfo.ModTime().Sub(mtime); diff < -2*time.Second || diff > 2*time.Second {
		t.Fatalf("destination mtime %v differs from source %v beyond tolerance", dstInfo.ModTime(), mtime)
	}
	if perm := dstInfo.Mode().Perm(); perm != info.Mode().Perm() {
		t.Fatalf("destination perm %v, want %v", perm, info.Mode().Perm())
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	content := writePattern(t, src, 1024)
	info := statInfo(t, src)

	dst := filepath.Join(dir, "dst.bin")
	rep := Execute([]Job{{Src: src, Dst: dst, Size: int64(len(content)), Info: info}}, Options{Mode: Skip, DryRun: true})

	if _, err := os.Stat(dst); err == nil {
		t.Fatalf("dry run should not create destination %s", dst)
	}
	if rep.Copied != 1 {
		t.Fatalf("Copied = %d, want 1 (dry run reports the would-be copy action)", rep.Copied)
	}
}

func TestDedupeSkip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	content := writePattern(t, src, 1024)
	info := statInfo(t, src)

	dst := filepath.Join(dir, "dst.bin")
	existing := []byte("different pre-existing content")
	if err := os.WriteFile(dst, existing, 0o640); err != nil {
		t.Fatalf("write existing dst: %v", err)
	}

	rep := Execute([]Job{{Src: src, Dst: dst, Size: int64(len(content)), Info: info}}, Options{Mode: Skip})

	if rep.Skipped != 1 {
		t.Fatalf("Skipped = %d, want 1 (report %+v)", rep.Skipped, rep)
	}
	if got := readFile(t, dst); !bytes.Equal(got, existing) {
		t.Fatalf("Skip mode modified existing destination")
	}
}

func TestDedupeReplace(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	content := writePattern(t, src, 1024)
	info := statInfo(t, src)

	dst := filepath.Join(dir, "dst.bin")
	if err := os.WriteFile(dst, []byte("old content"), 0o640); err != nil {
		t.Fatalf("write existing dst: %v", err)
	}

	rep := Execute([]Job{{Src: src, Dst: dst, Size: int64(len(content)), Info: info}}, Options{Mode: Replace})

	if rep.Replaced != 1 {
		t.Fatalf("Replaced = %d, want 1 (report %+v)", rep.Replaced, rep)
	}
	if got := readFile(t, dst); !bytes.Equal(got, content) {
		t.Fatalf("Replace mode did not overwrite destination with source bytes")
	}
}

func TestDedupeRename(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	content := writePattern(t, src, 1024)
	info := statInfo(t, src)

	dst := filepath.Join(dir, "name.bin")
	original := []byte("original destination")
	if err := os.WriteFile(dst, original, 0o640); err != nil {
		t.Fatalf("write existing dst: %v", err)
	}

	rep := Execute([]Job{{Src: src, Dst: dst, Size: int64(len(content)), Info: info}}, Options{Mode: Rename})

	if rep.Renamed != 1 {
		t.Fatalf("Renamed = %d, want 1 (report %+v)", rep.Renamed, rep)
	}
	if got := readFile(t, dst); !bytes.Equal(got, original) {
		t.Fatalf("Rename mode modified original destination")
	}
	renamed := filepath.Join(dir, "name_1.bin")
	if _, err := os.Stat(renamed); err != nil {
		t.Fatalf("renamed file %s missing: %v", renamed, err)
	}
	if got := readFile(t, renamed); !bytes.Equal(got, content) {
		t.Fatalf("renamed file bytes differ from source")
	}
}

func TestDedupeAskBatchSkipAll(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	content := writePattern(t, src, 1024)
	info := statInfo(t, src)

	mkDst := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("existing "+name), 0o640); err != nil {
			t.Fatalf("write dst: %v", err)
		}
		return p
	}
	dst1 := mkDst("a.bin")
	dst2 := mkDst("b.bin")

	var out bytes.Buffer
	in := strings.NewReader("S\nr\ns\n")
	rep := Execute([]Job{
		{Src: src, Dst: dst1, Size: int64(len(content)), Info: info},
		{Src: src, Dst: dst2, Size: int64(len(content)), Info: info},
	}, Options{Mode: Ask, In: in, Out: &out})

	if rep.Skipped != 2 {
		t.Fatalf("Skipped = %d, want 2 (report %+v)", rep.Skipped, rep)
	}
	if rep.Copied != 0 || rep.Replaced != 0 || rep.Renamed != 0 {
		t.Fatalf("unexpected counts in report %+v", rep)
	}
	if !strings.Contains(out.String(), "[S]kip-all") {
		t.Fatalf("prompt did not include batch all option; output:\n%s", out.String())
	}
	if got := readFile(t, dst1); !bytes.Equal(got, []byte("existing a.bin")) {
		t.Fatalf("skip-all should leave dst1 unchanged")
	}
	if got := readFile(t, dst2); !bytes.Equal(got, []byte("existing b.bin")) {
		t.Fatalf("skip-all should leave dst2 unchanged")
	}
}

func TestDedupeAskMixed(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	content := writePattern(t, src, 1024)
	info := statInfo(t, src)

	mkDst := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("existing "+name), 0o640); err != nil {
			t.Fatalf("write dst: %v", err)
		}
		return p
	}
	dst1 := mkDst("a.bin")
	dst2 := mkDst("b.bin")

	var out bytes.Buffer
	// first conflict "r" (replace), second "S" (skip-all) -> skip.
	in := strings.NewReader("r\nS\n")
	rep := Execute([]Job{
		{Src: src, Dst: dst1, Size: int64(len(content)), Info: info},
		{Src: src, Dst: dst2, Size: int64(len(content)), Info: info},
	}, Options{Mode: Ask, In: in, Out: &out})

	if rep.Replaced != 1 {
		t.Fatalf("Replaced = %d, want 1 (report %+v)", rep.Replaced, rep)
	}
	if rep.Skipped != 1 {
		t.Fatalf("Skipped = %d, want 1 (report %+v)", rep.Skipped, rep)
	}
	if got := readFile(t, dst1); !bytes.Equal(got, content) {
		t.Fatalf("first conflict should be replaced with source bytes")
	}
	if got := readFile(t, dst2); !bytes.Equal(got, []byte("existing b.bin")) {
		t.Fatalf("second conflict should be skipped unchanged")
	}
}

func TestParallelMultiJob(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	content := writePattern(t, src, 4096)
	info := statInfo(t, src)

	const n = 20
	jobs := make([]Job, n)
	for i := 0; i < n; i++ {
		jobs[i] = Job{
			Src:  src,
			Dst:  filepath.Join(dir, "out", "file_"+string(rune('a'+i))+".bin"),
			Size: int64(len(content)),
			Info: info,
		}
	}

	rep := Execute(jobs, Options{Mode: Skip, Workers: 4})

	if rep.Copied != n {
		t.Fatalf("Copied = %d, want %d (report %+v)", rep.Copied, n, rep)
	}
	for i, j := range jobs {
		if got := readFile(t, j.Dst); !bytes.Equal(got, content) {
			t.Fatalf("job %d destination bytes differ from source", i)
		}
	}
}

func TestParseMode(t *testing.T) {
	valid := []struct {
		in   string
		want Mode
	}{
		{"skip", Skip},
		{"Skip", Skip},
		{"  skip  ", Skip},
		{"", Skip},
		{"replace", Replace},
		{"overwrite", Replace},
		{"RePlAcE", Replace},
		{"rename", Rename},
		{"RENAME", Rename},
		{"ask", Ask},
		{"Ask", Ask},
	}
	for _, tc := range valid {
		got, err := ParseMode(tc.in)
		if err != nil {
			t.Fatalf("ParseMode(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseMode(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	invalid := []string{"bogus", "copy", "delete", "REPLACE2"}
	for _, in := range invalid {
		if _, err := ParseMode(in); err == nil {
			t.Fatalf("ParseMode(%q) expected error, got nil", in)
		}
	}
}
