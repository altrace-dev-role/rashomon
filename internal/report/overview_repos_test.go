package report

import (
	"encoding/json"
	"strings"
	"testing"
)

// Commit 2b's box (rulings 59, 88 to 90, 107 and 193; rows T53, T80 and T90):
// the item that names each repository the last Stop's record does not show
// verified (S6), the marker lines of the Stop part, and ruling 107's line for
// a recording incomplete at the last Stop. Each want is written by hand from
// the rulings' words.

// rpFlat is out with the box's side borders and every run of white space one
// space, so a sentence reads whole whatever its wrap and its column padding
// (as vrFlat reads it in cmd/rashomon).
func rpFlat(out string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(out, "│", " ")), " ")
}

// rpRep is ovPassed with the last Stop at call 40 reading row and sentence,
// gates in place of its green go test where given, and repos.
func rpRep(row, sentence string, gates []AutosteerGate, repos *AutosteerRepos) *Report {
	rep := ovPassed()
	a := rep.Sessions[0].Autosteer
	a.Stop = &AutosteerStop{Seq: 40, Row: row, Sentence: sentence}
	if gates != nil {
		a.Gates = gates
	}
	a.Repos = repos
	return rep
}

func rpOpen(name string, home bool, wrote, ran int64) AutosteerRepo {
	return AutosteerRepo{Name: name, Home: home, Form: "open", WriteSeq: wrote, RunSeq: ran}
}

const (
	rpNotVerified = "! TASK COMPLETION NOT VERIFIED"
	rpNoEdit      = "– NO EDIT IN THE LAST TURN"
	rpGreen       = "GATES GREEN AFTER THE LAST EDIT"
	rpFormB       = "The last Stop did not verify the work"
	rpWhyOne      = "Why it matters The record does not show that the work in this repository passes its checks."
	rpWhyMany     = "Why it matters The record does not show that the work in these repositories passes its checks."
	rpNext        = "Next step Run each named repository's tests or build on the current code yourself."
	rpIncomplete  = "The recording was incomplete when this turn ended: its checks were not read, and where it wrote is not known."
)

func TestRepos2b_TheItemItsTriggerAndItsPlace(t *testing.T) {
	goGreen := AutosteerGate{Name: "go test", Kind: "test", State: "green", LastRunSeq: ovSeq(39), LastGreenSeq: ovSeq(39)}
	pyStale := AutosteerGate{Name: "pytest", Kind: "test", State: "stale", LastRunSeq: ovSeq(3), LastGreenSeq: ovSeq(3)}
	sibStale := AutosteerGate{Name: "python -m pytest", Kind: "test", State: "stale", LastRunSeq: ovSeq(5), LastGreenSeq: ovSeq(5)}
	ruffRed := AutosteerGate{Name: "ruff", Kind: "lint", State: "red", LastRunSeq: ovSeq(39)}
	bare := &AutosteerRepos{List: []AutosteerRepo{rpOpen("bare-repo", false, 4, 0)}, Open: true}
	unrebuilt := rpRep("ran_only", "", []AutosteerGate{goGreen}, bare)
	unrebuilt.Sessions[0].Autosteer.Stop.From = StopFromUnrebuilt
	cases := []struct {
		name         string
		rep          *Report
		wants, lacks []string
	}{
		{"T53: a read-only last turn after an earlier turn's edit in a repository with no check",
			rpRep("ran_only", "ran go test; no file edited", []AutosteerGate{goGreen}, bare),
			[]string{rpNotVerified, "1 One repository not verified at the last Stop bare-repo: edited at call 4; no check ran there after it. " +
				rpWhyOne + " " + rpNext},
			[]string{rpNoEdit, rpFormB, "None:"}},
		{"a verified row beside a repository the record names fails closed",
			rpRep("verified", "edited 2 files; verified - go test passed after the last edit", []AutosteerGate{goGreen}, bare),
			[]string{rpNotVerified, "1 One repository not verified at the last Stop bare-repo:"},
			[]string{rpGreen, rpFormB, "None:"}},
		{"T90: the gate item first, then the repositories, the home one by name",
			rpRep("unverified", "1 file edited; pytest has not run since the last edit (call 12).", []AutosteerGate{pyStale, sibStale},
				&AutosteerRepos{List: []AutosteerRepo{rpOpen("home-repo", true, 12, 3), rpOpen("sibling-repo", false, 8, 5)}}),
			[]string{rpNotVerified, "1 Two gates not green at the last Stop",
				"2 Two repositories not verified at the last Stop home-repo: edited at call 12; no check ran there after it. " +
					"sibling-repo: edited at call 8; no check ran there after it. " + rpWhyMany + " " + rpNext},
			[]string{rpFormB}},
		{"a red session at home alone keeps the gate item alone",
			rpRep("red", "1 file edited; ruff exited 1 after the last edit (call 39).", []AutosteerGate{ruffRed},
				&AutosteerRepos{List: []AutosteerRepo{{Name: "home-repo", Home: true, Form: "red", WriteSeq: 7, RunSeq: 39}}}),
			[]string{rpNotVerified, "1 One gate not green at the last Stop"},
			[]string{"not verified at the last Stop", "repositor"}},
		{"the line that cannot be rebuilt, then the repositories", unrebuilt,
			[]string{rpNotVerified, "1 The last Stop's line cannot be rebuilt", "2 One repository not verified at the last Stop bare-repo:"},
			[]string{rpFormB}},
		{"a record that names no repository keeps today's box",
			rpRep("ran_only", "ran go test; no file edited", []AutosteerGate{goGreen}, &AutosteerRepos{}),
			[]string{rpNoEdit, "None:"},
			[]string{rpNotVerified, "repositor"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := rpFlat(ovRender(t, c.rep))
			ovHas(t, c.name, out, c.wants...)
			ovLacks(t, c.name, out, c.lacks...)
		})
	}
}

