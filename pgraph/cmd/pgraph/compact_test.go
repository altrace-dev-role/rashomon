package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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

func hexSum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
