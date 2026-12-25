//go:build unix

package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

const w9Outside = "not the store's\n"

// w9LinkedBodies is a store whose bodies/ (level "bodies") or whose project
// directory under it (level "project") is a link to a directory outside the
// store. That directory holds old, a file with a copy's name, which any copy,
// eviction or forget that followed the link would remove or add to. The cap
// holds one transcript, so a copy has to evict.
func w9LinkedBodies(t *testing.T, level string) (st *Store, old string) {
	t.Helper()
	st = rc14Store(t, &BodiesSetting{MaxBytes: int64(len(w9Outside)), Projects: []string{rc14Key}})
	outside := t.TempDir()
	bodies := filepath.Join(st.Root(), DirBodies)
	link, holds := bodies, filepath.Join(outside, rc14Dir)
	if level == "project" {
		link, holds = filepath.Join(bodies, rc14Dir), outside
	}
	for _, dir := range []string{filepath.Dir(link), holds} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	old = filepath.Join(holds, "old.jsonl")
	if err := os.WriteFile(old, []byte(w9Outside), 0o600); err != nil {
		t.Fatal(err)
	}
	return st, old
}

// w9OutsideKept fails the test unless old is as it was and alone in its
// directory.
func w9OutsideKept(t *testing.T, call, old string) {
	t.Helper()
	if b, err := os.ReadFile(old); err != nil || string(b) != w9Outside {
		t.Errorf("%s changed a file outside the store: %q, %v", call, b, err)
	}
	if entries, err := os.ReadDir(filepath.Dir(old)); err != nil || len(entries) != 1 {
		t.Errorf("%s left %d entries outside the store (%v), want the one file", call, len(entries), err)
	}
}

// TestW9_ALinkAtTheBodiesIsNotFollowed: a link at bodies/, or at a project's
// directory under it, carries no copy, no eviction and no forget out of the
// store. The copy and the forget are refused with ErrNotDir. Eviction refuses
// a link at bodies/; a project's directory that is a link is no directory to
// its listing, so it counts and removes nothing there. Break: drop any of the
// unlinkedDir calls, and a file outside the store is written or removed.
func TestW9_ALinkAtTheBodiesIsNotFollowed(t *testing.T) {
	for _, level := range []string{"bodies", "project"} {
		t.Run(level, func(t *testing.T) {
			st, old := w9LinkedBodies(t, level)
			wrote, err := st.CopyBody("s1", rc14Source(t, []byte("{}\n")), rc14Key, rc14Dir, time.Now())
			if wrote || !errors.Is(err, regfile.ErrNotDir) {
				t.Errorf("CopyBody = (%v, %v), want (false, ErrNotDir)", wrote, err)
			}
			w9OutsideKept(t, "CopyBody", old)

			err = st.evictBodies(0, "")
			if refused := errors.Is(err, regfile.ErrNotDir); refused != (level == "bodies") || !refused && err != nil {
				t.Errorf("evictBodies = %v, want ErrNotDir for a link at bodies/ and nil for one below it", err)
			}
			w9OutsideKept(t, "evictBodies", old)

			removed, err := st.ForgetBodies(rc14Dir)
			if removed != 0 || !errors.Is(err, regfile.ErrNotDir) {
				t.Errorf("ForgetBodies = (%d, %v), want (0, ErrNotDir)", removed, err)
			}
			w9OutsideKept(t, "ForgetBodies", old)
		})
	}
}
