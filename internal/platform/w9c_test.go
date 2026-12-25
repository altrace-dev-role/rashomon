package platform

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestW9C_M2_AFileLinkedIntoTwoPackagesIsVouchedForBoth (Wave IX M2): a Go
// file linked into a second package is compiled into both, and pgraph lists
// it, resolved, under each. The digests named one path twice, so they were
// refused whole and every package of the repository read stale after every
// sync. Both packages are known while the shared file reads as listed, and
// both are stale once it does not. Break: refuse a path named twice, or keep
// it for one package alone.
func TestW9C_M2_AFileLinkedIntoTwoPackagesIsVouchedForBoth(t *testing.T) {
	root, lp := synced(t)
	put(t, digestsPath(root), append(fixtureDigests(t), pkgB+"\ta/a.go\t"+sumOf("package a\n")+"\n"...))
	vouchFor(t, root, lp)
	read := func() string {
		return factsOf(Read(RunView{Root: root, WrittenPaths: []string{"a/a.go", "b/b.go"}, LogPath: lp}))
	}
	if got, want := read(), pkgA+"=known "+pkgB+"=known"; got != want {
		t.Errorf("a file two packages share: %s, want %s", got, want)
	}
	put(t, filepath.Join(root, "a", "a.go"), []byte("package a\n\nvar X int\n"))
	if got, want := read(), pkgA+"=stale "+pkgB+"=stale"; got != want {
		t.Errorf("the shared file changed: %s, want %s", got, want)
	}
}

// TestW9C_M2_APackagesOwnDirectoryComesFirst: the first path the digests give
// a package names its directory to a reader, so a linked file, listed where
// it resolves and so perhaps first in path order, must not. Break: leave path
// order, and example.com/m/b is shown to be in a.
func TestW9C_M2_APackagesOwnDirectoryComesFirst(t *testing.T) {
	for _, c := range []struct {
		name, pkg string
		in, want  []string
	}{
		{"one directory", "m/a", []string{"a/x.go", "a/y.go"}, []string{"a/x.go", "a/y.go"}},
		{"a linked file sorts first", "m/b", []string{"a/x.go", "b/y.go", "b/z.go"}, []string{"b/y.go", "b/z.go", "a/x.go"}},
		{"the longest ending", "m/x/b", []string{"b/x.go", "x/b/y.go"}, []string{"x/b/y.go", "b/x.go"}},
		{"the root's own package", "m", []string{"a/x.go", "main.go"}, []string{"main.go", "a/x.go"}},
		{"no directory fits", "m/q", []string{"a/x.go", "b/y.go"}, []string{"a/x.go", "b/y.go"}},
	} {
		got := slices.Clone(c.in)
		ownFirst(c.pkg, got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: ownFirst(%s, %q) = %q, want %q", c.name, c.pkg, c.in, got, c.want)
		}
	}
}

// endless makes the file at p so long that no deadline here sees it hashed,
// with no byte of it on the disk.
func endless(t *testing.T, p string) {
	t.Helper()
	if err := os.Truncate(p, 1<<38); err != nil {
		t.Skipf("no sparse file can be made here: %v", err)
	}
}

