//go:build unix

package hook

import "syscall"

// enterable reports whether dir names a directory this process could enter
// now, as the shell's cd asks the kernel: stat follows links, the mode says
// directory, and access with X_OK (1) says this user may search it. EINTR is
// retried, as os.Stat retries it (internal/graph's indexAt is the pattern).
func enterable(dir string) bool {
	var st syscall.Stat_t
	for {
		err := syscall.Stat(dir, &st)
		if err == nil {
			break
		}
		if err != syscall.EINTR {
			return false
		}
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return false
	}
	for {
		err := syscall.Access(dir, 1)
		if err != syscall.EINTR {
			return err == nil
		}
	}
}
