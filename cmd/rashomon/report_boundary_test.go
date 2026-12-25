package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/platform"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// plFact is a line of a pgraph log, under the producer that writes its tier:
// cha for an ALGORITHMIC fact and gotypes for any other.
func plFact(subject, predicate, object, tier string) string {
	writer := "gotypes@v2"
	if tier == platform.TierAlgorithmic {
		writer = "cha@v2"
	}
	return "+\t" + subject + "\t" + predicate + "\t" + object + "\t" + tier + "\tlinux/amd64/cgo=0/tags=\ttree:0\t" + writer + "\n"
}

// plStates is the verb's platform_impact rows, each "state family".
func plStates(o lwOut) []string {
	var out []string
	for _, line := range strings.Split(o.rows, "\n") {
		if fs := strings.Fields(line); len(fs) == 7 && fs[2] == string(verify.PlatformImpact) {
			out = append(out, fs[4]+" "+fs[6])
		}
	}
	return out
}

// TestPL11_StopAndLedgerWarnOnCallBoundary (PF-PL11): the written package
// calls through reflect and has a file that imports "C". After a green go
// test of it the ledger still owes its row, unknown under call_boundary, and
// warns under the platform header with the package and why; the Stop's lines
// warn too. Break: drop either warning, and the row reads unknown with no
// reason given.
func TestPL11_StopAndLedgerWarnOnCallBoundary(t *testing.T) {
	f := plwProject(t, true)
	log, err := os.ReadFile(platform.LogPath(f.cwd))
	if err != nil {
		t.Fatal(err)
	}
	f.file(".pgraph/pgraph.log", string(log)+plFact("func:example.com/m/pkg.F", "calls", "method:reflect.Value.Call", platform.TierProven))
	vouchPlatform(t, f.cwd)
	f.file("pkg/c.go", "package pkg\n\nimport \"C\"\n")
	f.land("toolu_e", "Edit", lwEdit(filepath.Join(f.cwd, "pkg", "a.go")), nil)
	f.land("toolu_g", "Bash", lwBash("go test ./pkg"), nil)
	const why = "platform: warning: pkg calls through reflect and cgo\n"
	const last = "  obligations read unknown past a call boundary\n"
	if got := recap.PlatformLines(f.stop(), false); !strings.Contains(got, why) || !strings.HasSuffix(got, last) {
		t.Errorf("the Stop's platform lines %q, want the warning", got)
	}
	o := f.out()
	if got, want := plStates(o), []string{"unknown example.com/m/pkg@call_boundary"}; !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
	if want := "Go files\n" + why + last; !strings.Contains(o.all, want) {
		t.Errorf("ledger %q, want %q under the platform header", o.all, want)
	}
}

// TestPL11_LedgerPrintsUnnamedPlatformRow (PF-PL11): a redirect to a variable
// names no path, so beside the edited package's row the Stop and the ledger
// verb owe one unknown row, which the verb names unnamed and not "-". With no
// such line there is none. Break: leave the word out of the verb's families,
// and the row prints with nothing to say what it is for.
func TestPL11_LedgerPrintsUnnamedPlatformRow(t *testing.T) {
	const pkg = "example.com/m/pkg@"
	for _, unnamed := range []bool{false, true} {
		f := plwProject(t, true)
		f.land("toolu_e", "Edit", lwEdit(filepath.Join(f.cwd, "pkg", "a.go")), nil)
		if unnamed {
			f.land("toolu_w", "Bash", lwBash(`echo x > "$OUT"`), nil)
		}
		id := verify.ObligationID(verify.ScopeSession, verify.PlatformImpact, verify.PlatformUnnamed)
		owed := slices.ContainsFunc(f.stop().Obligations, func(o verify.Obligation) bool {
			return o.ID == id && o.State == verify.ObligationUnknown
		})
		if owed != unnamed {
			t.Errorf("a write that names no path %v: the Stop owes its row %v", unnamed, owed)
		}
		got := plStates(f.out())
		rows := 1
		if unnamed {
			rows = 2
		}
		if len(got) != rows || !strings.HasPrefix(got[0], "open "+pkg) || unnamed && got[1] != "unknown "+verify.PlatformUnnamed {
			t.Errorf("a write that names no path %v: rows %q, want the open package's and %d in all", unnamed, got, rows)
		}
	}
}

// TestPL7_PromptSymbolsSurfacesDispatchFanIn (PF-PL7): the prompt's read of a
// name gives both of its caller counts, the proven one and the one with the
// callers that may reach it through an interface, and how many packages the
// proven ones are in. Beside a reflect call the counts are the least they can
// be, and a name with no proven caller is left out: the note would print a
// zero nobody read. Break: fill the proven count alone, and a method called
// only through its interface reads as called by nobody.
func TestPL7_PromptSymbolsSurfacesDispatchFanIn(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	const m = "example.com/m/"
	const a, b = "package a\n", "package b\n"
	write("a/a.go", a)
	write("b/b.go", b)
	digests := platform.DigestsHeader + "\n" + m + "a\ta/a.go\t" + sum(a) + "\n" + m + "b\tb/b.go\t" + sum(b) + "\n"
	write(".pgraph/pgraph.digests", digests)
	log := platform.LogHeader + "\n" +
		plFact("pkg:"+m+"a", "declares", "func:"+m+"a.F", platform.TierProven) +
		plFact("type:"+m+"a.T", "declares", "method:"+m+"a.T.M", platform.TierProven) +
		plFact("func:"+m+"a.G", "calls", "func:"+m+"a.F", platform.TierProven) +
		plFact("func:"+m+"b.G", "calls", "func:"+m+"a.F", platform.TierProven) +
		plFact("func:"+m+"b.H", "may-call", "func:"+m+"a.F", platform.TierAlgorithmic) +
		plFact("func:"+m+"b.H", "may-call", "method:"+m+"a.T.M", platform.TierAlgorithmic)
	sync := func(text string) {
		write(".pgraph/pgraph.log", text)
		write(".pgraph/pgraph.walk", "pgraph-walk v0\nwalk\t"+sum("walk")+"\nlog\t"+sum(text)+"\ndigests\t"+sum(digests)+"\n")
	}
	count := func(proven, inclusive int, least bool) figure.Figure {
		return figure.Figure{Proven: proven, Inclusive: inclusive, ProvenKnown: true, InclusiveKnown: true, Truncated: least}
	}
	names := []string{"F", "T.M", "Nope"}

	sync(log)
	want := []intent.Symbol{
		{Name: "F", Dir: "a", Callers: 2, Packages: 2, FanIn: count(2, 3, false)},
		{Name: "T.M", Dir: "a", FanIn: count(0, 1, false)},
	}
	if got := promptSymbols(root)(names); !slices.Equal(got, want) {
		t.Errorf("promptSymbols = %+v, want %+v", got, want)
	}

	sync(log + plFact("func:"+m+"b.G", "calls", "method:reflect.Value.Call", platform.TierProven))
	want = []intent.Symbol{{Name: "F", Dir: "a", Callers: 2, Packages: 2, FanIn: count(2, 3, true)}}
	if got := promptSymbols(root)(names); !slices.Equal(got, want) {
		t.Errorf("beside a reflect call: promptSymbols = %+v, want %+v", got, want)
	}
}
