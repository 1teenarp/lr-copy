package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/1teenarp/lr-copy/internal/config"
	"github.com/1teenarp/lr-copy/internal/server"
)

func mkSource(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"a.jpg", "b.png", "sub/c.jpeg"} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("photo "+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A non-media file should be ignored.
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func post(t *testing.T, url, body string) map[string]interface{} {
	t.Helper()
	resp, err := http.Post(url, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestImportDryRunAndReal(t *testing.T) {
	src := t.TempDir()
	mkSource(t, src)
	dst := t.TempDir()

	cfg := config.Default()
	cfg.Destination = dst

	srv := server.New(cfg)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Dry run: preview only, nothing copied.
	dry := post(t, ts.URL+"/import", `{"source":"`+src+`","destination":"`+dst+`","dry_run":true}`)
	if dry["ok"] != true {
		t.Fatalf("dry run not ok: %v", dry)
	}
	if dry["files"].(float64) != 3 {
		t.Fatalf("dry run files = %v, want 3", dry["files"])
	}
	if n := countFiles(t, dst); n != 0 {
		t.Fatalf("dry run copied %d files, want 0", n)
	}

	// Real run: copies 3 media files.
	real := post(t, ts.URL+"/import", `{"source":"`+src+`","destination":"`+dst+`"}`)
	if real["ok"] != true {
		t.Fatalf("real run not ok: %v", real)
	}
	if real["copied"].(float64) != 3 {
		t.Fatalf("copied = %v, want 3", real["copied"])
	}
	if n := countFiles(t, dst); n != 3 {
		t.Fatalf("copied %d files, want 3", n)
	}

	// Status reflects the last import.
	status := post(t, ts.URL+"/status", "")
	if status["copied"].(float64) != 3 {
		t.Fatalf("status copied = %v, want 3", status["copied"])
	}
}

func TestImportRejectsURLSource(t *testing.T) {
	cfg := config.Default()
	ts := httptest.NewServer(server.New(cfg).Handler())
	defer ts.Close()

	got := post(t, ts.URL+"/import", `{"source":"smb://Gringotts/x","destination":"/tmp/y"}`)
	if got["ok"] == true {
		t.Fatalf("expected failure for smb:// source, got %v", got)
	}
	if got["error"] == nil || got["error"] == "" {
		t.Fatalf("expected an error message, got %v", got)
	}
}

func countFiles(t *testing.T, root string) int {
	t.Helper()
	n := 0
	_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}