// TestW9C_L3_HashingEndsAtTheDeadline (Wave IX L3): the digests list files of
// any size and up to maxHashed of them, and the hashing looked at no deadline,
// so a Stop or a prompt's hook ran on past its own bound. Read says the log
// timed out, never that the package is stale; Callers returns the deadline's
// error; Symbols and Figures give nothing. Each control, the same tree before
// the file grew, answers. Break: drop the deadline from hashFile's read, and
// each runs for minutes; report a cut hash as stale, and Read names a package
// changed that nobody changed.
func TestW9C_L3_HashingEndsAtTheDeadline(t *testing.T) {
	const bound = 300 * time.Millisecond
	inTime := func(t *testing.T, what string, f func()) {
		t.Helper()
		start := time.Now()
		f()
		if took := time.Since(start); took > 20*bound {
			t.Errorf("%s took %v under a %v deadline", what, took, bound)
		}
	}
	t.Run("one file", func(t *testing.T) {
		root, _ := synced(t)
		dg := &digests{files: map[string]string{"a/a.go": sumOf("package a\n")}, byPkg: map[string][]string{pkgA: {"a/a.go"}}}
		hashed := 0
		if !fresh(root, dg, pkgA, nil, &hashed) || dg.timedOut() {
			t.Fatal("premise: the file is not fresh with no deadline")
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		dg.within(ctx)
		if fresh(root, dg, pkgA, nil, &hashed) || !dg.timedOut() {
			t.Errorf("under an ended deadline: timed out %v, want not fresh and timed out", dg.timedOut())
		}
	})
	t.Run("Read", func(t *testing.T) {
		root, lp := synced(t)
		run := RunView{Root: root, WrittenPaths: []string{"b/b.go"}, LogPath: lp, Deadline: 10 * time.Second}
		if r := Read(run); r.Log != verify.LogRead {
			t.Fatalf("premise: the log reads %v", r.Log)
		}
		endless(t, filepath.Join(root, "b", "b.go"))
		run.Deadline = bound
		inTime(t, "Read", func() {
			if r := Read(run); r.Log != verify.LogTimedOut || len(r.Families) != 0 {
				t.Errorf("Read = %v with %d families, want timed out with none", r.Log, len(r.Families))
			}
		})
	})
	t.Run("Callers", func(t *testing.T) {
		root := ai1Synced(t)
		site, ok := Locate(root, filepath.Join(root, "a", "a.go"))
		if got, err := Callers(site, 10*time.Second); !ok || err != nil || len(got) != 2 {
			t.Fatalf("premise: Callers = %+v, %v", got, err)
		}
		endless(t, filepath.Join(root, "b", "b.go"))
		inTime(t, "Callers", func() {
			if got, err := Callers(site, bound); got != nil || !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Callers = %+v, %v; want none and the deadline's error", got, err)
			}
		})
	})
	t.Run("Symbols and Figures", func(t *testing.T) {
		root := symSynced(t, true)
		names := []string{"F"}
		if len(Symbols(context.Background(), root, names)) != 1 || len(Figures(context.Background(), root, names, Bound{})) != 1 {
			t.Fatal("premise: F is not read")
		}
		endless(t, filepath.Join(root, "c", "c.go"))
		inTime(t, "Symbols", func() {
			ctx, cancel := context.WithTimeout(context.Background(), bound)
			defer cancel()
			if got := Symbols(ctx, root, names); got != nil {
				t.Errorf("Symbols = %+v, want none", got)
			}
		})
		inTime(t, "Figures", func() {
			ctx, cancel := context.WithTimeout(context.Background(), bound)
			defer cancel()
			if got := Figures(ctx, root, names, Bound{}); got != nil {
				t.Errorf("Figures = %+v, want none", got)
			}
		})
	})
}

// lasting is a context that is done once its Err has been asked for more than
// left times.
type lasting struct {
	context.Context
	left int
}

func (c *lasting) Err() error {
	if c.left--; c.left < 0 {
		return context.DeadlineExceeded
	}
	return nil
}

