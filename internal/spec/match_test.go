package spec

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestPF1l_MatchPathClauses: one matcher for Rule.Paths, Gate.AppliesTo and
// Rule.InvalidatedBy, which the preflight and SPEC-RULES1 share. Its input is
// a project-relative, slash-separated, cleaned path; one row group per clause
// of the contract (director, 10-29):
//   - `*` matches within one segment, `?` one character, `**` zero or more
//     whole segments;
//   - no character classes and no negation: `[`, `]` and a leading `!` are
//     plain characters; matching is case-sensitive, except on a system whose
//     filesystem folds case (foldCase, W7-Audit-3 M4), where the "case" rows
//     match: TestW7M4_CaseFoldsWhereTheFilesystemDoes holds both ways on any
//     system;
//   - a pattern with no slash matches any segment of the path, its basename
//     or any parent directory, so it covers what is under a matching
//     directory (gitignore's rule);
//   - a leading `/` anchors to the project root, and so does a slash inside
//     the pattern;
//   - a trailing `/` means a directory of that name and everything under it,
//     at any depth unless another slash anchors it;
//   - a pattern that matches a parent directory covers what is under it
//     (gitignore's rule), anchored or not.
//
// Break: let `**` collapse to `*`, and the rows marked so fail.
func TestPF1l_MatchPathClauses(t *testing.T) {
	for _, c := range []struct {
		clause, pattern, rel string
		want                 bool
	}{
		{"star", "internal/*.go", "internal/a.go", true},
		{"star", "internal/*.go", "internal/x/a.go", false},
		{"star", "cmd/*/main.go", "cmd/rashomon/main.go", true},
		{"question", "cmd/?.go", "cmd/a.go", true},
		{"question", "cmd/?.go", "cmd/ab.go", false},
		{"question", "cmd?a.go", "cmd/a.go", false},
		{"globstar", "internal/**", "internal/verify/stop.go", true},
		{"globstar (collapse)", "internal/**/a.go", "internal/x/y/a.go", true},
		{"globstar", "internal/**/a.go", "internal/a.go", true},
		{"globstar", "internal/**", "internal", true},
		{"globstar", "**/*.go", "main.go", true},
		{"globstar (collapse)", "**/testdata/**", "internal/verify/testdata/x/y.json", true},
		{"globstar", "internal/**", "cmd/main.go", false},
		{"no class", "internal/[ab].go", "internal/[ab].go", true},
		{"no class", "internal/[ab].go", "internal/a.go", false},
		{"no negation", "!a.go", "a.go", false},
		{"no negation", "!a.go", "x/!a.go", true},
		{"case", "Internal/**", "internal/a.go", foldCase},
		{"case", "*.GO", "a.go", foldCase},
		{"basename", "*.go", "cmd/rashomon/main.go", true},
		{"basename", "main.go", "cmd/rashomon/main.go", true},
		{"basename", "main.go", "cmd/rashomon/main.go.orig", false},
		{"segment", "docs", "docs/a.md", true},
		{"segment", "docs", "x/docs/b.md", true},
		{"segment", "docs", "docsite/a.md", false},
		{"segment", "*.md", "x/docs/b.md", true},
		{"segment", "testdata", "internal/verify/testdata/x.json", true},
		{"leading slash", "/go.mod", "go.mod", true},
		{"leading slash", "/go.mod", "sub/go.mod", false},
		{"leading slash", "go.mod", "sub/go.mod", true},
		{"inner slash", "internal/*.go", "x/internal/a.go", false},
		{"parent", "internal/verify", "internal/verify/stop.go", true},
		{"parent", "internal/ver", "internal/verify/stop.go", false},
		{"trailing slash", "docs/", "docs", true},
		{"trailing slash", "docs/", "docs/guide/a.md", true},
		{"trailing slash", "docs/", "docsite/a.md", false},
		{"trailing slash", "docs/", "site/docs/a.md", true},
		{"trailing slash", "/docs/", "site/docs/a.md", false},
		{"trailing slash", ".github/workflows/", ".github/workflows/ci.yaml", true},
		{"input", "**", "/etc/passwd", false},
		{"input", "**", "../a.go", false},
		{"input", "../**", "a.go", false},
		{"input", "", "a.go", false},
		{"input", "*", "", false},
	} {
		if got := MatchPath(c.pattern, c.rel); got != c.want {
			t.Errorf("%s: MatchPath(%q, %q) = %v, want %v", c.clause, c.pattern, c.rel, got, c.want)
		}
	}
}