func TestRepos2b_EachFormInItsWords(t *testing.T) {
	repos := &AutosteerRepos{List: []AutosteerRepo{
		rpOpen("open-repo", false, 4, 0),
		{Name: "red-repo", Form: "red", WriteSeq: 5, RunSeq: 9},
		{Name: "redrun-repo", Form: "red", RunSeq: 11},
		{Name: "unknown-repo", Form: "unknown", WriteSeq: 6, RunSeq: 12},
		{Name: "unknownrun-repo", Form: "unknown", RunSeq: 13},
		{Name: "lib-repo", Form: "may_change", WriteSeq: 7},
		{Name: "mixed-repo", Form: "not_every", WriteSeq: 8, RunSeq: 14},
		{Name: "mixedrun-repo", Form: "not_every", RunSeq: 17},
		{Name: "", Form: "open", WriteSeq: 15},
		{Name: "", Home: true, Form: "open", WriteSeq: 16},
	}, Cut: 2, Open: true}
	out := rpFlat(ovRender(t, rpRep("ran_only", "ran go test; no file edited", nil, repos)))
	ovHas(t, "forms", out,
		"1 Twelve repositories not verified at the last Stop ",
		"open-repo: edited at call 4; no check ran there after it.",
		"red-repo: edited at call 5; the last check there after it failed.",
		"redrun-repo: the last check there failed (call 11).",
		"unknown-repo: edited at call 6; it is not known whether a check passed there after it.",
		"unknownrun-repo: it is not known whether the last check there passed (call 13).",
		"lib-repo: call 7 may have changed files; no check ran there after it.",
		"mixed-repo: edited at call 8; not every check there passed after it.",
		"mixedrun-repo: not every check there passed after the last change.",
		"A repository: edited at call 15; no check ran there after it.",
		"The project: edited at call 16; no check ran there after it.",
		"2 more repositories are not verified; the record's list is cut and does not name them.",
		rpWhyMany)
	one := rpFlat(ovRender(t, rpRep("ran_only", "ran go test; no file edited", nil,
		&AutosteerRepos{List: []AutosteerRepo{rpOpen("open-repo", false, 4, 0)}, Cut: 1, Open: true})))
	ovHas(t, "a cut of one", one, "1 Two repositories not verified at the last Stop ",
		"1 more repository is not verified; the record's list is cut and does not name it.", rpWhyMany)
	cutOnly := rpFlat(ovRender(t, rpRep("ran_only", "ran go test; no file edited", nil, &AutosteerRepos{Cut: 1, Open: true})))
	ovHas(t, "a cut alone", cutOnly, "1 One repository not verified at the last Stop ",
		"1 more repository is not verified; the record's list is cut and does not name it.", rpWhyOne)
}

// TestRepos7c_TheTitleStatesTheFloor (ruling 232 item 4(c)): where the
// gates' cut may have taken a row that named a repository, the count is a
// floor and the title says "At least"; the sentences, the "Why it matters"
// and the "Next step" rows are the item's own, unchanged. A whole list keeps
// the title it had.
func TestRepos7c_TheTitleStatesTheFloor(t *testing.T) {
	bare := rpOpen("bare-repo", false, 4, 0)
	read := func(r *AutosteerRepos) string {
		return rpFlat(ovRender(t, rpRep("ran_only", "ran go test; no file edited", nil, r)))
	}
	one := read(&AutosteerRepos{List: []AutosteerRepo{bare}, Open: true, AtLeast: true})
	ovHas(t, "a floor of one", one, "1 At least one repository not verified at the last Stop bare-repo: edited at call 4; no check ran there after it.",
		rpNext)
	ovLacks(t, "a floor of one", one, "1 One repository", "1 Two repositories")
	two := read(&AutosteerRepos{List: []AutosteerRepo{rpOpen("home-repo", true, 12, 3), bare}, AtLeast: true})
	ovHas(t, "a floor of two", two, "1 At least two repositories not verified at the last Stop ", rpWhyMany)
	cut := read(&AutosteerRepos{List: []AutosteerRepo{bare}, Cut: 1, Open: true, AtLeast: true})
	ovHas(t, "a floor beside the list's own cut", cut, "1 At least two repositories not verified at the last Stop ",
		"1 more repository is not verified; the record's list is cut and does not name it.")
	whole := read(&AutosteerRepos{List: []AutosteerRepo{bare}, Open: true})
	ovHas(t, "a whole list", whole, "1 One repository not verified at the last Stop bare-repo:")
	ovLacks(t, "a whole list", whole, "At least")
}

