//go:build !linux

package copy

import (
	"errors"
	"io"
	"os"
)

// kernelCopy copies src to dst byte-for-byte identical to the source. This is
// the portable fallback used on platforms without copy_file_range (e.g. macOS,
// Windows, BSD): it uses io.Copy, which produces an exact copy — just not
// kernel-accelerated like the Linux path. The destination is created/truncated;
// on failure the partial file is removed.
func kernelCopy(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}

	written, cerr := io.Copy(out, in)
	if cerr != nil {
		out.Close()
		os.Remove(dst)
		return cerr
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return err
	}

	info, serr := os.Stat(src)
	if serr != nil {
		return serr
	}
	if written != info.Size() {
		os.Remove(dst)
		return errors.New("incomplete copy: size mismatch")
	}
	return nil
}
