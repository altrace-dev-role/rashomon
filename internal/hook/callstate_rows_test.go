package hook

import (
	"encoding/hex"
	"os"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/treestate"
)

// TestIG18_CallStateReadsTheBeforeCallFileInAStore (callState, rule 9's
// call_state, over a real store): "same" where the before-call file's
// digest is the after walk's and no folder was skipped, "moved" where the
// digests differ, and nil with no before-call file, with a file of another
// root, and with equal digests where a folder was skipped at the before
// walk or at the after walk. A real walk's digest binds the folders it
// skipped (stateSum), so two real walks with equal digests skipped the same
// folders; the last two rows' files carry the other walk's digest, so each
// holds one half of the skipped check alone. A row's file is nil where
// none is written, and its want "" where callState reads nil. Break: drop
// the root compare or either half of the skipped check, or read equal
// digests as moved.
func TestIG18_CallStateReadsTheBeforeCallFileInAStore(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const session = "s1"
	if err := os.MkdirAll(st.RunDir(session), 0o700); err != nil {
		t.Fatal(err)
	}
	key := st.Key()
	root := treestate.RootKey(key, "/work/app")
	header := treestate.Header{Family: treestate.FamilyKey(key, "pytest", "/work/app"), Root: root}
	listed := treestate.Walked{Table: treestate.Table{{Key: treestate.Key{1}, Size: 6, Mod: 1}}}
	rewritten := treestate.Walked{Table: treestate.Table{{Key: treestate.Key{1}, Size: 7, Mod: 2}}}
	skipping := treestate.Walked{Table: listed.Table, Skipped: []treestate.Key{{2}}}
	// withDigestOf is walk's before-call file of rootKey with its digest,
	// the file's last bytes in both forms, swapped for other's.
	withDigestOf := func(rootKey treestate.Key, walk, other treestate.Walked) []byte {
		file := treestate.EncodePre(rootKey, walk)
		sum, err := hex.DecodeString(other.StateDigest())
		if err != nil {
			t.Fatal(err)
		}
		at := len(file) - len(sum)
		copy(file[at:], sum)
		return file
	}
	for _, row := range []struct {
		name  string
		file  []byte
		after treestate.Walked
		want  string
	}{
		{"equal digests, no folder skipped", treestate.EncodePre(root, listed), listed, "same"},
		{"different digests", treestate.EncodePre(root, listed), rewritten, "moved"},
		{"no before-call file", nil, listed, ""},
		{"a file of another root", treestate.EncodePre(treestate.RootKey(key, "/work/other"), listed), listed, ""},
		{"equal digests, a folder skipped at the before walk", withDigestOf(root, skipping, listed), listed, ""},
		{"equal digests, a folder skipped at the after walk", withDigestOf(root, listed, skipping), skipping, ""},
	} {
		toolUseID := "toolu_" + row.name
		pre := treestate.FileName(key, treestate.RolePre, toolUseID)
		if row.file != nil {
			if err := st.WriteTreeState(session, pre, row.file); err != nil {
				t.Fatal(err)
			}
		}
		read := ""
		if got := callState(st, session, pre, header, row.after); got != nil {
			read = *got
			if read == "" {
				t.Errorf("%s: callState read an empty word", row.name)
			}
		}
		if read != row.want {
			t.Errorf("%s: callState read %q, want %q (\"\" is nil)", row.name, read, row.want)
		}
	}
}