func TestRepos2b_TheMarkerLinesUnderNotVerified(t *testing.T) {
	ruffRed := AutosteerGate{Name: "ruff", Kind: "lint", State: "red", LastRunSeq: ovSeq(39)}
	cases := []struct {
		marker string
		want   string
	}{
		{"no_project", "A write of this session is in no repository the record names; no check covers it."},
		{"oversize", "A repository this session wrote in is not named: its path is over the record's size limit."},
		{"no_consent", ""},
		{"", ""},
	}
	for _, c := range cases {
		t.Run(c.marker, func(t *testing.T) {
			rep := rpRep("red", "1 file edited; ruff exited 1 after the last edit (call 39).", []AutosteerGate{ruffRed},
				&AutosteerRepos{Marker: c.marker, Open: c.marker == "no_project" || c.marker == "oversize"})
			out := rpFlat(ovRender(t, rep))
			ovHas(t, c.marker, out, rpNotVerified)
			for _, l := range []string{"A write of this session is in no repository", "A repository this session wrote in is not named"} {
				if !strings.HasPrefix(c.want, l) {
					ovLacks(t, c.marker, out, l)
				}
			}
			if c.want != "" {
				ovHas(t, c.marker, out, "Gates: ruff red at #39. "+c.want)
			}
			ovLacks(t, c.marker, out, "not verified at the last Stop")
		})
	}
	// A quiet last turn heads NO EDIT only where the field holds nothing
	// open: a marker that holds the flag false heads NOT VERIFIED and says
	// why (fail closed).
	goGreen := AutosteerGate{Name: "go test", Kind: "test", State: "green", LastRunSeq: ovSeq(39), LastGreenSeq: ovSeq(39)}
	out := rpFlat(ovRender(t, rpRep("ran_only", "ran go test; no file edited", []AutosteerGate{goGreen},
		&AutosteerRepos{Marker: "no_project", Open: true})))
	ovHas(t, "quiet turn, marker open", out, rpNotVerified,
		"A write of this session is in no repository the record names; no check covers it.")
	ovLacks(t, "quiet turn, marker open", out, rpNoEdit)
}

func TestRepos2b_Ruling107TheIncompleteLineReplacesTheStopBody(t *testing.T) {
	const old = "recording incomplete for this turn; verification state unknown"
	for _, gates := range [][]AutosteerGate{{}, {{Name: "pytest", Kind: "test", State: "green", LastRunSeq: ovSeq(39), LastGreenSeq: ovSeq(39)}}} {
		for _, row := range []string{"unknown", "verified"} {
			rep := rpRep(row, old, gates, nil)
			rep.Sessions[0].Autosteer.Stop.Incomplete = true
			raw := ovRender(t, rep)
			out := rpFlat(raw)
			name := row + " gates " + string(rune('0'+len(gates)))
			ovHas(t, name, out, rpFormB+" "+rpIncomplete)
			ovLacks(t, name, out, "no verification gate", "is incomplete", rpGreen)
			// The old sentence stands once, where SESSION ACTIVITY quotes what
			// the hook printed at the Stop; the box and the item never say it.
			if n := strings.Count(out, old); n != 1 || !strings.Contains(out, "printed: "+old) {
				t.Errorf("%s: the old sentence stands %d times, or not as the printed quote: %s", name, n, out)
			}
			if strings.Contains(ovBoxText(raw), old) {
				t.Errorf("%s: the box says the old sentence", name)
			}
			if box := ovBoxText(raw); !strings.Contains(box, rpNotVerified+" "+rpIncomplete) {
				t.Errorf("%s: the box does not hold the incomplete line: %s", name, box)
			}
		}
	}
}

func TestRepos2b_RedactDigestsTheRepositoryNames(t *testing.T) {
	const canary = "canary-repo.internal.example"
	rep := rpRep("ran_only", "ran go test; no file edited", nil,
		&AutosteerRepos{List: []AutosteerRepo{rpOpen(canary, false, 4, 0)}, Open: true})
	if out := ovRender(t, rep); !strings.Contains(out, canary) {
		t.Fatalf("premise: the unredacted box does not name the planted repository:\n%s", out)
	}
	red := Redact(rep, []byte("install-key"))
	if out := ovRender(t, red); strings.Contains(out, canary) {
		t.Errorf("a repository name survived --redact in the box:\n%s", out)
	} else if !strings.Contains(rpFlat(out), "One repository not verified at the last Stop") {
		t.Errorf("the redacted box lost the item:\n%s", out)
	}
	var text strings.Builder
	if err := Text(&text, red, WithChain()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text.String(), canary) {
		t.Errorf("a repository name survived --redact in text:\n%s", text.String())
	}
	body, err := json.Marshal(red)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), canary) {
		t.Errorf("a repository name reached the JSON:\n%s", body)
	}
	if rep.Sessions[0].Autosteer.Repos.List[0].Name != canary {
		t.Error("Redact wrote through to the caller's report")
	}
}
