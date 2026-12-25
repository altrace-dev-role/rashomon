package report

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
)

// passListPins is, per shape.RulesVersion, the sha256 of the pass words that
// version decides a pass claim with (passVocabulary). A bump adds a pin; a
// pin is never edited.
var passListPins = map[int]string{
	1:  "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1",
	2:  "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 2 changed runner lists only; the pass words are unchanged
	3:  "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 3 changed the in-place tables only; the pass words are unchanged
	4:  "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 4 changed how the runner lists are matched; the pass words are unchanged
	5:  "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 5 changed the leading-cd fold and the location rule; the pass words are unchanged
	6:  "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 6 changed -l in checkOnly, make's -j and the flag-table pins; the pass words are unchanged
	7:  "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 7 changed when a runner's line is whole and perl's -0 cluster; the pass words are unchanged
	8:  "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 8 added the hiding flags and folded pushd; the pass words are unchanged
	9:  "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 9 ended a comment at its newline in the program search; the pass words are unchanged
	10: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 10 named a Bash line's write targets; the pass words are unchanged
	11: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 11 named the runner and the stage that hid its status; the pass words are unchanged
	12: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 12 added the lint, typecheck and scan runner lists and reads a hidden runner's printed exit status (STATUS-PROBE); the pass words are unchanged
	13: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 13 reads a later echo or date stage as one that prints (printOnly, card F2c); the pass words are unchanged
	14: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 14 reads ruff check's --fix and --fix-only as writing in place (inPlaceEditors, RH-11); the pass words are unchanged
	20: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 20 reads a tox or nox line for the test gate by a runner's summary in its output (1f1cc613); 15 to 19 were bumped with no pin row; the pass words are as at 14
	21: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 21 reads a done word after a "before" as no claim (verify's accept, beforeAhead); the pass words are unchanged
	22: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 22 reads four more misreads of a done claim as no claim or a loose one (verify's claim reader); the pass words are unchanged
	23: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 23 reads a bare -D or --define and the next word as one Maven property (mavenWord); the pass words are unchanged
	24: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 24 reads a Maven or Gradle line word by word where the test row's words are not at its front (buildToolRuns) and refuses mvn -version; the pass words are unchanged
	25: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 25 stops an empty_run read through a tail of a per-unit runner from deciding the run (verify's tailedPerUnit); the pass words are unchanged
	26: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 26 reads a line on which a guard can end it 0 before its runner has run as hiding the runner's status (runsAround); the pass words are unchanged
	27: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 27 reads Maven's and Gradle's test runs by their own rows in gateout's table (mvn, also launched as mvnw; gradle, also launched as gradlew); the pass words are unchanged
	28: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 28 leaves out of a test runner's words the flags that change no verdict (verdictFlags); the pass words are unchanged
	29: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 29 reads a bare [ or [[ that starts a command as the test it is (bracketTest) and keeps the pass of a per-unit runner behind a time limit that may have fired as no_summary (RunnerLimit); no table or corpus field moves, so it repeats the digest of version 27
	30: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 30 adds CTest's row to gateout's tables (ctest), read by the count line of its summary with the tests it skipped counted from the block that follows it (skipList); it repeats the digest of version 29
	31: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 31 reads any other Bash call's output for a runner's failing summary (gateout.OtherRun), unless its line only shows text (ShowsText); it repeats the digest of version 30
	32: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 32 reads Pest's and php artisan test's runs by one row and swift test's by another (gateout's pest and swift); it repeats the digest of version 31
	33: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 33 names node --test as a test run; it repeats the digest of version 32
	34: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 34 names the run forms of the test, lint and typecheck scripts and reads bun test by its own row; it repeats the digest of version 33
	35: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 35 names the lint, typecheck and scan runs behind a wrapper; it repeats the digest of version 34
	36: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 36 adds dotnet test's row to gateout's table (dotnet); it repeats the digest of version 35
	37: "59f8b278949ee9da2257c5ca139381bc0ea341c29f05278f39a7f0e1a354cab1", // shape.RulesVersion 37 adds mix test's row to gateout's table (mix) and names cp -t's sources and zsh's >! target among the write targets; it repeats the digest of version 36
}

// TestRulesVersion_PassList: the pass words cannot change without a
// shape.RulesVersion bump. Break: add or drop a pass word and leave the
// version as it was.
func TestRulesVersion_PassList(t *testing.T) {
	sum := sha256.Sum256([]byte(strings.Join(passVocabulary, "\x1e")))
	got := hex.EncodeToString(sum[:])
	want, ok := passListPins[shape.RulesVersion]
	if !ok || want != got {
		t.Fatalf("the pass words digest to %s, and RulesVersion %d pins %q: the list changed without a bump. "+
			"Bump shape.RulesVersion and add its pin here (and the shape package's runner-list, write-table and matcher pins, and hook's location pin).", got, shape.RulesVersion, want)
	}
}
