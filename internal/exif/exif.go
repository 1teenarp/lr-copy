// Package exif extracts the capture date from a photo's EXIF metadata. It is
// strictly read-only: it only opens the source file to read its header.
package exif

import (
	"os"
	"time"

	"github.com/rwcarlsen/goexif/exif"
)

// CaptureDate returns the EXIF DateTimeOriginal for path. found reports
// whether a genuine EXIF date was present; when false the returned time is
// fallback (typically the file's modification time). I/O failures are returned
// as errors.
func CaptureDate(path string, fallback time.Time) (time.Time, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return fallback, false, err
	}
	defer f.Close()

	x, err := exif.Decode(f)
	if err != nil {
		return fallback, false, nil
	}
	tm, err := x.DateTime()
	if err != nil {
		return fallback, false, nil
	}
	return tm, true, nil
}
