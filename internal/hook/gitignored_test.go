package hook

import (
	"crypto/sha1"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/gitignore"
)

// ignEntry is one entry of an index ignIndex writes: its name and its stage
// bits (0x1000, 0x2000 or 0x3000 for merge stages 1 to 3, 0 for stage 0).
type ignEntry struct {
	name  string
	stage uint16
}

// ignIndex is a version 2 index of SHA-1 object names holding entries in the
// order given, which a caller keeps in git's order (by name, then by stage):
// per entry 40 bytes of stat data with mode 100644 at offset 24, a zero
// object name, the flags (stage bits and name length), the name, and 1 to 8
// NULs to a multiple of 8 bytes; then the SHA-1 of all of it.
func ignIndex(entries ...ignEntry) []byte {
	out := []byte("DIRC")
	out = binary.BigEndian.AppendUint32(out, 2)
	out = binary.BigEndian.AppendUint32(out, uint32(len(entries)))
	for _, ent := range entries {
		start := len(out)
		stat := make([]byte, 40)
		binary.BigEndian.PutUint32(stat[24:28], 0o100644)
		out = append(out, stat...)
		out = append(out, make([]byte, sha1.Size)...)
		flags := ent.stage | uint16(len(ent.name))
		out = binary.BigEndian.AppendUint16(out, flags)
		out = append(out, ent.name...)
		size := len(out) - start
		rem := size % 8
		pad := 8 - rem
		out = append(out, make([]byte, pad)...)
	}
	sum := sha1.Sum(out)
	return append(out, sum[:]...)
}

// ignNow is the clock of every decision here, and ignBy a deadline a minute
// past it.
func ignNow() time.Time { return time.Unix(1_700_000_000, 0) }

var ignBy = ignNow().Add(time.Minute)

