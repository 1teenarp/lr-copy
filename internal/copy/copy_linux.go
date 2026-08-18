//go:build linux

package copy

import (
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// kernelCopy copies src to dst byte-for-byte identical to the source. It first
// tries copy_file_range(2) so data moves in the kernel; when the source and
// destination filesystems don't support it (e.g. a USB drive vs a ZFS pool),
// copy_file_range returns EXDEV and we fall back to a generic io.Copy. The
// destination is created/truncated; on failure the partial file is removed.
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

	total, cerr := copyFileRange(in, out)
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
	if total != info.Size() {
		os.Remove(dst)
		return errors.New("incomplete copy: size mismatch")
	}
	return nil
}

// copyFileRange copies in -> out via copy_file_range(2). When the kernel
// reports the operation is unsupported across the two filesystems (EXDEV,
// EOPNOTSUPP, EINVAL, ENOSYS), it falls back to a generic io.Copy starting at
// the current offsets (covering any bytes already copied). It returns the total
// number of bytes written.
func copyFileRange(in, out *os.File) (int64, error) {
	inFd := int(in.Fd())
	outFd := int(out.Fd())
	var total int64
	for {
		n, cperr := unix.CopyFileRange(inFd, nil, outFd, nil, 1<<30, 0)
		if n > 0 {
			total += int64(n)
			continue
		}
		switch cperr {
		case nil:
			return total, nil // EOF reached
		case unix.EINTR:
			continue
		}
		// copy_file_range(2) returns EXDEV (and similar) when the filesystems
		// can't copy across devices — fall back to a generic buffered copy.
		if cperr == unix.EXDEV || cperr == unix.EOPNOTSUPP || cperr == unix.EINVAL || cperr == unix.ENOSYS {
			n, err := io.Copy(out, in)
			return total + n, err
		}
		return total, cperr
	}
}
