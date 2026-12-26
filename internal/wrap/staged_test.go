package wrap

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/spec"
	"github.com/altrace-ai/rashomon/internal/verify"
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
	// And one of the repository's own, which leaves the module out of a diff.
	put(t, root, ".gitmodules", "[submodule \"module\"]\n\tpath = module\n\turl = ./module\n\tignore = all\n")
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

// What a link took the place of is gone, and a link's target is no code: a
// binary file that turned into one was read as far as any rule reads it (Wave
// X-C L9). A link that turned into a binary file was not. Break: judge either
// side.
func TestStaged_ALinkInABinaryFilesPlaceIsRead(t *testing.T) {
	const gone, made = "diff --git a/src/a.x b/src/a.x\n", "diff --git a/src/a.x b/src/a.x\n"
	for _, c := range []struct {
		name, from, to, body string
		unread               bool
	}{
		{"a link for a binary file", "100644", gitLink, gone + "Binary files a/src/a.x and /dev/null differ\n" + made + "@@ -0,0 +1 @@\n+DEBUG\n", false},
		{"a module for a binary file", "100644", gitModule, gone + "Binary files a/src/a.x and /dev/null differ\n" + made + "@@ -0,0 +1 @@\n+DEBUG\n", false},
		{"a binary file for a link", gitLink, "100644", gone + "@@ -1 +0,0 @@\n-DEBUG\n" + made + "Binary files /dev/null and b/src/a.x differ\n", true},
	} {
		w := newWatch(Options{Spec: compiled(debugRule())}, "")
		cs, err := w.staged([]byte(":" + c.from + " " + c.to + " " + sha('a') + " " + sha('b') + " T\x00src/a.x\x00\x00" + c.body))
		must(t, err)
		if len(cs) != 1 || cs[0].Op != Modified || cs[0].unread != c.unread || cs[0].added["rule:debug"] != 0 {
			t.Errorf("%s: %+v, want one change, unread %v", c.name, cs, c.unread)
		}
	}
}

// naiveStaged is the added lines of a rule's word a diff shows of each path,
// read a line at a time: what is put in less what is taken out, over the sides
// that are files. It stands in for staged on a diff staged took.
func naiveStaged(data, word string) (net map[string]int, binary map[string]bool) {
	net, binary = map[string]int{}, map[string]bool{}
	var paths []string
	var file [][2]bool
	fields := strings.Split(data, "\x00")
	at := 0
	for ; at+1 < len(fields) && strings.HasPrefix(fields[at], ":"); at += 2 {
		f := strings.Fields(fields[at][1:])
		n := 1
		if f[4] == "T" {
			n = 2
		}
		for range n {
			paths = append(paths, fields[at+1])
			file = append(file, [2]bool{f[0] != gitLink && f[0] != gitModule, f[1] != gitLink && f[1] != gitModule})
		}
	}
	p, in := -1, false
	body := strings.TrimPrefix(strings.Join(fields[at:], "\x00"), "\x00")
	for _, l := range strings.SplitAfter(body, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			p, in = p+1, false
		case strings.HasPrefix(l, "@@ "):
			in = true
		case !in && strings.HasPrefix(l, "Binary files ") && file[p][1]:
			binary[paths[p]] = true
		case in && strings.HasPrefix(l, "+") && file[p][1] && verify.ClassOf(paths[p]) != verify.ClassGenerated:
			net[paths[p]] += strings.Count(l[1:], word)
		case in && strings.HasPrefix(l, "-") && file[p][0] && verify.ClassOf(paths[p]) != verify.ClassGenerated:
			net[paths[p]] -= strings.Count(l[1:], word)
		}
	}
	return net, binary
}

