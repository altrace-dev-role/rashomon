package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/graph/index"
	"github.com/altrace-ai/rashomon/internal/platform"
)

// notSyncedGoTree is a Go module no pgraph has synced: no .pgraph folder.
var notSyncedGoTree = map[string]string{
	"go.mod": "module example.com/gorepo\n\ngo 1.22\n",
	"a/a.go": "package a\n\nfunc One() int { return 1 }\n",
}

// shapesFixture is the Go module the Go producer's own tests index: two
// packages under a real pgraph sync, its .pgraph folder written by pgraph.
var shapesFixture = filepath.Join("..", "..", "internal", "graph", "lang", "gopg", "testdata", "shapes")

// shapesCopy puts the fixture's files in dir, made if need be and holding no
// file of the same name; with synced false it puts none of the .pgraph
// folder, so the module is one no pgraph has synced. Nothing is edited: the
// sync vouches for the Go files by their bytes.
func shapesCopy(t *testing.T, dir string, synced bool) {
	t.Helper()
	if err := os.CopyFS(dir, os.DirFS(shapesFixture)); err != nil {
		t.Fatal(err)
	}
	if !synced {
		if err := os.RemoveAll(filepath.Join(dir, ".pgraph")); err != nil {
			t.Fatal(err)
		}
	}
}

// shapesSync puts the fixture's .pgraph folder in dir: the sync arriving.
func shapesSync(t *testing.T, dir string) {
	t.Helper()
	if err := os.CopyFS(filepath.Join(dir, ".pgraph"), os.DirFS(filepath.Join(shapesFixture, ".pgraph"))); err != nil {
		t.Fatal(err)
	}
}

