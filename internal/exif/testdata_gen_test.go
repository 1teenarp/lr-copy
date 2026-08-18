package exif

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/rwcarlsen/goexif/exif"
)

// writeJpegWithExif builds a minimal JPEG whose APP1 EXIF segment carries a
// DateTimeOriginal of exifDateTime ("YYYY:MM:DD HH:MM:SS") and writes it to
// dir/filename, returning the resulting path.
func writeJpegWithExif(t *testing.T, dir, filename, exifDateTime string) string {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < 8; i++ {
		for j := 0; j < 8; j++ {
			img.Set(i, j, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	jpegBytes := buf.Bytes()

	app1Data := buildExifApp1Data(exifDateTime)

	lenField := make([]byte, 2)
	binary.BigEndian.PutUint16(lenField, uint16(len(app1Data)+2))

	var out bytes.Buffer
	out.Write(jpegBytes[:2]) // SOI FFD8
	out.Write([]byte{0xFF, 0xE1})
	out.Write(lenField)
	out.Write(app1Data)
	out.Write(jpegBytes[2:]) // rest of original JPEG (after SOI)

	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatalf("write jpeg: %v", err)
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	x, err := exif.Decode(f)
	f.Close()
	if err != nil {
		t.Fatalf("fixture %s failed EXIF decode: %v", filename, err)
	}
	got, err := x.DateTime()
	if err != nil {
		t.Fatalf("fixture %s failed DateTime: %v", filename, err)
	}
	if got.Format("2006:01:02 15:04:05") != exifDateTime {
		t.Fatalf("fixture %s DateTime=%q, want %q", filename, got.Format("2006:01:02 15:04:05"), exifDateTime)
	}

	return path
}

// buildExifApp1Data returns the APP1 data payload (the bytes that follow the
// FFE1 marker and 2-byte length) for a TIFF/EXIF block whose DateTimeOriginal
// is exifDateTime.
func buildExifApp1Data(exifDateTime string) []byte {
	dt := append([]byte(exifDateTime), 0x00) // 20 bytes incl. NUL
	if len(dt) != 20 {
		panic("exifDateTime must be 19 chars")
	}
	le := binary.LittleEndian

	var b bytes.Buffer
	// EXIF header
	b.Write([]byte("Exif\x00\x00"))
	// TIFF header (starts at absolute byte 6)
	b.Write([]byte("II*\x00"))              // little-endian magic
	b.Write([]byte{0x08, 0x00, 0x00, 0x00}) // offset to IFD0 = 8 (rel. TIFF)
	// IFD0: 1 entry
	b.Write([]byte{0x01, 0x00})              // entry count
	binary.Write(&b, le, uint16(0x8769))     // tag ExifIFDPointer
	binary.Write(&b, le, uint16(0x0004))     // type LONG
	binary.Write(&b, le, uint32(0x00000001)) // count 1
	binary.Write(&b, le, uint32(0x0000001A)) // value = offset 26 (rel. TIFF) -> abs byte 32
	b.Write([]byte{0x00, 0x00, 0x00, 0x00})  // next IFD = 0
	// ExifSubIFD: 1 entry (starts at absolute byte 32)
	b.Write([]byte{0x01, 0x00})              // entry count
	binary.Write(&b, le, uint16(0x9003))     // tag DateTimeOriginal
	binary.Write(&b, le, uint16(0x0002))     // type ASCII
	binary.Write(&b, le, uint32(0x00000014)) // count 20
	binary.Write(&b, le, uint32(0x0000002C)) // value = offset 44 (rel. TIFF) -> abs byte 50
	b.Write([]byte{0x00, 0x00, 0x00, 0x00})  // next IFD = 0
	// The 20-byte date string at absolute byte 50
	b.Write(dt)

	return b.Bytes()
}