// TestW9C_L3_TheLookForCgoEndsAtTheDeadline: a package's files are read for an
// import of "C", up to maxDirEntries of them and maxSourceBytes of each, and no
// deadline was looked at between two. One cut short answers with the
// deadline's error and never with the files it had found, or none; and Read
// says the log timed out, though a file it did read imports "C". Break: leave
// the context out of the loop, and Read calls the package a boundary one after
// reading every file.
func TestW9C_L3_TheLookForCgoEndsAtTheDeadline(t *testing.T) {
	root, lp := synced(t)
	const imports = "package a\n\nimport \"C\"\n"
	for _, name := range []string{"c1.go", "c2.go"} {
		put(t, filepath.Join(root, "a", name), []byte(imports))
	}
	for left, want := range map[int]int{0: 0, 1: 0, 2: 0, 3: 2} { // a.go and the two
		kind, files, err := packageBoundary(&lasting{context.Background(), left}, root, "a", nil)
		if len(files) != want || (err == nil) != (want > 0) || (kind == BoundaryCgo) != (want > 0) {
			t.Errorf("a context done after %d files: %q, %q, %v; want %d files", left, kind, files, err, want)
		}
	}
	run := RunView{Root: root, WrittenPaths: []string{"a/a.go"}, LogPath: lp, Deadline: 10 * time.Second}
	if r := Read(run); len(r.Families) != 1 || r.Families[0].Facts != verify.FactsBoundary {
		t.Fatalf("premise: Read = %+v, want a boundary package", r)
	}
	// Files as long as one may be, none of them on the disk: seconds to read.
	for i := range 400 {
		p := filepath.Join(root, "a", "pad"+strconv.Itoa(i)+".go")
		put(t, p, nil)
		if err := os.Truncate(p, maxSourceBytes); err != nil {
			t.Skipf("no sparse file can be made here: %v", err)
		}
	}
	run.Deadline = 200 * time.Millisecond
	if r := Read(run); r.Log != verify.LogTimedOut || len(r.Families) != 0 {
		t.Errorf("Read = %v with %d families, want timed out with none", r.Log, len(r.Families))
	}
}

// TestW9C_L11_NoLogIsOpenedThatNothingVouchesFor: the log behind a walk file
// that is refused was read to its end, 64 MiB of it, before the read said so,
// and a log that was not there read as no graph at all. Break: look at the
// walk file's error after the log.
func TestW9C_L11_NoLogIsOpenedThatNothingVouchesFor(t *testing.T) {
	root := symSynced(t, true)
	at := filepath.Join(root, stateDir)
	out := filepath.Join(t.TempDir(), "state")
	if err := os.Rename(at, out); err != nil {
		t.Fatal(err)
	}
	linkAt(t, out, at)
	if err := os.Remove(filepath.Join(out, logFile)); err != nil {
		t.Fatal(err)
	}
	if r := Read(RunView{Root: root, WrittenPaths: []string{"a/a.go"}, LogPath: LogPath(root)}); r.Log != verify.LogUnreadable || len(r.Families) != 0 {
		t.Errorf("Read = %v with %d families, want unreadable with none", r.Log, len(r.Families))
	}
}

// TestW9C_L9_OnlyALocalPathIsUnderTheRoot (Wave IX L9): a written path is
// taken under the root by filepath.IsLocal, which also refuses what Windows
// reads as another place though it is not absolute (C:foo, \foo, NUL). Break:
// test for ".." alone, and C:foo is joined under the root on Windows.
func TestW9C_L9_OnlyALocalPathIsUnderTheRoot(t *testing.T) {
	root := t.TempDir()
	for file, want := range map[string]string{
		"a/a.go":                          "a/a.go",
		"a/../b/b.go":                     "b/b.go",
		"..a/a.go":                        "..a/a.go",
		filepath.Join(root, "a", "a.go"):  "a/a.go",
		"../a.go":                         "",
		"a/../../a.go":                    "",
		filepath.Join(root, "..", "a.go"): "",
	} {
		got, ok := relUnder(root, filepath.FromSlash(file))
		if ok != (want != "") || ok && got != want {
			t.Errorf("relUnder(%q) = %q, %v; want %q", file, got, ok, want)
		}
	}
	for _, file := range []string{`C:foo.go`, `\foo.go`, `NUL`} {
		if filepath.IsLocal(file) {
			continue // a plain name on this system
		}
		if got, ok := relUnder(root, file); ok {
			t.Errorf("relUnder(%q) = %q, true; want it refused", file, got)
		}
	}
}

