package directive

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// naiveStanding is standingOf as 4.5 states it, with nothing kept from one
// clause to the next: each clause that stands is read again, its class, its
// terms and its folded words, for every later one.
func naiveStanding(ts []Typed) []Directive {
	ts = slices.Clone(ts)
	slices.SortStableFunc(ts, func(a, b Typed) int { return a.Line - b.Line })
	type standing struct {
		d      Directive
		c      clause
		prompt int
	}
	var out []standing
	for pi, t := range ts {
		for at, c := range promptClauses(t.Text) {
			sn := senseOf(c)
			if sn.class == classAddressed {
				break
			}
			d := Directive{Kind: KindDirective, Said: c.said, Line: t.Line, At: at}
			var kept []standing
			switch sn.class {
			case classRevoke:
				for _, s := range out {
					if len(sn.terms) < 2 && s.prompt < pi-1 || len(sn.terms) >= 2 && shared(senseOf(s.c).terms, sn.terms) < 2 {
						kept = append(kept, s)
					}
				}
				out = kept
				continue
			case classCorrection:
				d.Kind = KindCorrection
			case classRule, classDirective:
			default:
				continue
			}
			for _, s := range out {
				old := senseOf(s.c)
				n := shared(old.terms, sn.terms)
				if strings.ToLower(strings.Join(strings.Fields(s.d.Said), " ")) == strings.ToLower(strings.Join(strings.Fields(c.said), " ")) {
					continue
				}
				if s.d.Kind == KindDirective && d.Kind == KindCorrection && n >= 2 {
					d.Restates, d.RestatesAt = s.d.Line, s.d.At // the newest is the last
				}
				if s.d.Kind == KindDirective && d.Kind == KindDirective && (sn.replacing && n >= 1 || n >= 3 || old.neg != sn.neg && n >= 2) {
					continue
				}
				kept = append(kept, s)
			}
			out = append(kept, standing{d, c, pi})
		}
	}
	ds := make([]Directive, len(out))
	for i, s := range out {
		ds[i] = s.d
	}
	return ds
}

// idOf is the n-th record's uuid, as long as size says: none, short, at the
// most bytes a uuid may have, and past it.
func idOf(n int, size byte) string {
	id := fmt.Sprintf("u%d-", n)
	switch size % 8 {
	case 0:
		return ""
	case 1:
		return id + strings.Repeat("x", maxTypedShort-len(id))
	case 2:
		return id + strings.Repeat("x", maxTypedShort+1-len(id))
	case 3:
		// The first maxTypedShort bytes of these are one another's.
		return strings.Repeat("x", maxTypedShort) + id
	}
	return id
}

// quoted is s as a JSON string.
func quoted(s string) string {
	b, _ := json.Marshal(s) //nolint:errcheck // a string always encodes
	return string(b)
}