// notSyncedExe makes the running binary live in a new directory of its own,
// with a pgraph file beside it or none, and is the binary's path and where
// that file is or would be.
func notSyncedExe(t *testing.T, withPgraph bool) (exe, pg string) {
	t.Helper()
	dir := t.TempDir()
	exe = filepath.Join(dir, "rashomon")
	pg = filepath.Join(dir, pgraphName())
	if withPgraph {
		if err := os.WriteFile(pg, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	was := executablePath
	executablePath = func() (string, error) { return exe, nil }
	t.Cleanup(func() { executablePath = was })
	return exe, pg
}

// notSyncedNone fails the test when root holds a .rashomon folder, as a
// failed first run must leave none where there was none.
func notSyncedNone(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(root, ".rashomon")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s holds a .rashomon folder (%v); a run that built no index leaves none", root, err)
	}
}

// notSyncedBlock makes the index's path a folder with a file in it, so that
// graph.SaveFile, which replaces a file there, is refused after the build has
// gone through, and is that folder's path. graph.FindIndex counts any path
// there as an index, so a test that blocks the save runs graphIndex, not
// syncRoot.
func notSyncedBlock(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(graph.GraphFile))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "inside"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestSETUP1_W1_AGoTreeWithNoSyncLeavesNothingAndNamesTheLinesToType: in a
// Go module that pgraph has not synced, graph index fails, the error is the
// missing sync (errors.Is), and the tree holds what it held: no .rashomon
// folder, so no ignore file and no configuration, and no line says a file was
// written or is to be committed. The error says why in plain words and gives
// the lines to type, as typed: the install line where no pgraph sits beside
// the binary or on PATH, the sync of this root, and this same graph index
// again. Break: write the configuration before the build, or print the
// build's own words.
func TestSETUP1_W1_AGoTreeWithNoSyncLeavesNothingAndNamesTheLinesToType(t *testing.T) {
	notSyncedExe(t, false)
	t.Setenv("PATH", "")
	dir := setupTree(t, notSyncedGoTree)
	was := setupList(t, dir)
	out, err := setupRun(dir)
	if !errors.Is(err, platform.ErrNotSynced) {
		t.Fatalf("graph index = %T, %v; want a build that fails for want of a pgraph sync\n%s", err, err, out)
	}
	for _, no := range []string{"wrote ", "commit it"} {
		if strings.Contains(out, no) {
			t.Errorf("graph index printed:\n%s\nwant no %q: nothing was written", out, no)
		}
	}
	if now := setupList(t, dir); !slices.Equal(now, was) {
		t.Errorf("the tree lists %v after the run; want %v", now, was)
	}
	notSyncedNone(t, dir)
	words := err.Error()
	for _, want := range []string{platform.PgraphInstall + "\n", "pgraph sync " + pathWord(dir) + "\n", typedName(os.Args[0]) + " graph index " + pathWord(dir), typedName(os.Args[0]) + " graph index --source " + pathWord(dir)} {
		if !strings.Contains(words, want) {
			t.Errorf("the error reads:\n%s\nwant the line %q", words, want)
		}
	}
	for _, no := range []string{"gopg", "platform:"} {
		if strings.Contains(words, no) {
			t.Errorf("the error reads:\n%s\nwant plain words, not the build's own (%q)", words, no)
		}
	}
}

// TestSETUP1_W2_TheSyncHookOnAGoTreeWithNoSyncWritesAndRecordsNothing: the
// plugin's step at a git root of a Go module with no pgraph sync, run twice,
// ends each time with the missing sync and with nothing written: no
// .rashomon folder and no first-run record, which is made only for a
// configuration the run finds. The hook swallows the error and never prints
// it, so the words are never made: nothing looks up the running binary.
func TestSETUP1_W2_TheSyncHookOnAGoTreeWithNoSyncWritesAndRecordsNothing(t *testing.T) {
	was := executablePath
	executablePath = func() (string, error) {
		t.Error("the hook's step looked up the running binary; its error is never printed")
		return "", errors.New("unused")
	}
	t.Cleanup(func() { executablePath = was })
	root := setupTree(t, notSyncedGoTree, map[string]string{".git/HEAD": firstRunHeadA})
	rec := graph.FirstRunRecord(t.TempDir(), root)
	if err := os.MkdirAll(filepath.Dir(rec), 0o700); err != nil {
		t.Fatal(err)
	}
	before := setupList(t, root)
	for run := 1; run <= 2; run++ {
		if err := syncRoot(root, rec); !errors.Is(err, platform.ErrNotSynced) {
			t.Fatalf("run %d: syncRoot = %T; want a build that fails for want of a pgraph sync", run, err)
		}
		if now := setupList(t, root); !slices.Equal(now, before) {
			t.Errorf("run %d: the tree lists %v; want %v", run, now, before)
		}
		notSyncedNone(t, root)
		firstRunHas(t, rec, "")
	}
}

// TestSETUP1_W4_AnyOtherFailedBuildLeavesNothingToo: a build that fails for
// another reason, here a knowledge row no reader can parse, is that error as
// it is, not the sync's words, and leaves nothing new behind either: the
// rule is for every failure of the build. The .rashomon folder holds the row
// file and nothing else: no ignore file, no configuration, no index.
func TestSETUP1_W4_AnyOtherFailedBuildLeavesNothingToo(t *testing.T) {
	dir := setupTree(t, setupApp, map[string]string{".rashomon/knowledge/bad.json": "{"})
	before := setupList(t, filepath.Join(dir, ".rashomon"))
	out, err := setupRun(dir)
	var ns *notSyncedError
	if err == nil || errors.As(err, &ns) || !strings.Contains(err.Error(), "bad.json") {
		t.Fatalf("graph index = %T, %v; want the build's own error, naming the row file", err, err)
	}
	if strings.Contains(out, "wrote ") || strings.Contains(out, "commit it") {
		t.Errorf("graph index printed:\n%s\nwant no line about a write", out)
	}
	if now := setupList(t, filepath.Join(dir, ".rashomon")); !slices.Equal(now, before) {
		t.Errorf(".rashomon lists %v after the run; want %v", now, before)
	}
}

// TestSETUP1_W5_ARacingConfigThatDiffersIsReadAndTheIndexIsBuiltUnderIt: a
// writer puts a configuration at the name between the build and the write,
// one that names fewer packages than the run inferred. It is read and never
// overwritten (bytes, inode and time), no line says a file was written, and
// the index is the one the racer's file describes, two files and not the four
// the inferred configuration would give: the index was built again under what
// was read, so the index and the file beside it are one. Break: save the
// index built under the inferred configuration.
func TestSETUP1_W5_ARacingConfigThatDiffersIsReadAndTheIndexIsBuiltUnderIt(t *testing.T) {
	dir := setupTree(t, setupApp, map[string]string{
		"src/other/__init__.py": "",
		"src/other/m.py":        "def other():\n    return 1\n",
	})
	var fi os.FileInfo
	was := beforeSetupWrite
	beforeSetupWrite = func(root string) {
		p := setupPath(root)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(setupConfig), 0o644); err != nil {
			t.Fatal(err)
		}
		var err error
		if fi, err = os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { beforeSetupWrite = was })
	out, err := setupRun(dir)
	if err != nil || fi == nil {
		t.Fatalf("graph index = %v (racer ran: %v), printed:\n%s", err, fi != nil, out)
	}
	for _, want := range []string{"inferred unit src/app (py)", "inferred unit src/other (py)", "not written: " + index.ConfigFile, "indexed 2 file(s)"} {
		if strings.Count(out, want) != 1 {
			t.Errorf("graph index printed:\n%s\nwant once: %s", out, want)
		}
	}
	if strings.Contains(out, "wrote ") {
		t.Errorf("graph index printed:\n%s\nwant no line about a write", out)
	}
	setupSame(t, setupPath(dir), []byte(setupConfig), fi)
	st, h, err := graph.LoadFile(dir)
	if err != nil {
		t.Fatalf("no index after the run: %v", err)
	}
	rev := graph.RevCommit(h.Rev.Commit)
	if _, ok := st.Node("file:src/app/core.py", rev); !ok {
		t.Errorf("the index lacks src/app/core.py, which the racer's file names")
	}
	if _, ok := st.Node("file:src/other/m.py", rev); ok {
		t.Errorf("the index holds src/other/m.py, which only the inferred configuration names")
	}
}

