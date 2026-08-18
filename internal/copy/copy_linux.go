//go:build linux

package copy

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// kernelCopy copies src to dst entirely in the kernel via copy_file_range(2),
// so the runtime never buffers or re-creates the file contents. The
// destination is created/truncated; on failure the partial file is removed.
// It returns an error if the copy is incomplete.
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

	inFd := int(in.Fd())
	outFd := int(out.Fd())
	var total int64
	for {
		n, cperr := unix.CopyFileRange(inFd, nil, outFd, nil, 1<<30, 0)
		if n > 0 {
			total += int64(n)
			continue
		}
		if cperr != nil && cperr != unix.EINTR {
			out.Close()
			os.Remove(dst)
			return cperr
		}
		if cperr == nil {
			break // EOF
		}
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	info, serr := os.Stat(src)
	if serr != nil {
		return serr
	}
	if total != info.Size() {
		os.Remove(dst)
		return errors.New("incomplete copy: size mismatch")
	}
	return nil
}