// TestPF1l_CoversHonoursExcludePaths: a rule covers a path one of its Paths
// matches and none of its ExcludePaths does; a rule with no Paths covers no
// path.
func TestPF1l_CoversHonoursExcludePaths(t *testing.T) {
	r := Rule{Paths: []string{"internal/**", "*.sql"}, ExcludePaths: []string{"internal/testdata/", "*_gen.go"}}
	for _, c := range []struct {
		rel  string
		want bool
	}{
		{"internal/verify/stop.go", true},
		{"db/migrations/001.sql", true},
		{"internal/testdata/x.json", false},
		{"internal/store/record_gen.go", false},
		{"cmd/main.go", false},
	} {
		if got := r.Covers(c.rel); got != c.want {
			t.Errorf("Covers(%q) = %v, want %v", c.rel, got, c.want)
		}
	}
	if (Rule{}).Covers("internal/a.go") {
		t.Error("a rule with no paths covers a path")
	}
}

// TestSR1a_MatchPathAllocatesNothing: the matcher runs once per rule, per
// write and per pattern at every judged call, so it holds no slice: it walks
// the pattern and the path with strings.Cut (D210). Break: split either side
// into a slice.
func TestSR1a_MatchPathAllocatesNothing(t *testing.T) {
	r := Rule{Paths: []string{"internal/**/*.go", "db/migrations", "*.sql"}, ExcludePaths: []string{"**/testdata/"}}
	for _, c := range []struct{ pattern, rel string }{
		{"internal/**/*.go", "internal/verify/deep/rules.go"},
		{"db/migrations", "db/migrations/001.sql"},
		{"*.md", "docs/a/b/c/README.md"},
		{"/cmd/*.go", "cmd/main.go"},
		{"**/x/**/y", "a/b/x/c/d/y/z"},
		{"é?.go", "pkg/éa.go"},
		{"a/../b", "a/b"},
	} {
		if n := testing.AllocsPerRun(100, func() { MatchPath(c.pattern, c.rel) }); n != 0 {
			t.Errorf("MatchPath(%q, %q) allocates %v times, want 0", c.pattern, c.rel, n)
		}
	}
	if n := testing.AllocsPerRun(100, func() { r.Covers("internal/verify/deep/rules.go") }); n != 0 {
		t.Errorf("Covers allocates %v times, want 0", n)
	}
}

// setFold sets foldCase for one test and puts it back after. No test of this
// package runs in parallel.
func setFold(t *testing.T, on bool) {
	t.Helper()
	was := foldCase
	foldCase = on
	t.Cleanup(func() { foldCase = was })
}