// FuzzBoundaryReadersAgree: over a transcript built of records, ReadAt and
// LastBoundary name one compact_boundary, the last whose uuid is one, however
// its keys are spelled; every directive is words of the typed line it names;
// and what stands is what the rules leave when each is read anew. script gives
// each record its type and its uuid's length, a byte each, and prompts, cut at
// each blank line, are the person's words in turn.
func FuzzBoundaryReadersAgree(f *testing.F) {
	f.Add([]byte{1, 4, 0, 4, 3, 5, 1, 4}, "always run vet before merges\n\nrule: never push to main. scratch that\n\ni told you to run vet before merges")
	f.Add([]byte{0, 4, 0, 1, 0, 2, 0, 3, 1, 4}, "never mind")
	f.Add([]byte{4, 4, 1, 4, 5, 0, 2, 0, 1, 3, 1, 3}, "rule: a1\nrule: a2\nRULE:  a1\nrule: a3\n\nfrom now on use a1 instead")
	f.Add([]byte{1, 4, 1, 4, 1, 4}, "always squash merges\n\nnever squash merges; tell them \u201cx. y\u201d\n\nforget that <b>x</b> `y")
	f.Fuzz(func(t *testing.T, script []byte, prompts string) {
		if len(script) > 256 || len(prompts) > 4<<10 {
			return
		}
		words := strings.Split(strings.ToValidUTF8(prompts, "?"), "\n\n")
		var file strings.Builder
		typed := map[int]string{}
		var want Boundary
		parent, users := "null", 0
		for i := 0; i+1 < len(script); i += 2 {
			line, id := i/2+1, idOf(i/2, script[i+1])
			uuid := quoted(id)
			switch script[i] % 6 {
			case 0, 4:
				keys := []any{"subtype", "uuid"}
				if script[i]%6 == 4 {
					keys = []any{`\u0073ubtype`, `uu\u0069d`}
				}
				fmt.Fprintf(&file, `{"type":"system","%s":"compact_boundary","content":"x","%s":%s}`, append(keys, uuid)...)
				if id != "" && len(id) <= maxTypedShort {
					want = Boundary{UUID: id, Line: line}
				}
			case 1:
				typed[line] = words[users%len(words)]
				users++
				fmt.Fprintf(&file, `{"type":"user","uuid":%s,"parentUuid":%s,"origin":{"kind":"human"},"message":{"content":%s}}`, uuid, parent, quoted(typed[line]))
			case 2:
				fmt.Fprintf(&file, `{"type":"assistant","uuid":%s,"parentUuid":%s,"message":{"content":"the \"compact_boundary\" record"}}`, uuid, parent)
			case 3:
				file.WriteString(`{"type":"system","subtype":"compact_boundary","uuid":`) // cut short
			case 5:
				// A blank line is counted and is no record.
			}
			file.WriteByte('\n')
			if script[i]%6 != 3 && script[i]%6 != 5 {
				parent = uuid
			}
		}
		path := filepath.Join(t.TempDir(), "s.jsonl")
		if err := os.WriteFile(path, []byte(file.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		last, found, err := LastBoundary(path, ctx1Cap)
		if err != nil || last != want || found != (want != Boundary{}) {
			t.Fatalf("LastBoundary = %+v, %v, %v; want %+v\n%s", last, found, err, want, file.String())
		}
		r, err := ReadAt(path, ctx1Cap)
		if err != nil || r.Boundary != want || r.Found != found {
			t.Fatalf("ReadAt = %+v, %v, %v; want %+v\n%s", r.Boundary, r.Found, err, want, file.String())
		}
		for _, d := range append(slices.Clone(r.Directives), r.Intent) {
			if !strings.Contains(typed[d.Line], d.Said) {
				t.Fatalf("%+v is not said on its line, %q", d, typed[d.Line])
			}
		}
		ts, _, err := ReadTyped(path, ctx1Cap)
		if err != nil {
			t.Fatal(err)
		}
		if naive := naiveStanding(ts); !slices.Equal(r.Directives, naive) {
			t.Fatalf("%+v stand of %q; want %+v", r.Directives, ts, naive)
		}
	})
}

// TestW9_AUUIDPastItsBoundIsNone: a uuid of maxTypedShort bytes is read, and a
// longer one is none to both readers. ReadAt cut it and named the record by
// its first bytes, which LastBoundary did not, so a briefing keyed by the one
// was looked for by the other. A parent past the bound dangles, and is neither
// the uuid it opens with nor a root. Break: keep the cut uuid in either.
func TestW9_AUUIDPastItsBoundIsNone(t *testing.T) {
	most := strings.Repeat("b", maxTypedShort)
	boundary := func(id string) string { return `{"type":"system","subtype":"compact_boundary","uuid":"` + id + `"}` }
	path := writeTranscript(t, boundary("b-1"), boundary(most), boundary(most+"c"))
	want := Boundary{UUID: most, Line: 2}
	if b, ok, err := LastBoundary(path, ctx1Cap); b != want || !ok || err != nil {
		t.Errorf("LastBoundary = %+v, %v, %v; want the one on line 2", b, ok, err)
	}
	if r, err := ReadAt(path, ctx1Cap); r.Boundary != want || !r.Found || err != nil {
		t.Errorf("ReadAt = %+v, %v, %v; want the one on line 2", r.Boundary, r.Found, err)
	}
	if b, ok, err := LastBoundaryTail(path); b != (Boundary{UUID: most}) || !ok || err != nil {
		t.Errorf("LastBoundaryTail = %+v, %v, %v; want the one on line 2", b, ok, err)
	}
	user := func(id, parent, text string) string {
		return `{"type":"user","uuid":"` + id + `","parentUuid":"` + parent + `","origin":{"kind":"human"},"message":{"content":"` + text + `"}}`
	}
	ts, c, err := ReadTyped(writeTranscript(t, user(most, "", "one"), user("u2", most+"c", "two")), ctx1Cap)
	if err != nil || c.End != EndDangling || !slices.Equal(ts, []Typed{{"two", 2}}) {
		t.Errorf("a parent past the bound: %+v, ends %s, %v; want line 2 alone, dangling", ts, c.End, err)
	}
}

// TestW9_AStandingClauseIsFoldedOnce: thousands of rules that all stand are
// read in seconds. Each was folded again for every rule after it. Break: fold
// the standing clauses in apply.
func TestW9_AStandingClauseIsFoldedOnce(t *testing.T) {
	const n = 4000
	pad := strings.Repeat("x ", 100)
	rules := make([]Typed, n)
	for i := range rules {
		rules[i] = Typed{Text: fmt.Sprintf("rule: a%d %s", i, pad), Line: i + 1}
	}
	start := time.Now()
	if got := standingOf(rules); len(got) != n {
		t.Fatalf("%d stand, want %d", len(got), n)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("%d rules took %v", n, d)
	}
}
