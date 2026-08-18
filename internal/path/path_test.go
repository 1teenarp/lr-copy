package path

import (
	"testing"
	"time"

	"github.com/1teenarp/lr-copy/internal/config"
)

var fixed = time.Date(2024, 7, 3, 10, 30, 0, 0, time.UTC)

func defaultCfg(dest string) *config.Config {
	cfg := config.Default()
	cfg.Destination = dest
	return cfg
}

func TestDefaultStructureConstant(t *testing.T) {
	if DefaultStructure != "{{BASE}}/{{YYYY}}/{{YYYY-MM-DD}}" {
		t.Errorf("DefaultStructure = %q", DefaultStructure)
	}
	if got := config.Default().Strategy.Structure; got != DefaultStructure {
		t.Errorf("Default().Strategy.Structure = %q, want %q", got, DefaultStructure)
	}
}

func TestFileName(t *testing.T) {
	cfg := defaultCfg("/dest")
	cfg.Strategy.Prefix = "PRE_"
	cfg.Strategy.Suffix = "_SUF"
	if got := FileName(cfg, "IMG_001", ".jpg"); got != "PRE_IMG_001_SUF.jpg" {
		t.Errorf("FileName = %q", got)
	}
}

func TestFileNameEmptyPrefixSuffix(t *testing.T) {
	cfg := defaultCfg("/dest")
	if got := FileName(cfg, "IMG_001", ".jpg"); got != "IMG_001.jpg" {
		t.Errorf("FileName = %q", got)
	}
}

func TestTargetDirDefault(t *testing.T) {
	cfg := defaultCfg("/media/pics")
	got := TargetDir(cfg, fixed)
	want := "/media/pics/2024/2024-07-03"
	if got != want {
		t.Errorf("TargetDir = %q, want %q", got, want)
	}
}

func TestTargetDirCustomStructure(t *testing.T) {
	cfg := defaultCfg("/base")
	cfg.Strategy.Enabled = true
	cfg.Strategy.Structure = "{{BASE}}/{{YYYY-MM}}/{{CAMERA-not-a-token-ignored}}/{{YYYY}}"
	got := TargetDir(cfg, fixed)
	want := "/base/2024-07/{{CAMERA-not-a-token-ignored}}/2024"
	if got != want {
		t.Errorf("TargetDir = %q, want %q", got, want)
	}
}

func TestTargetDirCustomWithEmptyStructureFallsBackToDefault(t *testing.T) {
	cfg := defaultCfg("/base")
	cfg.Strategy.Enabled = true
	cfg.Strategy.Structure = "   "
	got := TargetDir(cfg, fixed)
	want := "/base/2024/2024-07-03"
	if got != want {
		t.Errorf("TargetDir = %q, want %q", got, want)
	}
}

func TestTargetPath(t *testing.T) {
	cfg := defaultCfg("/base")
	cfg.Strategy.Enabled = true
	cfg.Strategy.Structure = "{{BASE}}/{{YYYY}}/{{YYYY-MM-DD}}"
	cfg.Strategy.Prefix = "P_"
	cfg.Strategy.Suffix = "_S"
	got := TargetPath(cfg, fixed, "IMG_1", ".jpg")
	want := "/base/2024/2024-07-03/P_IMG_1_S.jpg"
	if got != want {
		t.Errorf("TargetPath = %q, want %q", got, want)
	}
}

func TestSplitBase(t *testing.T) {
	cases := []struct {
		in   string
		name string
		ext  string
	}{
		{"/a/b/IMG_001.JPG", "IMG_001", ".jpg"},
		{"/a/b/photo.png", "photo", ".png"},
		{"/a/b/noext", "noext", ""},
		{"trailing.dot.name.txt", "trailing.dot.name", ".txt"},
	}
	for _, c := range cases {
		name, ext := SplitBase(c.in)
		if name != c.name || ext != c.ext {
			t.Errorf("SplitBase(%q) = (%q, %q), want (%q, %q)", c.in, name, ext, c.name, c.ext)
		}
	}
}

func TestTargetDirIgnoredTokens(t *testing.T) {
	cfg := defaultCfg("/dest")
	got := TargetDir(cfg, fixed)
	if got != "/dest/2024/2024-07-03" {
		t.Errorf("TargetDir = %q", got)
	}
}