// TestW9C_L16_AModuleLineIsLookedForInABoundedRead (Wave IX L16): go.mod is
// scanned for its module line, and a file of short lines with none was read
// to its end, whatever its size. The line is found within maxSourceBytes and
// not past it, and a line the bound cuts names no module. Break: drop the
// limit, or take the last, cut, line.
func TestW9C_L16_AModuleLineIsLookedForInABoundedRead(t *testing.T) {
	const line = "module example.com/m\n"
	pad := func(n int) string { return strings.Repeat("//\n", n/3) + strings.Repeat("\n", n%3) }
	for _, c := range []struct {
		name, text string
		want       bool
	}{
		{"a small file", line, true},
		{"within the bound", pad(maxSourceBytes-100) + line, true},
		{"past the bound", pad(maxSourceBytes) + line, false},
		{"cut by the bound", pad(maxSourceBytes-len(line)+2) + line, false},
	} {
		p := filepath.Join(t.TempDir(), "go.mod")
		put(t, p, []byte(c.text))
		if got := readModule(p); (got.path == "example.com/m") != c.want || !c.want && got.path != "" {
			t.Errorf("%s: module %q, want it found %v", c.name, got.path, c.want)
		}
	}
}

// TestW9C_L11_TheStateOfAnotherTreeIsNotRead (Wave IX L11): .pgraph is in the
// repository's tree, where a commit can make it a link to another tree's. That
// tree's walk file vouches for its own pair, so its facts were given as this
// repository's. Every read refuses it, with or without a walk file behind the
// link, and says why where it has an error; a link that stays in the root is
// followed as it was. Break: open the walk or the links file by its joined
// path.
func TestW9C_L11_TheStateOfAnotherTreeIsNotRead(t *testing.T) {
	ctx := context.Background()
	// moved is symSynced's tree with its .pgraph at to and a link in its place.
	moved := func(t *testing.T, to string, walk bool) string {
		root := symSynced(t, walk)
		put(t, LinksPath(root), []byte(linksText()))
		at := filepath.Join(root, stateDir)
		if err := os.Rename(at, filepath.Join(root, to)); err != nil {
			t.Fatal(err)
		}
		linkAt(t, to, at)
		return root
	}
	logOf := func(root string) verify.PlatformRead {
		return Read(RunView{Root: root, WrittenPaths: []string{"a/a.go"}, LogPath: LogPath(root)})
	}
	t.Run("a link inside the root", func(t *testing.T) {
		root := moved(t, "state", true)
		if r := logOf(root); r.Log != verify.LogRead {
			t.Errorf("Read = %v, want the log read", r.Log)
		}
		if got := Symbols(ctx, root, []string{"F"}); len(got) != 1 {
			t.Errorf("Symbols = %+v, want F", got)
		}
		if _, err := ReadLinks(root); err != nil {
			t.Errorf("ReadLinks: %v", err)
		}
	})
	for name, walk := range map[string]bool{"a link out of the root": true, "with no walk file behind it": false} {
		t.Run(name, func(t *testing.T) {
			root := moved(t, filepath.Join("..", filepath.Base(t.TempDir())+"-state"), walk)
			if _, err := os.Stat(LogPath(root)); err != nil {
				t.Fatalf("premise: the log is not behind the link: %v", err)
			}
			if r := logOf(root); r.Log != verify.LogUnreadable {
				t.Errorf("Read = %v, want unreadable", r.Log)
			}
			if got := Symbols(ctx, root, []string{"F"}); len(got) != 0 {
				t.Errorf("Symbols = %+v, want none", got)
			}
			if s, ok := Locate(root, filepath.Join(root, "a", "a.go")); ok {
				t.Errorf("Locate = %+v, want none", s)
			}
			if _, err := ReadSnapshot(ctx, root); err == nil {
				t.Error("ReadSnapshot read another tree's snapshot")
			}
			if links, err := ReadLinks(root); err == nil || errors.Is(err, fs.ErrNotExist) {
				t.Errorf("ReadLinks = %+v, %v; want an error that is not absence", links, err)
			}
		})
	}
}

