package preview

import (
	"strings"
	"testing"
)

func TestRenderHeader(t *testing.T) {
	got := Render("/base", []File{{Rel: "2024/a.jpg", Status: StatusNew}})
	if !strings.HasPrefix(got, "destination: /base\n") {
		t.Errorf("Render header wrong:\n%s", got)
	}
}

func TestRenderFolderCountsAggregated(t *testing.T) {
	files := []File{
		{Rel: "2024/2024-07-03/a.jpg", Status: StatusNew},
		{Rel: "2024/2024-07-03/b.png", Status: StatusNew},
		{Rel: "2024/2024-07-04/c.jpg", Status: StatusReplaced},
		{Rel: "2024/2024-07-04/d.jpg", Status: StatusSkipped},
		{Rel: "2023/2023-12-25/e.jpg", Status: StatusSkipped},
	}
	got := Render("/base", files)

	for _, want := range []string{
		"└── 2023/",
		"└── 2023-12-25/  (1 files: +0 added (0 new, 0 replaced), 1 skipped)",
		"└── 2024/",
		"└── 2024-07-03/  (2 files: +2 added (2 new, 0 replaced), 0 skipped)",
		"└── 2024-07-04/  (2 files: +1 added (0 new, 1 replaced), 1 skipped)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Render output missing %q\n---\n%s", want, got)
		}
	}
}

func TestRenderIntermediateFoldersAggregateCounts(t *testing.T) {
	files := []File{
		{Rel: "2024/2024-07-03/a.jpg", Status: StatusNew},
		{Rel: "2024/2024-07-04/b.jpg", Status: StatusReplaced},
	}
	got := Render("/base", files)

	if !strings.Contains(got, "└── 2024/  (2 files: +2 added (1 new, 1 replaced), 0 skipped)") {
		t.Errorf("intermediate 2024 should aggregate its subtree counts\n---\n%s", got)
	}
}

func TestRenderEmpty(t *testing.T) {
	got := Render("/base", nil)
	if got != "destination: /base\n" {
		t.Errorf("Render empty = %q, want %q", got, "destination: /base\n")
	}
}

func TestCountsMethods(t *testing.T) {
	c := Counts{New: 3, Replaced: 1, Skipped: 2}
	if c.Total() != 6 {
		t.Errorf("Total = %d, want 6", c.Total())
	}
	if c.Added() != 4 {
		t.Errorf("Added = %d, want 4", c.Added())
	}
}