// ignClearEnv unsets, for the test, every git variable gitIgnored asks
// about, so a run under a git hook decides as any other.
func ignClearEnv(t *testing.T) {
	t.Helper()
	for _, name := range gitEnvNames {
		if _, present := os.LookupEnv(name); present {
			t.Setenv(name, "")
			if err := os.Unsetenv(name); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// ignWrite writes body to rel under root, making its folders.
func ignWrite(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ignLink makes a link at at to target, and skips the test where no link
// can be made.
func ignLink(t *testing.T, target, at string) {
	t.Helper()
	if err := os.Symlink(target, at); err != nil {
		t.Skipf("no link: %v", err)
	}
}

// ignTree is a new folder holding files, path to content, with the git
// variables cleared (ignClearEnv).
func ignTree(t *testing.T, files map[string]string) string {
	t.Helper()
	ignClearEnv(t)
	root := t.TempDir()
	for rel, body := range files {
		ignWrite(t, root, rel, body)
	}
	return root
}

// ignRepo is a work tree whose git folder holds a HEAD naming a branch, with
// files written after it (so a row may replace HEAD) and index, where not
// nil, as the git folder's index.
func ignRepo(t *testing.T, files map[string]string, index []byte) string {
	t.Helper()
	root := ignTree(t, map[string]string{".git/HEAD": "ref: refs/heads/main\n"})
	for rel, body := range files {
		ignWrite(t, root, rel, body)
	}
	if index != nil {
		ignWrite(t, root, ".git/index", string(index))
	}
	return root
}

// ignWantNil fails the test unless gitIgnored sets nothing aside in dir.
func ignWantNil(t *testing.T, dir string, rels []string) {
	t.Helper()
	if got := gitIgnored(dir, rels, ignBy, ignNow); got != nil {
		t.Errorf("%v, want nil", got)
	}
}

// ignRow is one work tree for gitIgnored: its files, path to content, beside
// a HEAD naming a branch; its index, nil for none; the paths asked; and the
// answer.
type ignRow struct {
	name  string
	files map[string]string
	index []byte
	rels  []string
	want  []bool
}

// TestGitIgnoredDecides checks the files gitIgnored sets aside: those a rule
// of the work tree's ignore files names, that the index does not hold at
// any stage or in another case, with an ASCII path, under no folder holding
// a .git entry. The first row is the control of every refusal row below.
func TestGitIgnoredDecides(t *testing.T) {
	two := []string{"keep.go", "scratch.go"}
	second := []bool{false, true}
	scratch := map[string]string{".gitignore": "scratch.go\n"}
	every := map[string]string{".gitignore": "*.go\n"}
	pair := map[string]string{".gitignore": "c.go\nd.go\n"}
	head40 := strings.Repeat("ab", 20)
	head64 := strings.Repeat("0f", 32) + "\n"
	staged := ignIndex(ignEntry{"c.go", 0x1000}, ignEntry{"c.go", 0x2000}, ignEntry{"c.go", 0x3000})
	rows := []ignRow{
		{"an ignored file the index does not hold", scratch, ignIndex(ignEntry{"keep.go", 0}), two, second},
		{"an absent index holds nothing", every, nil, []string{"a.go"}, []bool{true}},
		{"a tracked file under an ignored folder", map[string]string{".gitignore": "app/\n"}, ignIndex(ignEntry{"app/keep.go", 0}), []string{"app/keep.go", "app/new.go"}, second},
		{"a path held only in merge stages 1 to 3", pair, staged, []string{"c.go", "d.go"}, second},
		{"a path held only in merge stage 2", pair, ignIndex(ignEntry{"c.go", 0x2000}), []string{"c.go", "d.go"}, second},
		{"a path held in another case", every, ignIndex(ignEntry{"readme.go", 0}), []string{"README.go", "x.go"}, second},
		{"a path outside ASCII", every, nil, []string{"caf\u00e9.go", "x.go"}, second},
		{"under a nested repository", map[string]string{".gitignore": "*.go\n", "sub/.git/HEAD": "ref: refs/heads/main\n"}, nil, []string{"sub/a.go", "sub/deep/b.go", "c.go"}, []bool{false, false, true}},
		{"under a submodule's .git file", map[string]string{".gitignore": "*.go\n", "mod/.git": "gitdir: ../.git/modules/mod\n"}, nil, []string{"mod/a.go", "c.go"}, second},
		{"info/exclude alone", map[string]string{".git/info/exclude": "scratch.go\n"}, nil, two, second},
		{"a folder's .gitignore decides under it only", map[string]string{"app/.gitignore": "*.go\n"}, nil, []string{"app/x.go", "y.go"}, []bool{true, false}},
		{"a negation re-includes", map[string]string{".gitignore": "*.go\n!keep.go\n"}, nil, two, second},
		{"a folder's negation over a parent's rule", map[string]string{".gitignore": "*.go\n", "app/.gitignore": "!keep.go\n"}, nil, []string{"app/keep.go", "app/x.go"}, second},
		{"a HEAD of 40 hex digits", map[string]string{".gitignore": "scratch.go\n", ".git/HEAD": head40}, nil, two, second},
		{"a HEAD of 64 hex digits", map[string]string{".gitignore": "scratch.go\n", ".git/HEAD": head64}, nil, two, second},
	}
	for _, row := range rows {
		dir := ignRepo(t, row.files, row.index)
		if got := gitIgnored(dir, row.rels, ignBy, ignNow); !slices.Equal(got, row.want) {
			t.Errorf("%s: %v, want %v", row.name, got, row.want)
		}
	}
}

// TestGitIgnoredRefuses checks the work trees in which gitIgnored sets
// nothing aside, nil: no rule anywhere, an ignore file its reader refuses
// or over its cap, a HEAD in no form git writes, an index whose checksum
// fails, and no file a rule names. Each would set scratch.go aside without
// the one thing it differs by.
func TestGitIgnoredRefuses(t *testing.T) {
	two := []string{"keep.go", "scratch.go"}
	bigIgnore := "scratch.go\n" + strings.Repeat("#", gitignore.MaxFile)
	upper := strings.ToUpper(strings.Repeat("ab", 20))
	bad := ignIndex(ignEntry{"keep.go", 0})
	last := len(bad) - 1
	bad[last] ^= 0xff
	comments := "# git ls-files --others --exclude-from=.git/info/exclude\n# Lines that start with '#' are comments.\n"
	rows := []ignRow{
		{"no ignore file", nil, nil, two, nil},
		{"an info/exclude of comments only", map[string]string{".git/info/exclude": comments}, nil, two, nil},
		{"an empty .gitignore", map[string]string{".gitignore": ""}, nil, two, nil},
		{"a .gitignore its reader refuses", map[string]string{".gitignore": "scratch.go\r\n"}, nil, two, nil},
		{"an info/exclude its reader refuses", map[string]string{".git/info/exclude": "scratch.go\r\n"}, nil, two, nil},
		{"a refused .gitignore above one path only", map[string]string{".gitignore": "scratch.go\n", "app/.gitignore": "x.go\r\n"}, nil, []string{"app/x.go", "scratch.go"}, nil},
		{"a .gitignore over its cap", map[string]string{".gitignore": bigIgnore}, nil, two, nil},
		{"a HEAD of an empty ref", map[string]string{".gitignore": "scratch.go\n", ".git/HEAD": "ref: \n"}, nil, two, nil},
		{"a HEAD of upper-case hex digits", map[string]string{".gitignore": "scratch.go\n", ".git/HEAD": upper}, nil, two, nil},
		{"an index whose checksum fails", map[string]string{".gitignore": "scratch.go\n"}, bad, two, nil},
		{"no file a rule names", map[string]string{".gitignore": "other.go\n"}, nil, two, nil},
	}
	for _, row := range rows {
		dir := ignRepo(t, row.files, row.index)
		if got := gitIgnored(dir, row.rels, ignBy, ignNow); got != nil {
			t.Errorf("%s: %v, want nil", row.name, got)
		}
	}
}

// TestGitIgnoredRefusesFiles checks the files gitIgnored refuses as they
// stand on disk: no git folder, HEAD absent, an ignore file, info/exclude,
// HEAD or the index that is a link, and an ignore file or the index that is
// a folder.
func TestGitIgnoredRefusesFiles(t *testing.T) {
	two := []string{"keep.go", "scratch.go"}
	rules := map[string]string{".gitignore": "scratch.go\n"}
	t.Run("no git folder", func(t *testing.T) {
		ignWantNil(t, ignTree(t, rules), two)
	})
	t.Run("HEAD absent", func(t *testing.T) {
		dir := ignRepo(t, rules, nil)
		if err := os.Remove(filepath.Join(dir, ".git", "HEAD")); err != nil {
			t.Fatal(err)
		}
		ignWantNil(t, dir, two)
	})
	t.Run("a .gitignore that is a link", func(t *testing.T) {
		dir := ignRepo(t, map[string]string{"rules.txt": "scratch.go\n"}, nil)
		ignLink(t, "rules.txt", filepath.Join(dir, ".gitignore"))
		ignWantNil(t, dir, two)
	})
	t.Run("an info/exclude that is a link", func(t *testing.T) {
		dir := ignRepo(t, map[string]string{".git/info/rules": "scratch.go\n"}, nil)
		ignLink(t, "rules", filepath.Join(dir, ".git", "info", "exclude"))
		ignWantNil(t, dir, two)
	})
	t.Run("a HEAD that is a link", func(t *testing.T) {
		dir := ignRepo(t, rules, nil)
		head := filepath.Join(dir, ".git", "HEAD")
		if err := os.Rename(head, filepath.Join(dir, ".git", "HEAD.real")); err != nil {
			t.Fatal(err)
		}
		ignLink(t, "HEAD.real", head)
		ignWantNil(t, dir, two)
	})
	t.Run("an index that is a link", func(t *testing.T) {
		dir := ignRepo(t, rules, nil)
		ignWrite(t, dir, ".git/index.real", string(ignIndex(ignEntry{"keep.go", 0})))
		ignLink(t, "index.real", filepath.Join(dir, ".git", "index"))
		ignWantNil(t, dir, two)
	})
	t.Run("a .gitignore that is a folder", func(t *testing.T) {
		ignWantNil(t, ignRepo(t, map[string]string{".gitignore/keep": "", ".git/info/exclude": "scratch.go\n"}, nil), two)
	})
	t.Run("an index that is a folder", func(t *testing.T) {
		ignWantNil(t, ignRepo(t, map[string]string{".gitignore": "scratch.go\n", ".git/index/keep": ""}, nil), two)
	})
}

// TestGitIgnoredDeadline checks the decision's own deadline: asked at by it
// sets its file aside, asked a nanosecond past by it sets nothing aside; and
// no path asked sets nothing aside.
func TestGitIgnoredDeadline(t *testing.T) {
	two := []string{"keep.go", "scratch.go"}
	dir := ignRepo(t, map[string]string{".gitignore": "scratch.go\n"}, nil)
	if got := gitIgnored(dir, two, ignNow(), ignNow); !slices.Equal(got, []bool{false, true}) {
		t.Errorf("asked at its deadline: %v, want [false true]", got)
	}
	early := ignNow().Add(-time.Nanosecond)
	if got := gitIgnored(dir, two, early, ignNow); got != nil {
		t.Errorf("asked past its deadline: %v, want nil", got)
	}
	ignWantNil(t, dir, nil)
}

// TestGitIgnoredEnv checks that each git variable gitIgnored asks about sets
// nothing aside where present, even empty, in a work tree where one file is
// set aside without it.
func TestGitIgnoredEnv(t *testing.T) {
	two := []string{"keep.go", "scratch.go"}
	for _, name := range gitEnvNames {
		t.Run(name, func(t *testing.T) {
			dir := ignRepo(t, map[string]string{".gitignore": "scratch.go\n"}, nil)
			if got := gitIgnored(dir, two, ignBy, ignNow); !slices.Equal(got, []bool{false, true}) {
				t.Fatalf("with no git variable: %v, want [false true]", got)
			}
			t.Setenv(name, "")
			ignWantNil(t, dir, two)
		})
	}
}

// TestGitIgnoredWorktree checks a work tree whose .git is a file naming its
// git folder (a linked worktree): HEAD and the index are read from that
// folder, and info/exclude from the common folder its commondir file names,
// never from the git folder itself.
func TestGitIgnoredWorktree(t *testing.T) {
	two := []string{"keep.go", "scratch.go"}
	linked := map[string]string{".git": "gitdir: gits/wt\n", "gits/wt/HEAD": "ref: refs/heads/topic\n", "gits/wt/commondir": "../main\n"}

	common := ignTree(t, linked)
	ignWrite(t, common, "gits/main/info/exclude", "scratch.go\n")
	if got := gitIgnored(common, two, ignBy, ignNow); !slices.Equal(got, []bool{false, true}) {
		t.Errorf("info/exclude in the common folder: %v, want [false true]", got)
	}

	own := ignTree(t, linked)
	ignWrite(t, own, "gits/wt/info/exclude", "scratch.go\n")
	ignWantNil(t, own, two)

	tracked := ignTree(t, linked)
	ignWrite(t, tracked, "gits/main/info/exclude", "*.go\n")
	ignWrite(t, tracked, "gits/wt/index", string(ignIndex(ignEntry{"scratch.go", 0})))
	if got := gitIgnored(tracked, two, ignBy, ignNow); !slices.Equal(got, []bool{true, false}) {
		t.Errorf("the worktree's own index: %v, want [true false]", got)
	}

	headless := ignTree(t, linked)
	if err := os.Remove(filepath.Join(headless, "gits", "wt", "HEAD")); err != nil {
		t.Fatal(err)
	}
	ignWrite(t, headless, "gits/main/HEAD", "ref: refs/heads/main\n")
	ignWrite(t, headless, "gits/main/info/exclude", "scratch.go\n")
	ignWantNil(t, headless, two)
}

// ignClock is a clock that reads first on its first call and then on every
// later one: TreeWalk takes its first reading for the walk's deadline.
func ignClock(first, then time.Time) func() time.Time {
	calls := 0
	return func() time.Time {
		calls++
		if calls == 1 {
			return first
		}
		return then
	}
}

// TestTreeWalkAsideCut checks the decision's cut (asideReserve) inside a
// walk: with a clock that does not move the ignored file is an aside row; a
// clock past the cut and short of the walk's deadline keeps the table with
// that file deciding; a clock past the deadline is no table.
func TestTreeWalkAsideCut(t *testing.T) {
	files := map[string]string{".gitignore": "scratch.go\n", "keep.go": "package keep\n", "scratch.go": "package keep\n"}
	dir := ignRepo(t, files, nil)
	if !walkable(baseline.Key(dir)) {
		t.Skip("the test's folder is too wide to walk here")
	}
	key := []byte("tree walk test key")
	start := ignNow()
	half := asideReserve / 2
	inReserve := time.Second - half
	twice := 2 * time.Second
	rows := []struct {
		name  string
		then  time.Time
		ok    bool
		aside []string
	}{
		{"a clock that does not move", start, true, []string{"scratch.go"}},
		{"a clock past the cut, short of the deadline", start.Add(inReserve), true, nil},
		{"a clock past the deadline", start.Add(twice), false, nil},
	}
	for _, row := range rows {
		w, _, ok := TreeWalk(key, dir, ignClock(start, row.then), time.Second)
		if ok != row.ok || !slices.Equal(w.AsideRels, row.aside) {
			t.Errorf("%s: table %v, aside %q; want %v, %q", row.name, ok, w.AsideRels, row.ok, row.aside)
			continue
		}
		if ok && !slices.Contains(w.Rels, "keep.go") {
			t.Errorf("%s: keep.go is not a deciding row", row.name)
		}
		if ok && row.aside == nil && !slices.Contains(w.Rels, "scratch.go") {
			t.Errorf("%s: scratch.go is not a deciding row", row.name)
		}
	}
}

// TestHeadForm checks the HEAD files gitIgnored takes: "ref: " and a name,
// or 40 or 64 lower-case hex digits, each with one closing newline or none.
func TestHeadForm(t *testing.T) {
	hex40 := strings.Repeat("ab", 20)
	hex64 := strings.Repeat("0f", 32)
	hexNL := hex40 + "\n"
	hexNL2 := hexNL + "\n"
	hex41 := hex40 + "a"
	hex39 := hex40[1:]
	rows := []struct {
		in   string
		want bool
	}{
		{"ref: refs/heads/main\n", true},
		{"ref: refs/heads/main", true},
		{"ref: x", true},
		{"ref: \n", false},
		{"ref:refs/heads/main\n", false},
		{"ref: main\n\n", false},
		{"ref: a\nb\n", false},
		{"ref: a\x00b\n", false},
		{hex40, true},
		{hexNL, true},
		{hex64, true},
		{hexNL2, false},
		{hex41, false},
		{hex39, false},
		{strings.ToUpper(hex40), false},
		{strings.Repeat("g", 40), false},
		{"", false},
		{"\n", false},
	}
	for _, row := range rows {
		if got := headForm([]byte(row.in)); got != row.want {
			t.Errorf("headForm(%q) = %v, want %v", row.in, got, row.want)
		}
	}
}

// TestUnderNested checks underNested: true only where a folder above the path
// is a key of nested, matched by whole path segments from the work tree's
// top.
func TestUnderNested(t *testing.T) {
	nested := map[string]bool{"sub": true, "a/b": true}
	rows := []struct {
		rel  string
		want bool
	}{
		{"sub/x.go", true},
		{"sub/deep/x.go", true},
		{"a/b/c.go", true},
		{"sub", false},
		{"subx/y.go", false},
		{"a/x.go", false},
		{"a/bc/x.go", false},
		{"x/sub/y.go", false},
		{"x.go", false},
	}
	for _, row := range rows {
		if got := underNested(row.rel, nested); got != row.want {
			t.Errorf("underNested(%q) = %v, want %v", row.rel, got, row.want)
		}
	}
	if underNested("sub/x.go", nil) {
		t.Error("underNested with no nested folder = true, want false")
	}
}

// TestASCIIPath checks asciiPath: false where a byte is above 0x7f.
func TestASCIIPath(t *testing.T) {
	rows := []struct {
		rel  string
		want bool
	}{
		{"a.go", true},
		{"", true},
		{"app/\x7f.go", true},
		{"caf\u00e9.go", false},
		{"\x80", false},
	}
	for _, row := range rows {
		if got := asciiPath(row.rel); got != row.want {
			t.Errorf("asciiPath(%q) = %v, want %v", row.rel, got, row.want)
		}
	}
}