// TestW9C_L11_AStateFileOfAnotherTreeIsNotRead (Wave IX L11, Wave XI M8): the
// walk file is the root's own and names the bytes of the log, the digests or
// the symbols truly, but that one is a link to another tree's file. The walk
// was read through the root and the three it names were not, so the link was
// followed. Each reader of the linked file now refuses it; a link that stays in
// the root is followed as it was. Break: open any of the three by its path.
func TestW9C_L11_AStateFileOfAnotherTreeIsNotRead(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{logFile, digestsFile, symbolsFile} {
		for _, out := range []bool{false, true} {
			t.Run(name+map[bool]string{false: " in the root", true: " out of the root"}[out], func(t *testing.T) {
				root := snapSynced(t)
				at := filepath.Join(root, stateDir, name)
				to := filepath.Join(root, "kept")
				if out {
					to = filepath.Join(t.TempDir(), "kept")
				}
				if err := os.Rename(at, to); err != nil {
					t.Fatal(err)
				}
				target, err := filepath.Rel(filepath.Dir(at), to)
				if err != nil {
					t.Fatal(err)
				}
				linkAt(t, target, at)
				if _, err := os.ReadFile(at); err != nil {
					t.Fatalf("premise: the link leads to no file: %v", err)
				}
				pair := !out || name == symbolsFile // Read, Symbols and Callers read no symbols file
				if r := Read(RunView{Root: root, WrittenPaths: []string{"a/a.go"}, LogPath: LogPath(root)}); (r.Log == verify.LogRead) != pair {
					t.Errorf("Read = %v, want the log read %v", r.Log, pair)
				}
				if got := Symbols(ctx, root, []string{"F"}); (len(got) == 1) != pair {
					t.Errorf("Symbols = %+v, want F given %v", got, pair)
				}
				if site, ok := Locate(root, filepath.Join(root, "a", "a.go")); ok {
					if _, err := Callers(site, 10*time.Second); (err == nil) != pair {
						t.Errorf("Callers: %v, want them given %v", err, pair)
					}
				}
				if _, err := ReadSnapshot(ctx, root); (err == nil) != !out {
					t.Errorf("ReadSnapshot: %v, want it read %v", err, !out)
				}
			})
		}
	}
}

// TestW9C_M15_ALinksFileIsSplitOneLineAtATime (Wave IX M15): the links file
// was split at every newline and each line at every tab before either was
// counted, so a file at its cap of nothing but separators made a slice of
// millions of strings on a prompt's read. Each is refused at its first bad
// line, for a few times the file's own size. Break: split before the count.
func TestW9C_M15_ALinksFileIsSplitOneLineAtATime(t *testing.T) {
	root := t.TempDir()
	const size = 4 << 20
	for name, body := range map[string]string{
		"newlines":          strings.Repeat("\n", size),
		"tabs":              strings.Repeat("\t", size) + "\n",
		"an over-long line": "c1\tc2\tfunc:a.F\t" + strings.Repeat("x", maxLinkLine) + "\n",
	} {
		put(t, LinksPath(root), []byte(LinksHeader+"\n"+body))
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		links, err := ReadLinks(root)
		runtime.ReadMemStats(&after)
		if links != nil || err == nil || !strings.Contains(err.Error(), "links line 2 ") {
			t.Errorf("%s: %d links, %v; want refused at line 2", name, len(links), err)
		}
		// A split is one string header, 16 bytes, for each separator.
		if got := after.TotalAlloc - before.TotalAlloc; got > 6*size {
			t.Errorf("%s: %d bytes allocated for a %d-byte file", name, got, size)
		}
	}
}