// TestW7M4_CaseFoldsWhereTheFilesystemDoes (W7-Audit-3 M4): on darwin and
// windows a path in another case is the same file, so a pattern covers it and
// the task file is the task file; elsewhere case tells two files apart. The
// fold is per rune, wildcards and `**` keep their meaning under it, and a
// character that is no case of the pattern's still does not match.
func TestW7M4_CaseFoldsWhereTheFilesystemDoes(t *testing.T) {
	if want := runtime.GOOS == "darwin" || runtime.GOOS == "windows"; foldCase != want {
		t.Errorf("foldCase is %t on %s, want %t", foldCase, runtime.GOOS, want)
	}
	rows := []struct {
		pattern, rel string
		folded       bool // the answer where case folds; false everywhere else
	}{
		{"secrets/**", "Secrets/prod.env", true},
		{"secrets/**", "SECRETS/deep/Prod.env", true},
		{"Internal/**", "internal/a.go", true},
		{"*.GO", "a.go", true},
		{"/go.mod", "GO.MOD", true},
		{"docs/", "site/DOCS/a.md", true},
		{"cmd/?.go", "CMD/A.GO", true},
		{"**/testdata/**", "internal/TestData/x.json", true},
		{"é?.go", "pkg/Éa.go", true},
		{"straße", "STRAßE", true},
		{".claude/rashomon/task/**", ".Claude/Rashomon/Task/current.json", true},
		{"secrets/**", "secretz/prod.env", false},
		{"*.go", "a.g0", false},
		{"cmd/?.go", "CMD/AB.GO", false},
	}
	for _, on := range []bool{true, false} {
		setFold(t, on)
		for _, c := range rows {
			if got, want := MatchPath(c.pattern, c.rel), on && c.folded; got != want {
				t.Errorf("fold %t: MatchPath(%q, %q) = %v, want %v", on, c.pattern, c.rel, got, want)
			}
		}
		protect := Rule{Paths: []string{"secrets/**"}, ExcludePaths: []string{"secrets/README.md"}}
		if got := protect.Covers("Secrets/prod.env"); got != on {
			t.Errorf("fold %t: a protect rule over secrets/** covers Secrets/prod.env = %v, want %v", on, got, on)
		}
		for p, folded := range map[string]bool{
			".Claude/Rashomon/Task/Current.JSON":      true,
			"sub/.CLAUDE/rashomon/task/current.json":  true,
			"/abs/.claude/RASHOMON/TASK/current.json": true,
			".claude/rashomon/taſk/current.json":      true,
			".Claude/Rashomon/Task/abc.json":          false,
			"x.Claude/rashomon/task/current.json":     false,
			"Task/current.json":                       false,
		} {
			if got, want := IsTaskFile(p), on && folded; got != want {
				t.Errorf("fold %t: IsTaskFile(%q) = %v, want %v", on, p, got, want)
			}
		}
		if !IsTaskFile(TaskFile) || !MatchPath("secrets/**", "secrets/prod.env") {
			t.Errorf("fold %t: the exact case no longer matches", on)
		}
		if n := testing.AllocsPerRun(100, func() { MatchPath("Internal/**/*.GO", "internal/verify/deep/rules.go") }); n != 0 {
			t.Errorf("fold %t: MatchPath allocates %v times across a case fold, want 0", on, n)
		}
	}
}

// TestW7C4_AnExclusionIsReadInItsExactCase (W7C-Diff-1 #4): where case folds,
// a path a rule leaves out was folded as a path it covers is, and on a volume
// that tells case apart `secrets/README.md` took `secrets/readme.md`, another
// file, out of the rule. Folding may only add to what a rule covers: the
// exclusion is honoured in the case it is written in and in no other, with
// its wildcards as they were, and the answer where case does not fold is the
// one it always was.
func TestW7C4_AnExclusionIsReadInItsExactCase(t *testing.T) {
	protect := Rule{Paths: []string{"secrets/**"}, ExcludePaths: []string{"secrets/README.md", "**/Fixtures/", "*.Example"}}
	for _, on := range []bool{true, false} {
		setFold(t, on)
		for rel, want := range map[string]bool{
			"secrets/README.md":          false,
			"secrets/readme.md":          true,
			"secrets/Readme.MD":          true,
			"secrets/Fixtures/a.env":     false,
			"secrets/fixtures/a.env":     true,
			"secrets/prod.Example":       false,
			"secrets/prod.example":       true,
			"secrets/prod.env":           true,
			"Secrets/prod.env":           on,
			"Secrets/README.md":          on, // covered where case folds, and the exclusion names secrets/
			"SECRETS/readme.md":          on,
			"docs/README.md":             false,
			"secrets/deep/Fixtures/x/y":  false,
			"secrets/deep/FIXTURES/x/y":  true,
			"secrets/deep/prod.EXAMPLE":  true,
			"secrets/deep/prod.Example":  false,
			"secrets/README.md/under-it": false,
		} {
			if got := protect.Covers(rel); got != want {
				t.Errorf("fold %t: Covers(%q) = %v, want %v", on, rel, got, want)
			}
		}
		for _, c := range []struct {
			pattern, rel string
			want         bool
		}{
			{"secrets/README.md", "secrets/README.md", true},
			{"secrets/README.md", "secrets/readme.md", false},
			{"*.GO", "a.go", false},
			{"*.GO", "a.GO", true},
			{"docs/", "site/DOCS/a.md", false},
			{"docs/", "site/docs/a.md", true},
			{"**/testdata/**", "internal/TestData/x.json", false},
			{"é?.go", "pkg/Éa.go", false},
		} {
			if got := MatchExclude(c.pattern, c.rel); got != c.want {
				t.Errorf("fold %t: MatchExclude(%q, %q) = %v, want %v", on, c.pattern, c.rel, got, c.want)
			}
		}
		if n := testing.AllocsPerRun(100, func() { protect.Covers("Secrets/deep/readme.md") }); n != 0 {
			t.Errorf("fold %t: Covers allocates %v times, want 0", on, n)
		}
	}
}