// TestSETUP1_W6_AnIndexThatCannotBeSavedTakesBackTheConfigurationThisRunWrote:
// the index is built, the configuration is written before it (an index with
// no configuration beside it is the off switch), and the save is then
// refused because a folder stands at the index's name. The configuration
// this run wrote is removed again, and the error says so in the same words
// as the cause; .rashomon/.gitignore stays and the folder is as it was. The
// run after the folder is gone is a first run again: it writes the file and
// indexes. Break: leave the configuration, or remove it on any error.
func TestSETUP1_W6_AnIndexThatCannotBeSavedTakesBackTheConfigurationThisRunWrote(t *testing.T) {
	dir := setupTree(t, setupApp)
	blocked := notSyncedBlock(t, dir)
	out, err := setupRun(dir)
	if err == nil || !strings.Contains(err.Error(), index.ConfigFile+", written by this run, was removed again") {
		t.Fatalf("graph index = %v, printed:\n%s\nwant the save refused and the file taken back", err, out)
	}
	if !strings.Contains(out, "wrote "+index.ConfigFile) {
		t.Errorf("graph index printed:\n%s\nwant the line that it wrote the file, which was true when printed", out)
	}
	firstRunHas(t, setupPath(dir), "")
	if _, err := os.Lstat(filepath.Join(dir, ".rashomon", ".gitignore")); err != nil {
		t.Errorf(".rashomon/.gitignore is gone (%v); it stays", err)
	}
	if b, err := os.ReadFile(filepath.Join(blocked, "inside")); err != nil || string(b) != "x" {
		t.Errorf("the folder at the index's name holds %q, %v; want it as it was", b, err)
	}
	if err := os.RemoveAll(blocked); err != nil {
		t.Fatal(err)
	}
	out, err = setupRun(dir)
	if err != nil || !strings.Contains(out, "wrote "+index.ConfigFile) || !strings.Contains(out, "indexed 2 file(s)") {
		t.Fatalf("the run after: %v, printed:\n%s\nwant the file written and indexed", err, out)
	}
	if _, err := os.Lstat(setupPath(dir)); err != nil {
		t.Errorf("the run after wrote no configuration: %v", err)
	}
}

