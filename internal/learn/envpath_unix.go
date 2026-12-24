//go:build unix

package learn

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// CheckEnvPathRender is whether `varName=dir` may be shown as a suggestion
// (LRN-35), asked when it would be rendered, since a directory changes after
// it is recorded. It refuses a shared cache's variable (ErrSharedCache), and
// a directory that is a link, that others can write, that lies in a
// repository's work tree (repoRoot, or any with a .git), or that is under a
// temporary directory and not the owner's alone.
func CheckEnvPathRender(varName, dir, repoRoot string) error {
	if sharedCache(varName) {
		return ErrSharedCache
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("%w: it is not an absolute path", errEnvPath)
	}
	info, err := os.Lstat(filepath.Clean(dir))
	if err != nil {
		return fmt.Errorf("%w: it cannot be read", errEnvPath)
	}
	perm := info.Mode().Perm()
	switch {
	case !info.IsDir(): // a link too: Lstat does not follow it
		return fmt.Errorf("%w: it is a link or no directory", errEnvPath)
	case perm&0o022 != 0:
		return fmt.Errorf("%w: others can write to it", errEnvPath)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid != uint32(os.Getuid()) {
		return fmt.Errorf("%w: it is owned by another user", errEnvPath)
	}
	// Links above it are followed from here on: /tmp is one on some systems.
	at, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("%w: it cannot be read", errEnvPath)
	}
	for _, tmp := range []string{os.TempDir(), "/tmp", "/var/tmp"} {
		if beneath(at, tmp) && perm != 0o700 {
			return fmt.Errorf("%w: it is temporary and open to others", errEnvPath)
		}
	}
	if repoRoot != "" && beneath(at, repoRoot) {
		return fmt.Errorf("%w: it is inside the repository", errEnvPath)
	}
	for p := at; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
			return fmt.Errorf("%w: it is inside a work tree", errEnvPath)
		}
		if p == filepath.Dir(p) {
			return nil
		}
	}
}

// beneath is whether at, a path with no link in it, is dir or below it.
func beneath(at, dir string) bool {
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		dir = d
	}
	r, err := filepath.Rel(dir, at)
	return err == nil && r != ".." && !strings.HasPrefix(r, "../")
}
