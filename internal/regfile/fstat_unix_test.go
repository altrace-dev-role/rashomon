//go:build unix

package regfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestW8_FstatReadsOnTheStack: fstat reads a descriptor's kind and size into
// a syscall.Stat_t on the stack and allocates nothing, for a regular file
// and for a directory, where f.Stat allocates the *os.fileStat it returns
// for the same answer: every Open, OpenDir, OpenCapped and ReadCapped of a
// hook paid for that one (BenchmarkPostSteer's budget holds the sum; this
// holds the call). The answer is f.Stat's own, and a descriptor that is
// closed fails as f.Stat does, with a *fs.PathError whose Op is "stat" and
// whose Path is the file's name. Premise: f.Stat of the same descriptor
// allocates. Break: read the descriptor with f.Stat.
func TestW8_FstatReadsOnTheStack(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		path string
		want fdStat
	}{
		{"a regular file", path, fdStat{regular: true, size: 5}},
		{"a directory", dir, fdStat{dir: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := openNonblocking(c.path, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close() //nolint:errcheck // read-only
			var got fdStat
			if n := testing.AllocsPerRun(100, func() { got, err = fstat(f) }); n != 0 || err != nil {
				t.Errorf("fstat: %v allocations a call, err %v, want 0 and nil", n, err)
			}
			// A directory's size is the file system's own, and no reader's.
			if got.regular != c.want.regular || got.dir != c.want.dir || got.regular && got.size != c.want.size {
				t.Errorf("fstat = %+v, want %+v", got, c.want)
			}
			fi, err := f.Stat()
			if err != nil || fi.Mode().IsRegular() != got.regular || fi.IsDir() != got.dir || fi.Size() != got.size {
				t.Errorf("f.Stat = %v, dir %v, %d bytes (%v), want fstat's %+v", fi.Mode(), fi.IsDir(), fi.Size(), err, got)
			}
			if n := testing.AllocsPerRun(100, func() { _, _ = f.Stat() }); n == 0 {
				t.Errorf("premise: f.Stat allocates nothing here, so this test holds nothing")
			}
		})
	}
	f, err := openNonblocking(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	var pe *fs.PathError
	if st, err := fstat(f); !errors.As(err, &pe) || pe.Op != "stat" || pe.Path != path || st != (fdStat{}) {
		t.Errorf("fstat(a closed file) = %+v, %v, want a stat PathError for %s and no answer", st, err, path)
	}
}