// TestSETUP1_W7_APersonsConfigurationIsNeverTakenBack: the same refused save
// with a configuration that was there before the run. The run fails with the
// save's own error and no words about removing anything, and the file keeps
// its bytes, mode, inode and time.
func TestSETUP1_W7_APersonsConfigurationIsNeverTakenBack(t *testing.T) {
	dir := setupTree(t, setupApp, map[string]string{index.ConfigFile: setupConfig})
	fi, err := os.Stat(setupPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	notSyncedBlock(t, dir)
	out, err := setupRun(dir)
	if err == nil || strings.Contains(err.Error(), "removed") || setupWrote(out) {
		t.Fatalf("graph index = %v, printed:\n%s\nwant the save's own error and no line about a write", err, out)
	}
	setupSame(t, setupPath(dir), []byte(setupConfig), fi)
}

// TestSETUP1_W8_UnwriteRemovesOnlyAFileHoldingTheBytesThisRunWrote: the
// removal is for a regular file whose bytes are the ones written. A file
// that holds other bytes, of the same size or another, or a folder at the
// name, is left as it is and the error says so; no file there is the cause as
// it was; and every result still matches the cause (errors.Is).
func TestSETUP1_W8_UnwriteRemovesOnlyAFileHoldingTheBytesThisRunWrote(t *testing.T) {
	cause := errors.New("the save was refused")
	want := []byte(setupConfig)
	for _, c := range []struct {
		name, say string
		put       func(t *testing.T, p string)
		kept      bool
	}{
		{"its own bytes", "was removed again", func(t *testing.T, p string) { writeFileAt(t, p, setupConfig) }, false},
		{"other bytes of the same size", "changed after this run wrote it", func(t *testing.T, p string) {
			writeFileAt(t, p, strings.Repeat("x", len(setupConfig)))
		}, true},
		{"other bytes of another size", "changed after this run wrote it", func(t *testing.T, p string) { writeFileAt(t, p, "{}\n") }, true},
		{"a folder", "changed after this run wrote it", func(t *testing.T, p string) {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"nothing", "", func(*testing.T, string) {}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			p := setupPath(dir)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			c.put(t, p)
			err := graphUnwrite(dir, want, cause)
			if !errors.Is(err, cause) {
				t.Fatalf("graphUnwrite = %v; want the cause, wrapped or not", err)
			}
			if c.say == "" && err != cause {
				t.Errorf("graphUnwrite = %v with no file there; want the cause as it was", err)
			}
			if c.say != "" && !strings.Contains(err.Error(), c.say) {
				t.Errorf("graphUnwrite = %v; want it to say %q", err, c.say)
			}
			_, serr := os.Lstat(p)
			if kept := serr == nil; kept != c.kept {
				t.Errorf("the file is there: %v; want %v", kept, c.kept)
			}
		})
	}
}

// writeFileAt writes text at p, whose folder is there.
func writeFileAt(t *testing.T, p, text string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSETUP1_NS1_TheWordsAreTheSyncAndTheIndexLineAsTyped: with pgraph beside
// the binary, the lines are that file's full path with the root, then the
// same graph index as the binary was started by; with none beside it, the
// install line, then pgraph by its bare name, then the same graph index. A
// path with a space is one shell word; one with a newline is Go-quoted and
// writes no line of its own.
func TestSETUP1_NS1_TheWordsAreTheSyncAndTheIndexLineAsTyped(t *testing.T) {
	const why = "Go code is read through pgraph, and pgraph has not synced this repository, so no index was built.\n"
	for _, c := range []struct{ name, root, started, beside, want string }{
		{"pgraph beside", "/work/repo", "/home/me/.local/bin/rashomon", "/home/me/.local/bin/pgraph",
			why + "Type these two lines, in this order:\n  /home/me/.local/bin/pgraph sync /work/repo\n  /home/me/.local/bin/rashomon graph index /work/repo"},
		{"none beside", "/work/repo", "rashomon", "",
			why + "pgraph is not beside rashomon. Type these three lines, in this order:\n  " + platform.PgraphInstall + "\n  pgraph sync /work/repo\n  rashomon graph index /work/repo"},
		{"a space", "/work/my repo", "rashomon", "/opt/my tools/pgraph",
			why + "Type these two lines, in this order:\n  '/opt/my tools/pgraph' sync '/work/my repo'\n  rashomon graph index '/work/my repo'"},
		{"a newline", "/work/a\nb", "rashomon", "",
			why + "pgraph is not beside rashomon. Type these three lines, in this order:\n  " + platform.PgraphInstall + "\n  pgraph sync \"/work/a\\nb\"\n  rashomon graph index \"/work/a\\nb\""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := notSyncedWords(c.root, c.started, c.beside); got != c.want {
				t.Errorf("the words are:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
}

// TestSETUP1_NS2_PgraphBesideIsAFileNextToTheBinary: the path is the pgraph
// file in the binary's own directory when that is a file, and none when it is
// absent, a directory, or the binary's place cannot be read.
func TestSETUP1_NS2_PgraphBesideIsAFileNextToTheBinary(t *testing.T) {
	_, pg := notSyncedExe(t, true)
	if got := pgraphBeside(); got != pg {
		t.Errorf("pgraphBeside = %q; want %q", got, pg)
	}
	if err := os.Remove(pg); err != nil {
		t.Fatal(err)
	}
	if got := pgraphBeside(); got != "" {
		t.Errorf("pgraphBeside = %q with none there; want none", got)
	}
	if err := os.Mkdir(pg, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := pgraphBeside(); got != "" {
		t.Errorf("pgraphBeside = %q with a directory there; want none", got)
	}
	executablePath = func() (string, error) { return "", errors.New("no place") }
	if got := pgraphBeside(); got != "" {
		t.Errorf("pgraphBeside = %q with the binary's place unread; want none", got)
	}
}

// TestSETUP1_NS4_PgraphOnPathGivesTwoLines: with no pgraph beside the binary
// and one on PATH, the error gives two lines, the sync by the bare name the
// shell finds it by and the same graph index again, and no install line. The
// one beside the binary is named before it. A file that may not be run, a
// directory of the name and a relative directory of PATH are none. Break: look
// beside the binary alone, and a person who has pgraph is told to install it.
func TestSETUP1_NS4_PgraphOnPathGivesTwoLines(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the mode bits this test sets are not there")
	}
	_, beside := notSyncedExe(t, false)
	at := func(mode os.FileMode) string {
		t.Helper()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, pgraphName()), []byte("x"), mode); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	runs, plain, folder := at(0o755), at(0o644), t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, pgraphName()), 0o755); err != nil {
		t.Fatal(err)
	}
	path := func(dirs ...string) { t.Setenv("PATH", strings.Join(dirs, string(filepath.ListSeparator))) }

	path(t.TempDir(), folder, plain, "", runs)
	if got, want := pgraphOnPath(), filepath.Join(runs, pgraphName()); got != want {
		t.Errorf("pgraphOnPath = %q; want %q", got, want)
	}
	err := &notSyncedError{root: "/work/repo", err: platform.ErrNotSynced}
	want := "Go code is read through pgraph, and pgraph has not synced this repository, so no index was built.\n" +
		"Type these two lines, in this order:\n  pgraph sync /work/repo\n  " + typedName(os.Args[0]) + " graph index /work/repo" +
		"\nOr index it now from its source, with no pgraph and no call proven:\n  " + typedName(os.Args[0]) + " graph index --source /work/repo"
	if got := err.Error(); got != want {
		t.Errorf("the words are:\n%s\nwant:\n%s", got, want)
	}

	path(folder, plain)
	if got := pgraphFound(); got != "" {
		t.Errorf("pgraphFound = %q with nothing on PATH that runs; want none", got)
	}
	t.Chdir(filepath.Dir(runs))
	path(filepath.Base(runs))
	if got := pgraphOnPath(); got != "" {
		t.Errorf("pgraphOnPath = %q in a relative directory of PATH; want none", got)
	}

	path(runs)
	if err := os.WriteFile(beside, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := pgraphFound(); got != beside {
		t.Errorf("pgraphFound = %q; want the one beside the binary, %q", got, beside)
	}
}

// TestSETUP1_NS3_TheInstallLineIsTheOneTheDocsCarry: the line printed to
// install pgraph is the line install.sh and docs/REFERENCE.md carry, so a
// change to either is a change to all.
func TestSETUP1_NS3_TheInstallLineIsTheOneTheDocsCarry(t *testing.T) {
	for _, f := range []string{"install.sh", "docs/REFERENCE.md"} {
		b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), platform.PgraphInstall) {
			t.Errorf("%s does not carry %q", f, platform.PgraphInstall)
		}
	}
}
