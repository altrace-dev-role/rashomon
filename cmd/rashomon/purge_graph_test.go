package main

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/purge"
	"github.com/altrace-dev-role/rashomon/internal/seed"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

func writeAnchors(t *testing.T, root string) {
	t.Helper()
	for _, a := range []string{purge.InstallMeta, purge.InstallKey} {
		if err := os.WriteFile(filepath.Join(root, a), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPurge_RemovesPromptTextFromSessionLog (W-M2.11 1d, ruling 16:06
// item 4): the session log holds prompt text under consent; a purge plan
// removes the file, and no file under the root holds the text afterwards.
func TestPurge_RemovesPromptTextFromSessionLog(t *testing.T) {
	const text = "quartzwombat distinctive prompt text"
	root := t.TempDir()
	writeAnchors(t, root)
	l := graph.OpenSessionLog(root, "github.com/x/y", graph.RevCommit("c1"), true)
	if err := l.Append(l.Session("s1"), l.Prompt("s1", 1, text)); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(l.Path); err != nil || !strings.Contains(string(b), "quartzwombat") {
		t.Fatalf("the log does not hold the prompt text before the purge: %v", err)
	}
	plan, err := purge.Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.RemoveRoot || len(plan.Foreign) != 0 {
		t.Fatalf("the plan keeps the root: Foreign %q", plan.Foreign)
	}
	if out := plan.Execute(); len(out.Remaining)+len(out.Stranded) != 0 {
		t.Fatalf("the purge left %q %q", out.Remaining, out.Stranded)
	}
	if _, err := os.Stat(l.Path); err == nil {
		t.Error("the session log is still there")
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), "quartzwombat") {
				t.Errorf("%s still holds the prompt text", p)
			}
		}
		return nil
	})
}

// TestPurge_EveryWriterFileIsOwned (W-M2.11 1d; the guard): a store built
// through the real writers where one exists (the evidence file at record
// scope v5 and, with
// session_content written first by name (as consent writes it), each unit's brief
// through graphBrief; the session log through OpenSessionLog; seed.json
// through seed.WriteKept), and every row of disclose's file inventory
// materialised, has nothing purge calls foreign. A row a new writer adds
// with no purge owner fails here. The sources/ row is the one exception and
// is checked the other way: no writer of rashomon's makes it, and purge must
// call it foreign. Witness: the prompt claims a unit, so at
// least one unit brief is on disk (W-M2.3 hook half, D8; a not-known
// prompt writes none and the guard would not reach that writer).
func TestPurge_EveryWriterFileIsOwned(t *testing.T) {
	root := t.TempDir()
	writeAnchors(t, root)
	if err := os.WriteFile(filepath.Join(root, store.FileSessionContent), []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteRecordScopeMarker(root, store.RecordScopeV5); err != nil {
		t.Fatal(err)
	}
	proj := t.TempDir()
	graphProject(t, proj)
	const prompt = "make session expiry in sessions.py respect the org-level timeout override."
	if _, ok := graphBrief(root, filepath.Join(proj, "services", "auth"), "s1", "p1", []byte(prompt)); !ok {
		t.Fatal("no brief")
	}
	if briefs, _ := filepath.Glob(filepath.Join(root, graph.StoreDir, graph.UnitBriefSubdir, "*", "*.json")); len(briefs) == 0 {
		t.Fatal("witness: the prompt wrote no unit brief, so the guard does not reach that writer")
	}
	if ev, _ := filepath.Glob(filepath.Join(root, graph.StoreDir, "*-*.txt")); len(ev) == 0 {
		t.Fatal("witness: the prompt wrote no evidence file, so the guard does not reach that writer")
	}
	l := graph.OpenSessionLog(root, "github.com/x/y", graph.RevCommit("c1"), true)
	if err := l.Append(l.Session("s1")); err != nil {
		t.Fatal(err)
	}
	if err := seed.WriteKept(root, seed.Kept{Version: 1, KeptAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	assertOwned(t, root)

	inv, err := disclose.Default()
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Files) < 20 {
		t.Fatalf("the inventory has %d rows, fewer than expected: the read is broken", len(inv.Files))
	}
	// A "*" stands for a name its writer chooses: a hex id, a fired event, a
	// baseline key and digest, a learner file, a unit brief's 32-hex digest,
	// a /clear folder's 64-hex digest of a working directory's path.
	// One fill per kind of name.
	fills := append([]string{"0123456789abcdef", "x1", "proj-0123456789ab", learn.FileKey, learn.FileSum, "0123456789abcdef0123456789abcdef", strings.Repeat("0123456789abcdef", 4)}, store.FiredEvents()...)
	for _, r := range inv.Files {
		rel := r.Pattern
		if r.Base != "" {
			rel = r.Base + "/" + r.Pattern
		}
		rel = strings.ReplaceAll(rel, "<session>", "sess1")
		if r.Base == learn.DirSources {
			// The one row rashomon reads and never writes: the review,
			// ticket and wiki text a person places there. Purge names the
			// folder as not written by rashomon and keeps the root with it
			// (the 1.2 review of 12-21, finding F2).
			one := placeRowFile(t, rel, fills[0])
			p, err := purge.Build(one, nil, "")
			if src := filepath.Join(one, learn.DirSources); err != nil || p.RemoveRoot || !slices.Contains(p.Foreign, src) {
				t.Errorf("inventory row %q is the person's: purge must name %s as not written by rashomon and keep the root: RemoveRoot %v, Foreign %q, err %v", path.Clean(rel), src, p.RemoveRoot, p.Foreign, err)
			}
			continue
		}
		owned := false
		for _, fill := range fills {
			one := placeRowFile(t, rel, fill)
			if p, err := purge.Build(one, nil, ""); err == nil && p.RemoveRoot && len(p.Foreign) == 0 {
				owned = true
				break
			}
		}
		if !owned {
			t.Errorf("inventory row %q is written by a store writer and purge calls every name it can make foreign", path.Clean(rel))
		}
	}
}

// placeRowFile makes a store in a new folder, with purge's anchors, holding
// the one file an inventory row's pattern names with each "*" as fill, and
// returns the store's root.
func placeRowFile(t *testing.T, rel, fill string) string {
	t.Helper()
	one := t.TempDir()
	writeAnchors(t, one)
	name := filepath.Join(one, filepath.FromSlash(strings.ReplaceAll(rel, "*", fill)))
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return one
}

func assertOwned(t *testing.T, root string) {
	t.Helper()
	p, err := purge.Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Foreign) != 0 || !p.RemoveRoot {
		t.Errorf("purge calls files the writers made foreign: RemoveRoot %v, Foreign %q", p.RemoveRoot, p.Foreign)
	}
}
