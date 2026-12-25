package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestBodies_ManyProjectsSwitchedAtOnceAreAllKept: bodies.json lists every
// project, so two verbs that read it before either writes would lose one.
// Break: take no lock over the read and the write.
func TestBodies_ManyProjectsSwitchedAtOnceAreAllKept(t *testing.T) {
	st, _, _ := bodiesHere(t)
	const n = 16
	var want []string
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		key := fmt.Sprintf("/w/p%02d", i)
		want = append(want, key)
		wg.Go(func() { errs[i] = switchBodies(st.Root(), "on", key, 0) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	set, ok, err := store.ReadBodies(st.Root())
	got := slices.Sorted(slices.Values(set.Projects))
	if !ok || err != nil || !slices.Equal(got, want) {
		t.Errorf("listed %q (%v, %v), want all %d", got, ok, err, n)
	}
}

// TestBodies_OffWithNoStoreMakesNone: where there is no store nothing is
// copied, so off has nothing to do and says so.
func TestBodies_OffWithNoStoreMakesNone(t *testing.T) {
	home := filepath.Join(t.TempDir(), "none")
	t.Setenv("RASHOMON_HOME", home)
	t.Setenv("CLAUDECODE", "")
	var out bytes.Buffer
	if err := cmdBodies([]string{"off"}, &out); err != nil || !strings.HasPrefix(out.String(), "bodies: off") {
		t.Errorf("bodies off = %v, %q; want it said to be off", err, out.String())
	}
	if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("bodies off made a store: %v", err)
	}
}