// matchRecursive is the matcher as it stood before W7-Audit-3 M1, kept here
// as the oracle: each prefix of rel, and under it a recursion over every
// place each `**` can end. It is exact and takes time that grows as the
// binomial of the two lengths, so the rows that call it are small.
func matchRecursive(pat, rel string) bool {
	var segments func(pat, segs []string) bool
	segments = func(pat, segs []string) bool {
		if len(pat) == 0 {
			return len(segs) == 0
		}
		if pat[0] != "**" {
			return len(segs) > 0 && matchSegment(pat[0], segs[0], foldCase) && segments(pat[1:], segs[1:])
		}
		for i := 0; i <= len(segs); i++ {
			if segments(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	segs := strings.Split(rel, "/")
	for end := 1; end <= len(segs); end++ {
		if segments(strings.Split(pat, "/"), segs[:end]) {
			return true
		}
	}
	return false
}

// TestW7M1_MatchSegmentsAgreesWithTheRecursion (W7-Audit-3 M1): over every
// anchored pattern of up to four segments drawn from a, b, `*`, `a*` and `**`
// and every path of up to five drawn from a, b and ab, the walk that
// backtracks to the last `**` alone gives the recursion's answer, a parent
// directory's match included. 780 patterns by 363 paths.
func TestW7M1_MatchSegmentsAgreesWithTheRecursion(t *testing.T) {
	var build func(alphabet []string, most int) []string
	build = func(alphabet []string, most int) []string {
		if most == 0 {
			return nil
		}
		out := slices.Clone(alphabet)
		for _, tail := range build(alphabet, most-1) {
			for _, head := range alphabet {
				out = append(out, head+"/"+tail)
			}
		}
		return slices.Compact(slices.Sorted(slices.Values(out)))
	}
	patterns, rels := build([]string{"a", "b", "*", "a*", "**"}, 4), build([]string{"a", "b", "ab"}, 5)
	if len(patterns) != 780 || len(rels) != 363 {
		t.Fatalf("premise: %d patterns and %d paths, want 780 and 363", len(patterns), len(rels))
	}
	matched := 0
	for _, pat := range patterns {
		for _, rel := range rels {
			got, want := matchSegments(pat, rel, foldCase), matchRecursive(pat, rel)
			if got != want {
				t.Fatalf("matchSegments(%q, %q) = %v, the recursion says %v", pat, rel, got, want)
			}
			if got != MatchPath("/"+pat, rel) {
				t.Fatalf("MatchPath(%q, %q) is not matchSegments' %v", "/"+pat, rel, got)
			}
			if got {
				matched++
			}
		}
	}
	if matched == 0 || matched == len(patterns)*len(rels) {
		t.Errorf("premise: %d of %d pairs matched; the table tells nothing apart", matched, len(patterns)*len(rels))
	}
}

// TestW7M1_ManyGlobstarsCostNoMoreThanTheirProduct (W7-Audit-3 M1): the audit's
// input, a pattern of many `**/a` that ends in a segment the path lacks,
// against a long path of a's. The recursion (matchRecursive above) tries
// every way to place the stars before it can say no, on the order of
// C(60, 20) of them here; the walk answers in the product of the two
// lengths. The bound is two seconds for a call that takes well under a
// millisecond, so only the old growth can pass it; an anchored pattern, an
// unanchored one and one inside Covers each take the same walk.
func TestW7M1_ManyGlobstarsCostNoMoreThanTheirProduct(t *testing.T) {
	pattern := strings.Repeat("**/a/", 20) + "b"
	rel := strings.TrimSuffix(strings.Repeat("a/", 60), "/")
	done := make(chan bool, 1)
	go func() {
		r := Rule{Paths: []string{pattern}, ExcludePaths: []string{"/" + pattern}}
		done <- MatchPath(pattern, rel) || MatchPath("/"+pattern, rel) || r.Covers(rel)
	}()
	select {
	case got := <-done:
		if got {
			t.Errorf("MatchPath(%q, a path of 60 a's) matched; it names a b the path has none of", pattern)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("MatchPath(%q, a path of 60 a's) had not answered after 2 s", pattern)
	}
	if !MatchPath(strings.Repeat("**/a/", 20)+"a", rel) {
		t.Error("the same pattern ending in a did not match the path of a's")
	}
}

// TestW7M1_ParseCapsAPathPattern (W7-Audit-3 M1): each list of path patterns a
// spec file holds is read within MaxPatternBytes a pattern and MaxGlobstars
// `**` segments, the cap itself accepted and one more refused with the closed
// reason and the cap; `**` inside a segment is two stars and counts for
// nothing.
func TestW7M1_ParseCapsAPathPattern(t *testing.T) {
	stars := func(n int) string { return strings.Repeat("**/", n) + "x" }
	long := func(n int) string { return strings.Repeat("p", n) }
	var rows []row
	for _, list := range []struct {
		ptr  string
		with func(patterns string) string
	}{
		{"/rules/0/paths/0", func(p string) string { return withRule(kv{"paths", p}) }},
		{"/rules/0/exclude_paths/0", func(p string) string { return withRule(kv{"exclude_paths", p}) }},
		{"/rules/0/invalidated_by/0", func(p string) string { return withRule(kv{"invalidated_by", p}) }},
		{"/gates/0/applies_to/0", func(p string) string { return withGate(kv{"applies_to", p}) }},
	} {
		one := func(p string) string { return list.with(`[` + q(p) + `]`) }
		rows = append(rows,
			ok(list.ptr+" of 512 bytes", one(long(MaxPatternBytes))),
			over(list.ptr+" of 513 bytes", one(long(MaxPatternBytes+1)), ReasonPatternLong, list.ptr, 512),
			ok(list.ptr+" of 16 globstars", one(stars(MaxGlobstars))),
			over(list.ptr+" of 17 globstars", one(stars(MaxGlobstars+1)), ReasonPatternComplex, list.ptr, 16),
			ok(list.ptr+" of stars inside segments", one(strings.Repeat("a**b/", 40)+"x")),
			bad(list.ptr+" empty", one(""), ReasonEmpty, list.ptr),
			bad(list.ptr+" a number", list.with(`[7]`), ReasonType, list.ptr),
		)
	}
	rows = append(rows, over("the second pattern is refused at its own pointer",
		withRule(kv{"paths", `["ok/**", ` + q(stars(MaxGlobstars+1)) + `]`}), ReasonPatternComplex, "/rules/0/paths/1", MaxGlobstars))
	runRows(t, rows)
}

// BenchmarkMatchPath is the matcher's per-call cost, the row D210 reads.
func BenchmarkMatchPath(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		MatchPath("internal/**/*.go", "internal/verify/deep/rules.go")
	}
}
