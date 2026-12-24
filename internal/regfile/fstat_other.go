//go:build !unix

package regfile

import "os"

// fstat is the kind and the size of the descriptor f holds, from f.Stat
// where the platform has no syscall.Fstat to read on the stack (the windows
// build).
func fstat(f *os.File) (fdStat, error) {
	fi, err := f.Stat()
	if err != nil {
		return fdStat{}, err
	}
	return fdStat{regular: fi.Mode().IsRegular(), dir: fi.IsDir(), size: fi.Size()}, nil
}
