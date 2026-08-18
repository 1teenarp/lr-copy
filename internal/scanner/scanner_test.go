package scanner

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestScanFiltersAndSorts(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "b.jpg"), "b")
	writeFile(t, filepath.Join(root, "a.png"), "a")
	writeFile(t, filepath.Join(root, "skip.txt"), "skip")
	writeFile(t, filepath.Join(root, "sub", "z.JPG"), "z") // uppercase ext should still match
	writeFile(t, filepath.Join(root, "sub", "deep", "m.jpeg"), "m")
	writeFile(t, filepath.Join(root, "sub", "notes.txt"), "skip")

	exts := map[string]bool{".jpg": true, ".jpeg": true, ".png": true}

	got, err := Scan(root, exts)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}

	want := []string{
		filepath.Join(root, "a.png"),
		filepath.Join(root, "b.jpg"),
		filepath.Join(root, "sub", "deep", "m.jpeg"),
		filepath.Join(root, "sub", "z.JPG"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Scan = %v, want %v", got, want)
	}
}

func TestScanEmptyExts(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.jpg"), "a")

	got, err := Scan(root, map[string]bool{})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("Scan with empty exts = %v, want none", got)
	}
}

func TestScanNonexistentRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := Scan(root, map[string]bool{".jpg": true}); err == nil {
		t.Error("Scan on missing root: expected error, got nil")
	}
}
