package exif

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCaptureDateHasExif(t *testing.T) {
	dir := t.TempDir()
	path := writeJpegWithExif(t, dir, "has_exif.jpg", "2024:07:03 10:30:00")

	fallback := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	got, found, err := CaptureDate(path, fallback)
	if err != nil {
		t.Fatalf("CaptureDate returned error: %v", err)
	}
	if !found {
		t.Fatalf("found=false, want true")
	}
	if got.Year() != 2024 || got.Month() != 7 || got.Day() != 3 ||
		got.Hour() != 10 || got.Minute() != 30 || got.Second() != 0 {
		t.Fatalf("got capture date %v, want 2024-07-03 10:30:00", got)
	}
}

func TestCaptureDateNoExifFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plain.txt")
	if err := os.WriteFile(path, []byte("not an image at all\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	fallback := time.Date(1999, 12, 31, 23, 59, 58, 0, time.UTC)
	got, found, err := CaptureDate(path, fallback)
	if err != nil {
		t.Fatalf("CaptureDate returned error: %v", err)
	}
	if found {
		t.Fatalf("found=true, want false")
	}
	if !got.Equal(fallback) {
		t.Fatalf("got %v, want fallback %v", got, fallback)
	}
}

func TestCaptureDateMissingFileError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist.jpg")
	fallback := time.Now()
	_, _, err := CaptureDate(path, fallback)
	if err == nil {
		t.Fatalf("expected error for missing file, got nil")
	}
}
