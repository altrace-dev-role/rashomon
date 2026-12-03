//go:build !unix

package hook

import "os"

// enterable reports whether dir names a directory. Where there is no unix
// access call (Windows), a directory that os.Stat reads is taken as one the
// shell may enter.
func enterable(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}