// FuzzStaged: staged reads any bytes without a panic. Of a diff it takes, every
// path of the list is a change, each counts the word a line-by-line reading
// counts, and a file git shows no content of is never one that was read, unless
// what is there now is a link or a module. data is
// a diff whole; script builds one of git's own form, a file for every two bytes.
func FuzzStaged(f *testing.F) {
	header := ":100644 100644 " + sha('a') + " " + sha('b') + " M\x00a.go\x00\x00"
	f.Add([]byte(header+"diff --git a/a.go b/a.go\n@@ -1 +1 @@\n-x\n+DEBUG\n"), []byte{0, 1, 1, 10, 2, 3, 3, 12, 5, 10, 9, 10})
	f.Add([]byte(header+"diff --git a/a.go b/a.go\nBinary files a/a.go and b/a.go differ\n"), []byte{2, 9, 0, 11, 3, 13})
	f.Add([]byte(":120000 100644 "+sha('a')+" "+sha('b')+" T\x00l\x00\x00diff --git a/l b/l\n@@ -1 +0,0 @@\n-DEBUG\n\\ No newline\ndiff --git a/l b/l\n@@ -0,0 +1 @@\n+DEBUG\n"), []byte{})
	f.Add([]byte("x"), []byte{1})
	f.Add([]byte(":10064\xc7 100644 aaaaqaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa bbbbbbbbbbbbbbbbbbbbbbbbbbbbabbb M\x00abbbbDgoB\x7f\xff\n\x00\x00diff --git a/a.go b/b.go\n@@ -1 \xfa\x00\x00\xfa@\n-x\n:10064\xc7 100644 aaaaqaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa bbbbbbbbbbbbbbbbbbbbbbbbbbbbabbb M\x00abbbbDgoB\x7f\xff\n\x00+DEBUG\n"), []byte(":10064\xc7 1006"))
	f.Add([]byte(":100644 100644 "+sha('a')+" "+sha('b')+" M\x00go.sum\x00\x00diff --git a/go.sum b/go.sum\n@@ -1 +1 @@\n-x\n+DEBUG\n"), []byte{})
	f.Fuzz(func(t *testing.T, data, script []byte) {
		if len(data) > 16<<10 || len(script) > 64 {
			return
		}
		var list, body strings.Builder
		for i := 0; i+1 < len(script); i += 2 {
			status, what := string("AMDT"[script[i]%4]), script[i+1]
			modes := [2]string{"100644", "100644"}
			if script[i]&4 != 0 {
				modes[0] = gitLink
			}
			if script[i]&8 != 0 {
				modes[1] = gitModule
			}
			path := fmt.Sprintf("d/f%d.go", i)
			fmt.Fprintf(&list, ":%s %s %s %s %s\x00%s\x00", modes[0], modes[1], sha('a'), sha('b'), status, path)
			n := 1
			if status == "T" {
				n = 2
			}
			for range n {
				fmt.Fprintf(&body, "diff --git a/%s b/%s\nindex a..b\n", path, path)
				if what&1 != 0 {
					fmt.Fprintf(&body, "Binary files a/%s and b/%s differ\n", path, path)
					continue
				}
				body.WriteString("@@ -1 +1 @@\n" + strings.Repeat("-DEBUG x\n", int(what>>1&3)) + strings.Repeat("+diff --git DEBUG DEBUG\n", int(what>>3&3)) + "\\ No newline at end of file\n")
			}
		}
		built := ""
		if list.Len() > 0 {
			built = list.String() + "\x00" + body.String()
		}
		w := newWatch(Options{Spec: compiled(debugRule())}, "")
		for i, diff := range []string{built, string(data)} {
			cs, err := w.staged([]byte(diff))
			if err != nil {
				if i == 0 || !errors.Is(err, ErrDiff) || cs != nil {
					t.Fatalf("staged(%q) = %+v, %v", diff, cs, err)
				}
				continue
			}
			net, binary := naiveStaged(diff, "DEBUG")
			seen := map[string]int{}
			for _, c := range cs {
				seen[c.Path]++
			}
			for _, c := range cs {
				if seen[c.Path] > 1 {
					continue // git names a path once; which record a patch is of then has no one answer
				}
				if got := c.added["rule:debug"]; got != max(net[c.Path], 0) {
					t.Fatalf("%q adds %d, want %d, in %q", c.Path, got, net[c.Path], diff)
				}
				if binary[c.Path] && c.Op != Deleted && !c.unread {
					t.Fatalf("%q was not shown and counts as read in %q", c.Path, diff)
				}
			}
		}
	})
}
