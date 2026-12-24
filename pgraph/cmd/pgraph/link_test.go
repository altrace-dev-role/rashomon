package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// linkCmd runs `pgraph link args` and returns its exit status, stdout and
// stderr.
func linkCmd(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(append([]string{"link"}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

// TestPL10_LinksCodecRoundTripAndRefusals: links in any order, one of them
// twice, encode to one sorted file that decodes to them; what the encoder
// would not write is refused. Break: skip the sort, and the file is out of
// order; skip the decoder's duplicate check, and a link reads twice.
func TestPL10_LinksCodecRoundTripAndRefusals(t *testing.T) {
	a := pgraph.SymbolLink{FromCommit: "c1", ToCommit: "c2", FromID: "func:m.A", ToID: "func:m.X"}
	b := pgraph.SymbolLink{FromCommit: "c1", ToCommit: "c2", FromID: "func:m.B", ToID: "func:m.A"}
	c := pgraph.SymbolLink{FromCommit: "c2", ToCommit: "c3", FromID: "func:m.A", ToID: "func:m.B"}
	const lineA, lineB, lineC = "c1\tc2\tfunc:m.A\tfunc:m.X\n", "c1\tc2\tfunc:m.B\tfunc:m.A\n", "c2\tc3\tfunc:m.A\tfunc:m.B\n"
	const head = pgraph.LinksHeader + "\n"
	in := []pgraph.SymbolLink{c, a, b, a}
	enc, err := pgraph.EncodeLinks(in)
	if err != nil || string(enc) != head+lineA+lineB+lineC {
		t.Fatalf("encoded %q (%v), want the three links sorted", enc, err)
	}
	if !reflect.DeepEqual(in, []pgraph.SymbolLink{c, a, b, a}) {
		t.Errorf("the encoder reordered its caller's links: %v", in)
	}
	got, err := pgraph.DecodeLinks(enc)
	if err != nil || !reflect.DeepEqual(got, []pgraph.SymbolLink{a, b, c}) {
		t.Errorf("decoded %v (%v)", got, err)
	}
	if none, err := pgraph.EncodeLinks(nil); err != nil || string(none) != head {
		t.Errorf("no links encode to %q (%v), want the header alone", none, err)
	} else if got, err := pgraph.DecodeLinks(none); err != nil || len(got) != 0 {
		t.Errorf("the header alone decodes to %v (%v)", got, err)
	}

	for name, l := range map[string]pgraph.SymbolLink{
		"an empty commit":    {ToCommit: "c2", FromID: "f", ToID: "g"},
		"a tab in a commit":  {FromCommit: "c\t1", ToCommit: "c2", FromID: "f", ToID: "g"},
		"a newline in an id": {FromCommit: "c1", ToCommit: "c2", FromID: "f\n", ToID: "g"},
		"an over-cap id":     {FromCommit: "c1", ToCommit: "c2", FromID: "f", ToID: strings.Repeat("g", pgraph.MaxFieldBytes+1)},
	} {
		if enc, err := pgraph.EncodeLinks([]pgraph.SymbolLink{l}); err == nil {
			t.Errorf("%s: encoded to %d bytes", name, len(enc))
		}
	}
	for name, s := range map[string]string{
		"empty":               "",
		"no trailing newline": strings.TrimSuffix(head+lineA, "\n"),
		"another header":      "pgraph-links v9\n" + lineA,
		"no header":           lineA,
		"three fields":        head + "c1\tc2\tf\n",
		"five fields":         head + "c1\tc2\tf\tg\th\n",
		"an empty field":      head + "c1\t\tf\tg\n",
		"a control character": head + "c1\tc2\tf\x00\tg\n",
		"a blank line":        head + "\n" + lineA,
		"a link twice":        head + lineA + lineA,
		"out of order":        head + lineB + lineA,
	} {
		if got, err := pgraph.DecodeLinks([]byte(s)); err == nil {
			t.Errorf("%s: decoded to %v", name, got)
		}
	}
	if _, err := pgraph.DecodeLinks(make([]byte, pgraph.MaxLinksBytes+1)); err == nil || !strings.Contains(err.Error(), "cap") {
		t.Errorf("a file over the cap: %v, want its size refused", err)
	}
}

// linkTree is a module of one function named name, whose body is over
// pgraph.MinLinkNodes, and one that keeps its name.
func linkTree(t *testing.T, name string) string {
	t.Helper()
	body := "package l\n\nfunc " + name + "(xs []int) int {\n\tn := 0\n\tfor i, x := range xs {\n\t\tif x > i {\n\t\t\tn += x * 2\n\t\t}\n\t}\n\treturn n + 1\n}\n\n" +
		"func Kept(a, b int) int {\n\tif a > b {\n\t\treturn a*a - b\n\t}\n\treturn b*b - a\n}\n"
	return module(t, map[string]string{"go.mod": "module example.com/l\n\ngo 1.25.0\n", "l.go": body})
}

// TestPL10_PgraphLinkPersistsRenames: a function renamed twice over three
// trees is two links of one file, the second run's beside the first's; the
// function that kept its name is in neither; a run repeated changes nothing;
// and neither a sync's layout nor the links file is touched by the other.
// Break: write a run's links alone, and the first rename is lost; keep the
// pairs that kept their id, and Kept is in the file.
func TestPL10_PgraphLinkPersistsRenames(t *testing.T) {
	first, second, third := linkTree(t, "Sum"), linkTree(t, "Total"), linkTree(t, "Tally")
	names := func(root string) string {
		t.Helper()
		ents, err := os.ReadDir(filepath.Join(root, ".pgraph"))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range ents {
			out = append(out, e.Name())
		}
		return strings.Join(out, " ")
	}
	const synced = ".gitignore pgraph.digests pgraph.log pgraph.symbols pgraph.walk"
	if code, _, errs := sync(third); code != 0 || names(third) != synced {
		t.Fatalf("a sync: exit %d (%s), .pgraph holds %s", code, errs, names(third))
	}

	const one = "pgraph-links v0\nc1\tc2\tfunc:example.com/l.Sum\tfunc:example.com/l.Total\n"
	const two = one + "c2\tc3\tfunc:example.com/l.Total\tfunc:example.com/l.Tally\n"
	path := filepath.Join(third, ".pgraph", pgraph.LinksFile)
	for _, c := range []struct {
		name, held string
		args       []string
		want       string
	}{
		{"the first rename", "1 link", []string{"-from", "c1", "-to", "c2", "-out-root", third, first, second}, one},
		{"the second, into the tree itself", "2 links", []string{"-from", "c2", "-to", "c3", second, third}, two},
		{"the second again", "2 links", []string{"-from", "c2", "-to", "c3", second, third}, two},
	} {
		code, out, errs := linkCmd(c.args...)
		if want := "pgraph: linked 1 renamed symbol\npgraph: .pgraph/pgraph.links holds " + c.held + "\n"; code != 0 || out != want || errs != "" {
			t.Fatalf("%s: exit %d, stdout %q, stderr %q; want 0 and %q", c.name, code, out, errs, want)
		}
		if got := string(read(t, path)); got != c.want {
			t.Errorf("%s: the file is\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
	if _, err := os.Stat(filepath.Join(second, ".pgraph")); err == nil {
		t.Error("a link wrote into a tree that is not its output root")
	}
	if code, _, errs := sync(third); code != 0 || string(read(t, path)) != two {
		t.Errorf("a sync after the links: exit %d (%s), or the links changed", code, errs)
	}
	if got := names(third); got != ".gitignore pgraph.digests pgraph.links pgraph.log pgraph.symbols pgraph.walk" {
		t.Errorf(".pgraph holds %s, want the sync's five files and the links", got)
	}

	// Trees not named go by their digests, and an unnamed output root is new's.
	if code, _, errs := linkCmd(first, second); code != 0 {
		t.Fatalf("no revision given: exit %d: %s", code, errs)
	}
	links, err := pgraph.DecodeLinks(read(t, filepath.Join(second, ".pgraph", pgraph.LinksFile)))
	if err != nil || len(links) != 1 || !strings.HasPrefix(links[0].FromCommit, "tree:") || !strings.HasPrefix(links[0].ToCommit, "tree:") || links[0].FromCommit == links[0].ToCommit {
		t.Errorf("no revision given: links %v (%v), want one between two tree digests", links, err)
	}
	if got := names(second); got != ".gitignore pgraph.links" {
		t.Errorf("a link into a root never synced left %s", got)
	}

	// A links file that does not decode is refused and left as it was, and a
	// failed link says why in 80 columns with no absolute path.
	write(t, path, "not links\n")
	code, out, errs := linkCmd(second, third)
	if code != 1 || out != "" || !strings.HasPrefix(errs, "pgraph: .pgraph/pgraph.links does not decode") || string(read(t, path)) != "not links\n" {
		t.Errorf("a corrupt links file: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	fitsAndNamesNo(t, "a corrupt links file", errs, second, third)
	bad := module(t, map[string]string{"go.mod": "module example.com/l\n", "l.go": "package l\n\nvar X int = \"s\"\n"})
	code, _, errs = linkCmd(first, bad)
	if code != 1 || !strings.HasPrefix(errs, "pgraph: the new tree: module .: load failed: ") {
		t.Errorf("a new tree that does not type check: exit %d, stderr %q", code, errs)
	}
	fitsAndNamesNo(t, "a type error", errs, first, bad)
	if _, err := os.Stat(filepath.Join(bad, ".pgraph")); err == nil {
		t.Error("a failed link wrote .pgraph")
	}
	for _, args := range [][]string{nil, {first}, {first, second, third}, {"-timeout", "0s", first, second}, {"-nope", first, second}} {
		if code, out, errs := linkCmd(args...); code != 2 || out != "" || !strings.Contains(errs, "pgraph link [-timeout d]") {
			t.Errorf("link %q: exit %d, stdout %q, stderr %q; want 2 and the usage", args, code, out, errs)
		} else {
			fitsAndNamesNo(t, "the usage", errs, first)
		}
	}
}
