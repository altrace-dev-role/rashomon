//go:build unix

package regfile

import (
	"io/fs"
	"os"
	"runtime"
	"syscall"
)

// fstat is the kind and the size of the descriptor f holds, read by one
// fstat into a syscall.Stat_t on the stack: f.Stat reads the same call into
// an *os.fileStat on the heap (208 bytes on darwin), which every Open,
// OpenDir, OpenCapped and ReadCapped of a hook paid for
// (BenchmarkPostSteer). f.Fd leaves the descriptor as it is here: os switches
// one back to blocking only where os itself made it non-blocking, and these
// were opened with O_NONBLOCK. runtime.KeepAlive holds f past the call, so
// its finalizer cannot close the descriptor under the fstat. An interrupted
// call is made again, as os makes its own; a failure is the *fs.PathError
// (Op "stat") f.Stat returns.
func fstat(f *os.File) (fdStat, error) {
	var st syscall.Stat_t
	err := syscall.Fstat(int(f.Fd()), &st)
	for err == syscall.EINTR {
		err = syscall.Fstat(int(f.Fd()), &st)
	}
	runtime.KeepAlive(f)
	if err != nil {
		return fdStat{}, &fs.PathError{Op: "stat", Path: f.Name(), Err: err}
	}
	kind := st.Mode & syscall.S_IFMT
	return fdStat{regular: kind == syscall.S_IFREG, dir: kind == syscall.S_IFDIR, size: st.Size}, nil
}
