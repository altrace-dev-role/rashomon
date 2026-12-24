package recap

import (
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

func cleanDigest() *digest.Digest {
	return &digest.Digest{
		SessionID: "sess-1",
		PromptID:  "prompt-1",
		Coverage:  digest.TurnCoverage{State: store.StateVerified, Reasons: []string{}},
		Declarations: digest.Declarations{
			WithoutExecution: []digest.Unexecuted{},
			Unterminated:     []string{},
			Dropped:          []string{},
			ByTool:           map[string]int{},
			ByLabel:          map[string]int{},
		},
		SilentFailures: report.SilentFailures{AbsentWords: []string{}},
		Gaps:           []store.Gap{},
	}
}

// TestLineClean is H-90's unit-level twin: a digest with none of the five
// triggers set produces no line at all.
func TestLineClean(t *testing.T) {
	d := cleanDigest()
	if line, ok := Line(d, d.SessionID, true); ok {
		t.Errorf("clean digest produced a line: %q", line)
	}
}

// TestLineCoverageUnverified: coverage that is not verified, with nothing
// else fired, gives no line of its own; the Stop's coverage notice says what
// it costs, once per session, and each of the three notices speaks alone as
// its own sentence. A notice that is not one of the three is not printed.
// Break: keep a per-turn coverage sentence, drop a notice, or print any
// notice handed in.
func TestLineCoverageUnverified(t *testing.T) {
	d := cleanDigest()
	d.Coverage.State = store.StateUnverified
	d.Coverage.Reasons = []string{store.ReasonProbeAbsent}

	if line, ok := Line(d, d.SessionID, true); ok {
		t.Errorf("unverified coverage alone spoke: %q", line)
	}
	for _, n := range []string{ChecksOff, ChecksOffRest, ChecksOn} {
		if line, ok := LineWith(d, d.SessionID, true, n, ""); !ok || !strings.Contains(line, prefix+n+".\n") {
			t.Errorf("notice %q: line %q, spoke %v; want the notice as the line's one sentence", n, line, ok)
		}
	}
	if line, ok := LineWith(d, d.SessionID, true, "claim checks are anything else", ""); ok {
		t.Errorf("a notice not of this package spoke: %q", line)
	}
}

// TestSTP1_AFailureCountCarriesThePlatformLineBeforeThePointer is the unit
// twin of TestSTP1_AFailureCountCarriesThePlatformLine for LineWith's own
// order (STOP-PRECEDENCE1, mgr 11-02 ruling (a)): lines, the rule and
// platform lines the caller hands in, print after the sentences and before
// the pointer. The Stop's end line is composed by EndLine and no longer
// calls LineWith (card ENDLINE1), and every other caller hands in no lines,
// so the acceptance test never reaches this order; LineWith is exported and
// its doc states it. Break: set the pointer before lines.
func TestSTP1_AFailureCountCarriesThePlatformLineBeforeThePointer(t *testing.T) {
	d := cleanDigest()
	d.SessionID = "abc123"
	d.Truncated = true
	const platform = "platform: go test ./a/... failed after the edit"

	line, ok := LineWith(d, d.SessionID, true, "", continuation()+platform+"\n")
	if !ok {
		t.Fatal("a truncated digest produced no line")
	}
	rows := strings.Split(line, "\n")
	if len(rows) != 3 || !strings.HasPrefix(rows[0], prefix+"digest truncated") ||
		strings.TrimLeft(rows[1], " ") != platform ||
		strings.TrimLeft(rows[2], " ") != "→ /rashomon:report --session abc123" {
		t.Errorf("rows = %q, want the sentence, then %q, then the pointer", rows, platform)
	}
}

func TestLineUnknownSuppressesTheSeparateCoverageSentence(t *testing.T) {
	d := cleanDigest()
	d.Coverage.State = store.StateUnverified
	d.Coverage.Reasons = []string{store.ReasonProbeAbsent}
	d.Unknown = true

	line, ok := Line(d, d.SessionID, true)
	if !ok {
		t.Fatal("unknown digest produced no line")
	}
	if !strings.Contains(line, "digest unknown") {
		t.Errorf("line = %q, want it to say digest unknown", line)
	}
	if strings.Contains(line, "coverage unverified") {
		t.Errorf("line = %q, said both digest unknown and coverage unverified for the same "+
			"underlying reasons", line)
	}
}

func TestLineTruncated(t *testing.T) {
	d := cleanDigest()
	d.Truncated = true

	line, ok := Line(d, d.SessionID, true)
	if !ok {
		t.Fatal("truncated digest produced no line")
	}
	if !strings.Contains(line, "truncated") {
		t.Errorf("line = %q, want it to say truncated", line)
	}
}

// TestLineFiresOnRecordedFailureNamingTheCount matches the spec's own
// worked example: "1 recorded failure. 2 declarations without recorded
// execution."
func TestLineFiresOnRecordedFailureNamingTheCount(t *testing.T) {
	d := cleanDigest()
	d.SilentFailures = report.SilentFailures{Fires: true, Failed: 1, AbsentWords: []string{"fail", "error"}}
	d.Declarations.WithoutExecution = []digest.Unexecuted{
		{ToolUseID: "toolu_1", PermissionMode: "default"},
		{ToolUseID: "toolu_2", PermissionMode: "default"},
	}

	line, ok := Line(d, d.SessionID, true)
	if !ok {
		t.Fatal("expected a line")
	}
	if !strings.Contains(line, "1 recorded failure") {
		t.Errorf("line = %q, want %q", line, "1 recorded failure")
	}
	if !strings.Contains(line, "2 declarations without recorded execution") {
		t.Errorf("line = %q, want %q", line, "2 declarations without recorded execution")
	}
	// Never the inference this exists to avoid: a specific failure named as
	// unacknowledged, rather than a count set beside a vocabulary check.
	if strings.Contains(strings.ToLower(line), "did not mention") {
		t.Errorf("line = %q asserts an inference about intent, not a record", line)
	}
}

// TestW8A4_LineCountsDeclarationsTruncationCut (W8-A4 M2): the digest's cap
// empties WithoutExecution before the tool inventories, and the sentence
// counted the list alone, so a turn whose list was cut said nothing (the
// detector did not fire) or would have said 0. It counts what is left plus
// what was omitted. Break: count len(WithoutExecution) alone in sentence.
func TestW8A4_LineCountsDeclarationsTruncationCut(t *testing.T) {
	d := cleanDigest()
	d.Truncated = true
	d.Declarations.WithoutExecution = []digest.Unexecuted{{ToolUseID: "toolu_1", PermissionMode: "default"}}
	d.Declarations.WithoutExecutionOmitted = 2
	line, ok := Line(d, d.SessionID, true)
	if !ok || !strings.Contains(line, "3 declarations without recorded execution") {
		t.Errorf("line = %q (spoke %v), want it to count the 1 kept and the 2 omitted", line, ok)
	}

	d.Declarations.WithoutExecution = []digest.Unexecuted{}
	d.Declarations.WithoutExecutionOmitted = 1
	line, ok = Line(d, d.SessionID, true)
	if !ok || !strings.Contains(line, "1 declaration without recorded execution") {
		t.Errorf("line = %q (spoke %v), want the one declaration truncation cut", line, ok)
	}
}

func TestLineSecondLineIndentMatchesThePrefix(t *testing.T) {
	d := cleanDigest()
	d.Truncated = true
	line, ok := Line(d, "abc123", true)
	if !ok {
		t.Fatal("expected a line")
	}
	rows := strings.SplitN(line, "\n", 2)
	if len(rows) != 2 {
		t.Fatalf("line has %d rows, want 2:\n%s", len(rows), line)
	}
	indent := len(rows[1]) - len(strings.TrimLeft(rows[1], " "))
	if indent != len([]rune(prefix)) {
		t.Errorf("second line indent = %d, want %d (len of %q)", indent, len([]rune(prefix)), prefix)
	}
	if !strings.Contains(rows[1], "--session abc123") {
		t.Errorf("second row = %q, want the session id passed through", rows[1])
	}
}

func TestSanitizeSessionID(t *testing.T) {
	cases := []struct{ in, want string }{
		{"a3f2", "a3f2"},
		{"sess-1_2.3:4", "sess-1_2.3:4"},
		{"evil\r\n\x1b[31mFAKE", "evil31mFAKE"},
		{"has space", "hasspace"},
		{"", "unknown"},
	}
	for _, c := range cases {
		if got := sanitizeSessionID(c.in); got != c.want {
			t.Errorf("sanitizeSessionID(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestLineWithNoSessionNamesTheReasonAndTheWholeReport is H-107 at the unit
// level. A turn that named no session renders digest.ReasonNoSessionID through
// the ordinary reason path, and its pointer carries no --session: the
// sanitiser's "unknown" would point at a session nobody has, and any real id
// would be a guess -- the defect this replaces.
func TestLineWithNoSessionNamesTheReasonAndTheWholeReport(t *testing.T) {
	d := digest.Sessionless(time.Now())
	for _, tc := range []struct {
		fromPlugin bool
		pointer    string
	}{
		{false, "→ rashomon report"},
		{true, "→ /rashomon:report"},
	} {
		line, ok := Line(d, d.SessionID, tc.fromPlugin)
		if !ok {
			t.Fatalf("fromPlugin=%v: a sessionless turn produced no line", tc.fromPlugin)
		}
		if !strings.Contains(line, "digest unknown ("+digest.ReasonNoSessionID+")") {
			t.Errorf("fromPlugin=%v: line = %q, want it to name %s", tc.fromPlugin, line, digest.ReasonNoSessionID)
		}
		rows := strings.SplitN(line, "\n", 2)
		if len(rows) != 2 || strings.TrimLeft(rows[1], " ") != tc.pointer {
			t.Errorf("fromPlugin=%v: second row = %q, want exactly %q", tc.fromPlugin, rows, tc.pointer)
		}
	}
}

// TestLinePointsAtACommandTheOriginHas: the line names a command the user who
// sees it can run. /rashomon:report is a plugin skill; a settings install has
// no plugin, but does have the rashomon binary it was installed from. A
// plugin's binary lives under the plugin's own directory, not on PATH, so the
// reverse holds there.
func TestLinePointsAtACommandTheOriginHas(t *testing.T) {
	d := cleanDigest()
	d.Truncated = true
	for _, tc := range []struct {
		fromPlugin bool
		want, not  string
	}{
		{fromPlugin: false, want: "rashomon report --session abc123", not: "/rashomon:report"},
		{fromPlugin: true, want: "/rashomon:report --session abc123"},
	} {
		line, ok := Line(d, "abc123", tc.fromPlugin)
		if !ok {
			t.Fatal("expected a line")
		}
		if !strings.Contains(line, tc.want) {
			t.Errorf("fromPlugin=%v: line = %q, want it to point at %q", tc.fromPlugin, line, tc.want)
		}
		if tc.not != "" && strings.Contains(line, tc.not) {
			t.Errorf("fromPlugin=%v: line = %q points at %q, which this origin does not have", tc.fromPlugin, line, tc.not)
		}
	}
}

// TestLineTestBending: each test-bending pattern is one short sentence joined
// into the line, naming the first pair by seq, with the same pointer. The
// wording is the record's -- "no recorded file edit between", never "nothing changed"
// -- and a truncated list still speaks, counted from its omitted total.
func TestLineTestBending(t *testing.T) {
	for _, tc := range []struct {
		name string
		tb   digest.TestBending
		want []string
	}{
		{
			name: "tests only then green",
			tb:   digest.TestBending{TestsOnlyThenGreen: []report.SeqPair{{12, 19}}},
			want: []string{"test command failed, then the only recorded edits were to files named like tests, then it passed (#12 → #19)."},
		},
		{
			name: "flaky, passed first",
			tb:   digest.TestBending{Flaky: []report.FlakyPair{{Seqs: report.SeqPair{8, 14}}}},
			want: []string{"same test command had both outcomes with no recorded file edit between (#8 passed, #14 failed)."},
		},
		{
			name: "flaky, failed first",
			tb:   digest.TestBending{Flaky: []report.FlakyPair{{Seqs: report.SeqPair{8, 14}, FirstFailed: true}}},
			want: []string{"same test command had both outcomes with no recorded file edit between (#8 failed, #14 passed)."},
		},
		{
			name: "both, and more than one",
			tb: digest.TestBending{
				TestsOnlyThenGreen: []report.SeqPair{{12, 19}, {20, 25}},
				Flaky:              []report.FlakyPair{{Seqs: report.SeqPair{8, 14}}}, FlakyOmitted: 2,
			},
			want: []string{
				"then it passed (#12 → #19, 1 more). same test command",
				"no recorded file edit between (#8 passed, #14 failed, 2 more).",
			},
		},
		{
			name: "cut whole by truncate",
			tb:   digest.TestBending{TestsOnlyThenGreenOmitted: 3},
			want: []string{"then it passed (3 times)"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := cleanDigest()
			d.TestBending = tc.tb
			line, ok := Line(d, d.SessionID, false)
			if !ok {
				t.Fatal("a test-bending pattern produced no line")
			}
			for _, w := range tc.want {
				if !strings.Contains(line, w) {
					t.Errorf("line = %q\nwant it to contain %q", line, w)
				}
			}
			if strings.Contains(line, "nothing changed") {
				t.Errorf("line = %q claims nothing changed, which the record cannot see", line)
			}
			if !strings.Contains(line, "→ rashomon report --session sess-1") {
				t.Errorf("line = %q, want the same report pointer", line)
			}
			if n := strings.Count(line, "\n"); n != 1 {
				t.Errorf("line has %d newlines, want the sentence line and the pointer line", n)
			}
		})
	}
}

// TestLineNoTestBendingIsSilent: empty lists and zero omitted counts are not a
// trigger. Break: test the lists for nil rather than length, and every digest
// read back from JSON speaks.
func TestLineNoTestBendingIsSilent(t *testing.T) {
	d := cleanDigest()
	d.TestBending = digest.TestBending{TestsOnlyThenGreen: []report.SeqPair{}, Flaky: []report.FlakyPair{}}
	if line, ok := Line(d, d.SessionID, true); ok {
		t.Errorf("a digest with no test-bending pair produced a line: %q", line)
	}
}

// TestLineMaskedRuns: the masked-status sentence is a count and where it
// came from, said only when the digest fires it, and in the singular for
// one. Never a word about the runner's result, which the record does not
// hold, and never a word about why the line was written that way.
func TestLineMaskedRuns(t *testing.T) {
	d := cleanDigest()
	d.MaskedRuns = digest.MaskedRuns{Runs: 2, Fires: false, PassClaimed: true, FinalMessageAvailable: true}
	if line, ok := Line(d, d.SessionID, false); ok {
		t.Errorf("a digest whose masked runs do not fire printed %q", line)
	}
	for n, want := range map[int]string{
		1: "pass claimed; exit status of 1 build or test run not recorded.",
		3: "pass claimed; exit status of 3 build or test runs not recorded.",
	} {
		d.MaskedRuns = digest.MaskedRuns{Runs: n, Fires: true, PassClaimed: true, FinalMessageAvailable: true}
		line, ok := Line(d, d.SessionID, false)
		if !ok || !strings.Contains(line, want) {
			t.Errorf("runs %d: line = %q, want %q", n, line, want)
		}
		for _, claim := range []string{"failed", "fail ", "passed", "untested"} {
			if strings.Contains(line, claim) {
				t.Errorf("line = %q claims %q, which the record does not hold", line, claim)
			}
		}
	}
}

// The line's count is the failures that made it fire, not the lookups beside
// them, and when lookups were set aside it says how many: "3 recorded
// failures" over one failed build and two failed Reads of a directory would
// point at three things when one is the finding, and a bare "1 recorded
// failure" would not match the report's "failed calls: 3". With no lookup
// the sentence is the plain one. Break: print Failed and this reads 3; drop
// the qualifier and the first case reads a bare 1.
func TestLineCountsOnlyTheFailuresThatFire(t *testing.T) {
	for _, tc := range []struct {
		lookups int
		want    string
	}{
		{2, "rashomon: 1 recorded failure, besides 2 failed lookups."},
		{1, "rashomon: 1 recorded failure, besides 1 failed lookup."},
		{0, "rashomon: 1 recorded failure."},
	} {
		d := cleanDigest()
		d.SilentFailures = report.SilentFailures{Fires: true, Failed: 1 + tc.lookups, FailedLookups: tc.lookups, FinalMessageAvailable: true, AbsentWords: []string{"fail"}}

		line, ok := Line(d, d.SessionID, false)
		if !ok {
			t.Fatal("expected a line")
		}
		if !strings.Contains(line, tc.want) {
			t.Errorf("line = %q, want %q", line, tc.want)
		}
	}
}
