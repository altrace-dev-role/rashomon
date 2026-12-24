package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

func TestPL5_CompactRewritesLogAndUpdatesWalkVouch(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, pgraph.StateDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var l pgraph.Log
	p, err := pgraph.ProposedProducer("gotypes", "1")
	if err != nil {
		t.Fatal(err)
	}
	cfg := "linux/amd64/cgo=0/tags="
	if _, err := l.Reconcile(p, cfg, "c1", []pgraph.Triple{{Subject: "a", Predicate: pgraph.Calls, Object: "b"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Reconcile(p, cfg, "c2", []pgraph.Triple{{Subject: "a", Predicate: pgraph.Calls, Object: "c"}}); err != nil {
		t.Fatal(err)
	}
	origLog := l.Encode()
	digests := []byte("pgraph-digests v0\n")
	symbols := []byte("pgraph-symbols v0\ndigests\t" + hexSum(digests) + "\n")
	walk := encodeWalk("w1", origLog, digests, symbols)
	for name, body := range map[string][]byte{
		pgraph.LogFile:     origLog,
		pgraph.DigestsFile: digests,
		pgraph.SymbolsFile: symbols,
		walkFile:           walk,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var out, errs bytes.Buffer
	if code := run([]string{"compact", root}, &out, &errs); code != 0 {
		t.Fatalf("pgraph compact exit %d: %s", code, errs.String())
	}
	if !strings.Contains(out.String(), "compacted 3 records to 1 live facts") {
		t.Errorf("stdout = %q", out.String())
	}

	newLog, err := os.ReadFile(filepath.Join(dir, pgraph.LogFile))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := pgraph.DecodeLog(newLog)
	if err != nil {
		t.Fatalf("DecodeLog after compact: %v", err)
	}
	if decoded.Len() != 1 || !bytes.Equal(decoded.View(), l.View()) {
		t.Errorf("compacted log mismatch: len=%d view=%q want=%q", decoded.Len(), decoded.View(), l.View())
	}
	gotWalk, err := os.ReadFile(filepath.Join(dir, walkFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotWalk), "log\t"+hexSum(newLog)+"\n") {
		t.Errorf("walk file did not update log sha256:\n%s", gotWalk)
	}
}

// retracted is a root whose .pgraph holds a log of three records, one fact
// of them live, beside its digests and symbols and no walk file: a log a
// compaction rewrites. It returns the root, its .pgraph and the log.
func retracted(t *testing.T) (root, dir string, log []byte) {
	t.Helper()
	root = t.TempDir()
	dir = filepath.Join(root, pgraph.StateDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var l pgraph.Log
	p, err := pgraph.ProposedProducer("gotypes", "1")
	if err != nil {
		t.Fatal(err)
	}
	cfg := "linux/amd64/cgo=0/tags="
	for _, at := range [][2]string{{"c1", "b"}, {"c2", "c"}} {
		if _, err := l.Reconcile(p, cfg, at[0], []pgraph.Triple{{Subject: "a", Predicate: pgraph.Calls, Object: at[1]}}); err != nil {
			t.Fatal(err)
		}
	}
	log = l.Encode()
	write(t, filepath.Join(dir, pgraph.LogFile), string(log))
	write(t, filepath.Join(dir, pgraph.DigestsFile), walkDigests)
	write(t, filepath.Join(dir, pgraph.SymbolsFile), walkSymbols)
	return root, dir, log
}

// The digests and symbols retracted writes.
const (
	walkDigests = "pgraph-digests v0\n"
	walkSymbols = "pgraph-symbols v0\n"
)

// compact runs `pgraph compact root`, which must rewrite the log, and
// returns the log it wrote.
func compact(t *testing.T, root string) []byte {
	t.Helper()
	var out, errs bytes.Buffer
	if code := run([]string{"compact", root}, &out, &errs); code != 0 || !strings.Contains(out.String(), "compacted 3 records to 1 live facts") {
		t.Fatalf("pgraph compact: exit %d, stdout %q, stderr %q; want 3 records compacted to 1", code, out.String(), errs.String())
	}
	return read(t, filepath.Join(root, pgraph.StateDir, pgraph.LogFile))
}

// TestPL5_CompactRewritesTheLogLineOfEveryWalkFileThatVouched (W6-2): a walk
// file names the log by its SHA-256 on its third line, and a compaction
// rewrites that line where it named the log as it was: in the five lines a
// sync writes today and in the four of a pgraph from before the symbols
// sidecar, which the platform reader still takes as a vouch. Every other
// line stays byte for byte, so a digests line that vouched for another
// sync's file vouches for no more than it did. A walk file that named
// another log, or is no walk file of this form, is left as it is. Break:
// rewrite only a file of five lines, and the four-line file keeps the old
// log's sum, so the platform reads the compacted log as not vouched for
// until the next sync.
func TestPL5_CompactRewritesTheLogLineOfEveryWalkFileThatVouched(t *testing.T) {
	const walkLine = walkHeader + "\nwalk\tw1\n"
	digests, symbols, other := "digests\t"+hexSum([]byte(walkDigests))+"\n", "symbols\t"+hexSum([]byte(walkSymbols))+"\n", hexSum([]byte("another file"))
	for _, tc := range []struct {
		name, walk string // LOG stands for the SHA-256 of the log
		rewritten  bool
	}{
		{"five lines", walkLine + "log\tLOG\n" + digests + symbols, true},
		{"four lines, from before the symbols", walkLine + "log\tLOG\n" + digests, true},
		{"four lines, the digests another sync's", walkLine + "log\tLOG\ndigests\t" + other + "\n", true},
		{"five lines, the symbols another sync's", walkLine + "log\tLOG\n" + digests + "symbols\t" + other + "\n", true},
		{"no final newline", walkLine + "log\tLOG\n" + strings.TrimSuffix(digests, "\n"), true},
		{"another log", walkLine + "log\t" + other + "\n" + digests + symbols, false},
		{"another header", "pgraph-walk v1\nwalk\tw1\nlog\tLOG\n" + digests + symbols, false},
		{"no walk line", walkHeader + "\nlog\tLOG\n" + digests + symbols, false},
		{"six lines", walkLine + "log\tLOG\n" + digests + symbols + "more\tLOG\n", false},
	} {
		root, dir, log := retracted(t)
		before := strings.ReplaceAll(tc.walk, "LOG", hexSum(log))
		write(t, filepath.Join(dir, walkFile), before)
		compacted := compact(t, root)
		want := before
		if tc.rewritten {
			want = strings.Replace(before, "log\t"+hexSum(log), "log\t"+hexSum(compacted), 1)
			if !strings.HasSuffix(want, "\n") {
				want += "\n"
			}
		}
		if got := string(read(t, filepath.Join(dir, walkFile))); got != want {
			t.Errorf("%s: the walk file after a compaction:\n%s\nwant:\n%s", tc.name, got, want)
		}
	}
	// With no walk file there is none after, and the log is compacted all
	// the same.
	root, dir, _ := retracted(t)
	compact(t, root)
	if _, err := os.Lstat(filepath.Join(dir, walkFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a compaction beside no walk file wrote one (%v)", err)
	}
}

// TestPL5_CompactRemovesARefusal (W6-2): a walk file that holds "refused"
// keeps every hook off its tree until an edit, and the sync it speaks of was
// refused over the log as it was, one that would have passed its cap among
// them. A compaction that rewrites the log removes that walk file, so the
// next hook syncs the tree again; one that finds nothing to drop leaves the
// log and the refusal as they are. Break: leave the walk file alone, and the
// refusal outlives the compaction that was run to end it.
func TestPL5_CompactRemovesARefusal(t *testing.T) {
	root, dir, _ := retracted(t)
	walkPath := filepath.Join(dir, walkFile)
	refusal := string(encodeWalk("w1", nil, nil, nil))
	write(t, walkPath, refusal)
	if last := readWalk(dir); !last.refused || last.walk != "w1" {
		t.Fatalf("premise: the walk file reads %+v, want a refusal of w1", last)
	}
	compact(t, root)
	if _, err := os.Lstat(walkPath); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the refusal is still there after a compaction (%v)", err)
	}
	if last := readWalk(dir); last.refused || last.synced {
		t.Errorf("after the compaction the walk file reads %+v, want nothing remembered", last)
	}

	write(t, walkPath, refusal)
	var out, errs bytes.Buffer
	if code := run([]string{"compact", root}, &out, &errs); code != 0 || !strings.Contains(out.String(), "compacted 1 records to 1 live facts") {
		t.Fatalf("a second compaction: exit %d, stdout %q, stderr %q; want nothing to drop", code, out.String(), errs.String())
	}
	if got := string(read(t, walkPath)); got != refusal {
		t.Errorf("a compaction that dropped nothing changed the refusal to %q", got)
	}
}

func hexSum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
