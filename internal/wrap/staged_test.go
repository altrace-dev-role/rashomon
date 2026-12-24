package wrap

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// recorded is what git 2.39.3 printed for StagedDiff's arguments over one
// change of each kind.
var recorded = strings.Join([]string{
	":100644 100644 20b5be9 88f3700 M", "bin.dat", ":000000 100644 0000000 e69de29 A", "empty.txt",
	":100644 000000 286c5f5 0000000 D", "gone.txt", ":000000 100644 0000000 8ba3a16 A", "new file.txt",
	":100644 100755 1a24852 1a24852 M", "run.sh", ":100644 120000 587be6b dab8c79 T", "turn.txt",
	":100644 100644 814f4a4 879de50 M", "zed.txt", ""}, "\x00") + "\x00" + `diff --git a/bin.dat b/bin.dat
index 20b5be9..88f3700 100644
Binary files a/bin.dat and b/bin.dat differ
diff --git a/empty.txt b/empty.txt
new file mode 100644
index 0000000..e69de29
diff --git a/gone.txt b/gone.txt
deleted file mode 100644
index 286c5f5..0000000
--- a/gone.txt
+++ /dev/null
@@ -1 +0,0 @@
-DEBUG gone
diff --git a/new file.txt b/new file.txt
new file mode 100644
index 0000000..8ba3a16
--- /dev/null
+++ b/new file.txt	
@@ -0,0 +1,2 @@
+DEBUG one
+DEBUG two
diff --git a/run.sh b/run.sh
old mode 100644
new mode 100755
diff --git a/turn.txt b/turn.txt
deleted file mode 100644
index 587be6b..0000000
--- a/turn.txt
+++ /dev/null
@@ -1 +0,0 @@
-DEBUG
diff --git a/turn.txt b/turn.txt
new file mode 120000
index 0000000..dab8c79
--- /dev/null
+++ b/turn.txt
@@ -0,0 +1 @@
+plain.txt
\ No newline at end of file
diff --git a/zed.txt b/zed.txt
index 814f4a4..879de50 100644
--- a/zed.txt
+++ b/zed.txt
@@ -2 +2,2 @@ DEBUG in the heading
--- DEBUG a removed line that looks like a header
+++ DEBUG an added one
+++ b/DEBUG
@@ -9 +10 @@
-DEBUG moved
+DEBUG moved
`

func debugRule() spec.DeclaredRule {
	return declared("debug", spec.ForbidCode, func(r *spec.Rule) { r.Pattern, r.Paths = `DEBUG`, []string{"*"} })
}

func TestStaged_RecordedForm(t *testing.T) {
	w := newWatch(Options{Spec: compiled(debugRule())}, "")
	got, err := w.staged([]byte(recorded))
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Path: "bin.dat", Op: Modified, unread: true},
		{Path: "empty.txt", Op: Created},
		{Path: "gone.txt", Op: Deleted},
		{Path: "new file.txt", Op: Created, added: map[string]int{"rule:debug": 2}},
		{Path: "run.sh", Op: Modified},
		{Path: "turn.txt", Op: Modified},
		{Path: "zed.txt", Op: Modified, added: map[string]int{"rule:debug": 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("staged:\n got %+v\nwant %+v", got, want)
	}
	if got, err := w.staged(nil); err != nil || len(got) != 0 {
		t.Errorf("nothing staged: %v, %v", got, err)
	}
}

func TestStaged_Refused(t *testing.T) {
	w := newWatch(Options{}, "")
	for name, in := range map[string]string{
		"not a raw diff":               "diff --git a/a b/a\n",
		"a record cut":                 ":100644 100644 20b5be9 88f3700 M\x00bin.dat",
		"a rename, which was off":      ":100644 100644 20b5be9 88f3700 R100\x00a\x00b\x00\x00",
		"an unmerged path":             ":000000 100644 0000000 0000000 U\x00a\x00\x00* Unmerged path a\n",
		"fewer patches than records":   recorded[:strings.LastIndex(recorded, "diff --git")],
		"more patches than records":    recorded + "diff --git a/x b/x\n",
		"words before the first patch": ":000000 100644 0000000 e69de29 A\x00x\x00\x00warning: x\ndiff --git a/x b/x\n",
		"a path that leaves the root":  ":000000 100644 0000000 e69de29 A\x00../x\x00\x00diff --git a/x b/x\n",
		// W7C-Diff-1 #11: what a hook prints after a git that failed, wherever
		// git stopped.
		"a git that failed at once":       diffFailed,
		"one that failed in its records":  ":000000 100644 0000000 e69de29 A\x00x\x00" + diffFailed,
		"one that failed at the patches":  ":000000 100644 0000000 e69de29 A\x00x\x00\x00" + diffFailed,
		"one that failed after a patch":   recorded + diffFailed,
		"one that failed inside a header": ":000000 100644 0000000 e69de29 A\x00x\x00\x00diff --git a/x b/x\nnew file mode 100644\n" + diffFailed,
	} {
		if got, err := w.staged([]byte(in)); !errors.Is(err, ErrDiff) || got != nil {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

// TestStaged_LiveGit reads what the git on this machine prints.
func TestStaged_LiveGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	git := func(args ...string) []byte {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = root
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@y.z",
			"GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@y.z")
		var errb bytes.Buffer
		c.Stderr = &errb
		out, err := c.Output()
		if err != nil {
			t.Fatalf("git %q: %v: %s", args, err, errb.String())
		}
		return out
	}
	git("init", "-q", ".")
	for p, s := range map[string]string{"zed.txt": "a\nb\n", "turn": "DEBUG\n", "gone.txt": "g\n", "bin": "a\x00b"} {
		put(t, root, p, s)
	}
	git("add", "-A")
	git("commit", "-qm", "base")
	must(t, os.Remove(filepath.Join(root, "turn")))
	must(t, os.Symlink("zed.txt", filepath.Join(root, "turn")))
	must(t, os.Remove(filepath.Join(root, "gone.txt")))
	put(t, root, "bin", "a\x00c")
	put(t, root, "new\nline.txt", "DEBUG\n")
	put(t, root, "zed.txt", "a\nDEBUG\n")
	git("add", "-A")
	// A person's own settings that change how a diff prints.
	for _, kv := range [][2]string{{"diff.submodule", "log"}, {"diff.noprefix", "true"}, {"diff.renames", "copies"}, {"color.ui", "always"}, {"diff.external", "false"}} {
		git("config", kv[0], kv[1])
	}
	git("update-index", "--add", "--cacheinfo", "160000,"+sha('a')+",module")
	got, err := newWatch(Options{Spec: compiled(debugRule())}, "").staged(git(StagedDiff()...))
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{{Path: "bin", Op: Modified, unread: true}, {Path: "gone.txt", Op: Deleted},
		{Path: "module", Op: Created}, {Path: "new\nline.txt", Op: Created, added: map[string]int{"rule:debug": 1}}, {Path: "turn", Op: Modified},
		{Path: "zed.txt", Op: Modified, added: map[string]int{"rule:debug": 1}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("staged:\n got %+v\nwant %+v", got, want)
	}
}
