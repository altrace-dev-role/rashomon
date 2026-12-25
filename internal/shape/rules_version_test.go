package shape

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

// runnerListPins is, per RulesVersion, the sha256 of the runner lists that
// version decides verb_class and status_masked with (runnerListsDigest). A
// bump adds a pin; a pin is never edited. The old pins stay by design, as
// history of what each version decided, though only RulesVersion's own is
// consulted: a version that changed nothing here repeats the digest above it.
var runnerListPins = map[int]string{
	1:  "522cdda1bbddd626a4bb17c200854d3b31ab80bfb1c87d356bf638c9ee2d2aea",
	2:  "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // rake, composer, mix, bazel test as test runners (2026-10-23)
	3:  "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // RulesVersion 3 changed the in-place tables only; the runner lists are unchanged
	4:  "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // RulesVersion 4 changed how the lists are matched (matcherPins); the lists are unchanged
	5:  "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // RulesVersion 5 changed the leading-cd fold and the location rule; the lists are unchanged
	6:  "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // RulesVersion 6 dropped -l from checkOnly, made make's -j a digits entry and put the flag tables under a pin (flagTablePins); the lists are unchanged
	7:  "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // RulesVersion 7 changed when a runner's line is whole (closesGroups) and perl's -0 in clusterHas; the lists are unchanged
	8:  "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // RulesVersion 8 added the hiding flags and folded pushd; the lists are unchanged
	9:  "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // RulesVersion 9 ended a comment at its newline in the program search; the lists are unchanged
	10: "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // RulesVersion 10 named a Bash line's write targets (writeTargetPins); the lists are unchanged
	11: "57769de023e65afb569bcd71d1c3ccc7fe5a4b33b9b2b3a8e50e5919b8b6467e", // RulesVersion 11 names the runner and the stage that hid it (RunnerName, MaskedBy; D229), which no pinned table or corpus field holds; unchanged
	12: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 12 added the lint, typecheck and scan runner lists (C8) and moved go vet and cargo clippy to lint and cargo check to typecheck, and reads a hidden runner's printed exit status (PrintedStatus, STATUS-PROBE); the in-place tables, flag tables and corpora are unchanged except the runner lists
	13: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 13 reads a later echo or date stage as one that prints (printOnly, card F2c); the runner lists are unchanged
	14: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 14 reads ruff check's --fix and --fix-only as writing in place (inPlaceEditors, RH-11); the runner lists are unchanged
	20: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 20 reads a tox or nox line for the test gate by a runner's summary in its output (1f1cc613); 15 to 19 were bumped with no pin row; the runner lists are as at 14
	21: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 21 reads a done word after a "before" as no claim (verify's accept, beforeAhead); the runner lists are unchanged
	22: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 22 reads four more misreads of a done claim as no claim or a loose one (verify's claim reader); the runner lists are unchanged
	23: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 23 reads a bare -D or --define and the next word as one Maven property (mavenWord); the runner lists are unchanged
	24: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 24 reads a Maven or Gradle line word by word where the test row's words are not at its front (buildToolRuns) and refuses mvn -version; the runner lists are unchanged
	25: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 25 stops an empty_run read through a tail of a per-unit runner from deciding the run (verify's tailedPerUnit); the runner lists are unchanged
	26: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 26 reads a line on which a guard can end it 0 before its runner has run as hiding the runner's status (runsAround); the runner lists are unchanged
	27: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 27 reads Maven's and Gradle's test runs by their own rows in gateout's table (mvn, also launched as mvnw; gradle, also launched as gradlew); the runner lists are unchanged
	28: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 28 leaves out of a test runner's words the flags that change no verdict (verdictFlags); the runner lists are unchanged
	29: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 29 reads a bare [ or [[ that starts a command as the test it is (bracketTest) and keeps the pass of a per-unit runner behind a time limit that may have fired as no_summary (RunnerLimit); no table or corpus field moves, so it repeats the digest of version 28
	30: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 30 adds CTest's row to gateout's tables (ctest), read by the count line of its summary with the tests it skipped counted from the block that follows it (skipList); it repeats the digest of version 29
	31: "515df41c5e471108d67e5000c1997a8a371311eeb4918fd943a7d703416ea234", // RulesVersion 31 reads any other Bash call's output for a runner's failing summary (gateout.OtherRun), unless its line only shows text (ShowsText); it repeats the digest of version 30
	32: "d5109e1b7e32b63d29f1c6e84e282a9261633d1d80b71425d0e9647194dea7ff", // RulesVersion 32 names pest, php artisan test and swift test as test runs (testCommands)
	33: "69181da86c4fb12ed3c2b09e6d01f8b3820ec064da6de2994fe04052e97d7134", // RulesVersion 33 names node --test as a test run (testCommands)
	34: "00c4190bcae0d4971bc5581ec5ce6dffba43862c99d2b5478ac06f3d17abea34", // RulesVersion 34 names pnpm run test, yarn run test and bun run test as test runs, the lint and typecheck scripts by name, and bun run and bun build as builds
	35: "e14eea22acc3131eb4c9714dc89792b9bb219755fc048ad1be979398803c011a", // RulesVersion 35 names the lint, typecheck and scan runs behind make, tox, pre-commit and a package's scripts
	36: "e14eea22acc3131eb4c9714dc89792b9bb219755fc048ad1be979398803c011a", // RulesVersion 36 adds dotnet test's row to gateout's table (dotnet); it repeats the digest of version 35
	37: "e14eea22acc3131eb4c9714dc89792b9bb219755fc048ad1be979398803c011a", // RulesVersion 37 adds mix test's row to gateout's table (mix) and names cp -t's sources and zsh's >! target among the write targets; it repeats the digest of version 36
}

// runnerListsDigest digests testCommands, then buildCommands: each row's
// words, each row, and the two lists apart.
func runnerListsDigest() string {
	var b strings.Builder
	for _, l := range runnerLists {
		for _, row := range l.rows {
			b.WriteString(strings.Join(row, "\x1f"))
			b.WriteByte('\x1e')
		}
		b.WriteByte('\x1d')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// TestRulesVersion_RunnerLists: the runner lists cannot change without a
// RulesVersion bump, or records written before and after the change carry
// the same rules_version and read as decided by the same lists. Break: add,
// drop or edit a row of testCommands or buildCommands and leave RulesVersion
// as it was.
func TestRulesVersion_RunnerLists(t *testing.T) {
	got := runnerListsDigest()
	want, ok := runnerListPins[RulesVersion]
	if !ok || want != got {
		t.Fatalf("the runner lists digest to %s, and RulesVersion %d pins %q: a list changed without a bump. "+
			"Bump RulesVersion and add its pin here (and the write-table, matcher, report's pass-list and hook's location pins).", got, RulesVersion, want)
	}
}

// writeTablePins is, per RulesVersion, the sha256 of the in-place tables that
// version decides may_write with (writeTablesDigest). A bump adds a pin; a
// pin is never edited. Version 1 had no in-place tables, and version 2's pin
// was computed from its tables when this test was added, with shortClusters
// empty, not read from a version-2 build.
var writeTablePins = map[int]string{
	2:  "9c73ce1ce2a8d00e67481165c1adbecf0e55f0e1dfd7a1f314d62e2ba05168c5",
	3:  "71c7a0e23ac2a79834dbf5d78e18ef67f4f5bc3ea663cac77aec017c38f0f7f7", // short-option clusters for sed and perl, BSD sed's -I; help and version words clear an editor (2026-10-24)
	4:  "71c7a0e23ac2a79834dbf5d78e18ef67f4f5bc3ea663cac77aec017c38f0f7f7", // RulesVersion 4 changed how the runner lists are matched; the in-place tables are unchanged
	5:  "71c7a0e23ac2a79834dbf5d78e18ef67f4f5bc3ea663cac77aec017c38f0f7f7", // RulesVersion 5 changed the leading-cd fold and the location rule; the in-place tables are unchanged
	6:  "dfb8010e06386af079d0761108eb40c292869806f9321f297ed7ae10a115528b", // -l no longer clears an editor: gofmt -l -w, sed -l N -i, perl -l -pi, black -l N and isort -l N write (2026-10-25)
	7:  "dfb8010e06386af079d0761108eb40c292869806f9321f297ed7ae10a115528b", // RulesVersion 7 reads perl's -0 digit run in clusterHas, code and not a table; the in-place tables are unchanged
	8:  "dfb8010e06386af079d0761108eb40c292869806f9321f297ed7ae10a115528b", // RulesVersion 8 added the hiding flags and folded pushd; the in-place tables are unchanged
	9:  "dfb8010e06386af079d0761108eb40c292869806f9321f297ed7ae10a115528b", // RulesVersion 9 ended a comment at its newline in the program search; the in-place tables are unchanged
	10: "dfb8010e06386af079d0761108eb40c292869806f9321f297ed7ae10a115528b", // RulesVersion 10 named a Bash line's write targets (writeTargetPins); the in-place tables are unchanged
	11: "dfb8010e06386af079d0761108eb40c292869806f9321f297ed7ae10a115528b", // RulesVersion 11 names the runner and the stage that hid it (RunnerName, MaskedBy; D229), which no pinned table or corpus field holds; unchanged
	12: "dfb8010e06386af079d0761108eb40c292869806f9321f297ed7ae10a115528b", // RulesVersion 12 added the lint, typecheck and scan runner lists (C8) and reads a hidden runner's printed exit status (PrintedStatus, STATUS-PROBE); this table or corpus is unchanged
	13: "dfb8010e06386af079d0761108eb40c292869806f9321f297ed7ae10a115528b", // RulesVersion 13 reads a later echo or date stage as one that prints (printOnly, card F2c); the in-place tables are unchanged
	14: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 14 adds --fix and --fix-only to ruff's words in inPlaceEditors (RH-11); checkOnly and shortClusters are unchanged
	20: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 20 reads a tox or nox line for the test gate by a runner's summary in its output (1f1cc613); 15 to 19 were bumped with no pin row; the in-place tables are as at 14
	21: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 21 reads a done word after a "before" as no claim (verify's accept, beforeAhead); the in-place tables are unchanged
	22: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 22 reads four more misreads of a done claim as no claim or a loose one (verify's claim reader); the in-place tables are unchanged
	23: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 23 reads a bare -D or --define and the next word as one Maven property (mavenWord); the in-place tables are unchanged
	24: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 24 reads a Maven or Gradle line word by word where the test row's words are not at its front (buildToolRuns) and refuses mvn -version; the in-place tables are unchanged
	25: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 25 stops an empty_run read through a tail of a per-unit runner from deciding the run (verify's tailedPerUnit); the in-place tables are unchanged
	26: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 26 reads a line on which a guard can end it 0 before its runner has run as hiding the runner's status (runsAround); the in-place tables are unchanged
	27: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 27 reads Maven's and Gradle's test runs by their own rows in gateout's table (mvn, also launched as mvnw; gradle, also launched as gradlew); the in-place tables are unchanged
	28: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 28 leaves out of a test runner's words the flags that change no verdict (verdictFlags); the in-place tables are unchanged
	29: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 29 reads a bare [ or [[ that starts a command as the test it is (bracketTest) and keeps the pass of a per-unit runner behind a time limit that may have fired as no_summary (RunnerLimit); no table or corpus field moves, so it repeats the digest of version 28
	30: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 30 adds CTest's row to gateout's tables (ctest), read by the count line of its summary with the tests it skipped counted from the block that follows it (skipList); it repeats the digest of version 29
	31: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 31 reads any other Bash call's output for a runner's failing summary (gateout.OtherRun), unless its line only shows text (ShowsText); it repeats the digest of version 30
	32: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 32 reads Pest's and php artisan test's runs by one row and swift test's by another (gateout's pest and swift); it repeats the digest of version 31
	33: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 33 names node --test as a test run; it repeats the digest of version 32
	34: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 34 names the run forms of the test, lint and typecheck scripts and reads bun test by its own row; it repeats the digest of version 33
	35: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 35 names the lint, typecheck and scan runs behind a wrapper; it repeats the digest of version 34
	36: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 36 adds dotnet test's row to gateout's table (dotnet); it repeats the digest of version 35
	37: "bafb7701719dee2131c292e76ae529de3862156210b7d6d6db7c75bccb25baaa", // RulesVersion 37 adds mix test's row to gateout's table (mix) and names cp -t's sources and zsh's >! target among the write targets, which the write-target pin holds; the in-place tables are unchanged and it repeats the digest of version 36
}

// writeTablesDigest digests inPlaceEditors (each editor in sorted order, then
// its words), then checkOnly, then shortClusters (each editor in sorted
// order, then its in-place letters and the letters that consume), with
// runnerListsDigest's separators.
func writeTablesDigest() string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(inPlaceEditors)) {
		b.WriteString(strings.Join(append([]string{k}, inPlaceEditors[k]...), "\x1f"))
		b.WriteByte('\x1e')
	}
	b.WriteByte('\x1d')
	b.WriteString(strings.Join(checkOnly, "\x1f"))
	b.WriteByte('\x1d')
	for _, k := range slices.Sorted(maps.Keys(shortClusters)) {
		c := shortClusters[k]
		b.WriteString(strings.Join([]string{k, c.letters, c.consumes}, "\x1f"))
		b.WriteByte('\x1e')
	}
	b.WriteByte('\x1d')
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// TestRulesVersion_WriteTables: the in-place tables cannot change without a
// RulesVersion bump, or records written before and after the change carry
// the same rules_version and read as decided by the same tables. Break: add,
// drop or edit an editor, its words, a check word or a cluster and leave
// RulesVersion as it was.
func TestRulesVersion_WriteTables(t *testing.T) {
	got := writeTablesDigest()
	want, ok := writeTablePins[RulesVersion]
	if !ok || want != got {
		t.Fatalf("the in-place tables digest to %s, and RulesVersion %d pins %q: a table changed without a bump. "+
			"Bump RulesVersion and add its pin here (and the runner-list, matcher, pass-list and location pins).", got, RulesVersion, want)
	}
}

// matcherPins is, per RulesVersion, the sha256 of the shape fields Derive
// decides for the lines of matcherCorpus (matcherDigest). The pins above see
// a table change; this one sees a change in the code that reads the tables
// -- runnerOn, refusesRun, the program search, the masked parser -- on these
// lines only, so a matcher change that moves none of them still needs its
// bump made by hand. A bump adds a pin; a pin is never edited, and the corpus
// grows only with a bump. Version 3's pin was computed with version 3's
// verb.go and masked.go when this test was added.
var matcherPins = map[int]string{
	3:  "3b37daf2498f1bfed509f7f0bcc4b9b44381e6a56ab537abfb3b553d4b90ea9a",
	4:  "d8ce2f1af01d7dbec051b928d5ac03ccf16830cb432ab1f36c972466f6ccebb0", // a listed flag may stand before a runner's row words (leadingFlags); a flag that hides the runner's failure refuses it (2026-10-24)
	5:  "a6b4f738864bca26e64502c754ade947cef3f0d4eca78ab34c5a3f4fff89fb38", // the masked parser passes over every leading cd step the program search does where both readings fold alike (agreedFold): `(cd /tmp && go test ./...)` gains its runner (2026-10-24)
	6:  "8c69e44656ed2328c904397bcb2182e6937a22205c22fc0508167d4a5b554d35", // make's -j takes digits only (a `-j*` prefix admitted `make -j=4 test` and `make -j4x test`, which make rejects): their lines lose the runner (2026-10-25)
	7:  "165e06eef4489b033a8484ee4800cfe74f08a98cd935e6005c6dd49ed21865d5", // a runner's line is whole only where the groups opened before the runner close after it: `go test ./... )` and `(go test ./...` lose class test, `{ go test ./...; }` gains it, and a `#` ends the count (2026-10-28)
	8:  "f867982fb3673009fa5854a8fe5d862ff455e6e0d0be54fb334739db2dcb67b3", // a hiding flag records its runner masked with the runner's kind, not as no run; pushd folds as a cd step in both readings (2026-10-28)
	9:  "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // a comment ends at its newline in the program search as in the masked parser: the cd steps after `# c\` fold and the runner is go test (2026-10-28)
	10: "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // RulesVersion 10 named a Bash line's write targets (writeTargetPins) and factored stageMayWrite out of mayWrite; no matcher field moves (2026-10-28)
	11: "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // RulesVersion 11 names the runner and the stage that hid it (RunnerName, MaskedBy; D229), which no pinned table or corpus field holds; unchanged
	12: "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // RulesVersion 12 added the lint, typecheck and scan runner lists (C8) and reads a hidden runner's printed exit status (PrintedStatus, STATUS-PROBE); this table or corpus is unchanged
	13: "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // RulesVersion 13 reads a later echo or date stage as one that prints (printOnly, card F2c); no matcher field moves on a corpus line
	14: "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // RulesVersion 14 reads ruff check's --fix and --fix-only as writing in place (inPlaceEditors, RH-11); no matcher field moves on a corpus line
	20: "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // RulesVersion 20 reads a tox or nox line for the test gate by a runner's summary in its output (1f1cc613); 15 to 19 were bumped with no pin row; no matcher field moves on a corpus line from 14
	21: "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // RulesVersion 21 reads a done word after a "before" as no claim (verify's accept, beforeAhead); no matcher field moves on a corpus line
	22: "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // RulesVersion 22 reads four more misreads of a done claim as no claim or a loose one (verify's claim reader); no matcher field moves on a corpus line
	23: "287971f971e93b09a7f1cd5f2a2cf7368d907bd9d4b788eaa5e625668d689a30", // RulesVersion 23 reads a bare -D or --define and the next word as one Maven property (mavenWord); no matcher field moves on a corpus line
	24: "73e1892dc3ba9cf04b8d2ceca044f3148e9da3f1c3f8dc2ecf085bc02798b120", // RulesVersion 24 reads a Maven or Gradle line word by word where the test row's words are not at its front (buildToolRuns) and refuses mvn -version; `mvn -fn package` and the two -Dmaven.test.failure.ignore=true package lines move from a masked build to a masked test run
	25: "73e1892dc3ba9cf04b8d2ceca044f3148e9da3f1c3f8dc2ecf085bc02798b120", // RulesVersion 25 stops an empty_run read through a tail of a per-unit runner from deciding the run (verify's tailedPerUnit); no matcher field moves on a corpus line
	26: "b0c4fb12f0f8e0701116722b25cb84276d120070197e53a041f8e86cb58c1fee", // RulesVersion 26 reads a line on which a guard can end it 0 before its runner has run as hiding the runner's status (runsAround); status_masked moves on one corpus line, `if [[ -d x ]]; then go test ./...; fi` (none to test)
	27: "b0c4fb12f0f8e0701116722b25cb84276d120070197e53a041f8e86cb58c1fee", // RulesVersion 27 reads Maven's and Gradle's test runs by their own rows in gateout's table (mvn, also launched as mvnw; gradle, also launched as gradlew); no matcher field moves on a corpus line, so the digest repeats version 26's
	28: "b0c4fb12f0f8e0701116722b25cb84276d120070197e53a041f8e86cb58c1fee", // RulesVersion 28 leaves out of a test runner's words the flags that change no verdict (verdictFlags); no matcher field moves on a corpus line, so the digest repeats version 27's
	29: "b0c4fb12f0f8e0701116722b25cb84276d120070197e53a041f8e86cb58c1fee", // RulesVersion 29 reads a bare [ or [[ that starts a command as the test it is (bracketTest) and keeps the pass of a per-unit runner behind a time limit that may have fired as no_summary (RunnerLimit); no table or corpus field moves, so it repeats the digest of version 28
	30: "b0c4fb12f0f8e0701116722b25cb84276d120070197e53a041f8e86cb58c1fee", // RulesVersion 30 adds CTest's row to gateout's tables (ctest), read by the count line of its summary with the tests it skipped counted from the block that follows it (skipList); it repeats the digest of version 29
	31: "b0c4fb12f0f8e0701116722b25cb84276d120070197e53a041f8e86cb58c1fee", // RulesVersion 31 reads any other Bash call's output for a runner's failing summary (gateout.OtherRun), unless its line only shows text (ShowsText); it repeats the digest of version 30
	32: "b0c4fb12f0f8e0701116722b25cb84276d120070197e53a041f8e86cb58c1fee", // RulesVersion 32 reads Pest's and php artisan test's runs by one row and swift test's by another (gateout's pest and swift); it repeats the digest of version 31
	33: "b0c4fb12f0f8e0701116722b25cb84276d120070197e53a041f8e86cb58c1fee", // RulesVersion 33 names node --test as a test run; it repeats the digest of version 32
	34: "b0c4fb12f0f8e0701116722b25cb84276d120070197e53a041f8e86cb58c1fee", // RulesVersion 34 names the run forms of the test, lint and typecheck scripts and reads bun test by its own row; it repeats the digest of version 33
	35: "9ef648606b81bbbd79bb1cbfafbcd502d52be9a89aa64ababb65e4b425d26fa0", // RulesVersion 35 reads the make lint of `make lint; go test ./...` as a lint run
	36: "9ef648606b81bbbd79bb1cbfafbcd502d52be9a89aa64ababb65e4b425d26fa0", // RulesVersion 36 adds dotnet test's row to gateout's table (dotnet); it repeats the digest of version 35
	37: "9ef648606b81bbbd79bb1cbfafbcd502d52be9a89aa64ababb65e4b425d26fa0", // RulesVersion 37 adds mix test's row to gateout's table (mix) and names cp -t's sources and zsh's >! target among the write targets; it repeats the digest of version 36
}

// matcherCorpus is the lines matcherPins digests, a frozen copy: the lines
// whose runner the verb class and the masked parser read apart when version
// 4 was made, then the rows that version's tests added. A row a test gains
// later is not copied here without a bump, so it cannot move a pin.
var matcherCorpus = []string{
	"make -j4 test", "mvn -B test", "bazel --output_base=/tmp test //...", "cargo +nightly test",
	"! go test ./...", "if go test ./...; then :; fi", "(cd /tmp && go test ./...)",

	"mvn -B -q test", "gradle --no-daemon test", "python -u -m pytest", "npx --yes jest", "npx -y jest",
	"python3 -u -m pytest", "./mvnw -B test", "./gradlew --no-daemon test",
	"python -m pytest", "cmake --build .", "make -C sub test", "go -C sub test ./...", "go test ./...", "make test",

	"make -n test", "make -j4 -n test", "mvn -B -DskipTests test", "make -Cdir test", "make --directory=sub test",
	"go -C=sub test ./...", "python -W ignore -m pytest", "bazel --bazelrc=ci.bazelrc test //...", "make +x test",
	"mvn -B=true test", "make -j$N test", `make "-j4" test`, "make -j 4 test", "make -j4x test",
	"cargo +nonesuch test",
	"make -C test test", "go -C test test ./...", "gradle -p test test", "mvn -P test compile", "mvn -pl test compile",
	"make -i test", "make test -i", "make --ignore-errors test", "make -i build", "mvn -fn test", "mvn test -fn",
	"mvn --fail-never test", "npm --if-present test", "npm test --if-present",
	"mvn test -Dmaven.test.failure.ignore", "mvn -Dmaven.test.failure.ignore=true test",
	"mvn -Dmaven.test.failure.ignore=true package", "mvn package -Dmaven.test.failure.ignore=true",
	"mvn test -Dmaven.test.failure.ignore=false", "npm test --if-present=false",
	"bazel --output_base /tmp test //...", "npm --prefix web test",
	"make test -C sub", "cargo test --manifest-path sub/Cargo.toml", "npm test --prefix web", "go test -C sub ./...",

	"echo hi && go test ./...", "true && go test ./...", "go build ./... && go test ./...", "make lint; go test ./...",
	"if [[ -d x ]]; then go test ./...; fi", "cd /tmp && echo hi && go test ./...",
	strings.Repeat("cd a && ", 64) + "go test ./...", strings.Repeat("cd a && ", 65) + "go test ./...",

	"make -j test", "make -j16 test", "make -j=4 test", "make -jx test", "make -j 4x test", "make -j $N test",

	"sed -l -i.bak s/x/y/ a.go", "perl -l -pi -e s/x/y/ a.go", "perl -l -i -pe s/x/y/ a.go", "perl -0777pi -e s/x/y/ a.go",
	"gofmt -l .", "npx prettier -l .",
	"go test ./... )", "(go test ./...", "(go test ./...))", "{ go test ./...; }", "go test ./... # )", "go test ./... #)",
	"cd /a) && go test ./...", "cd /a # ) && go test ./...",

	"make test --ignore-errors", "mvn test --fail-never", "mvn -Dmaven.test.failure.ignore test", "mvn -fn package",
	"mvn test -Dmaven.test.failure.ignore=1", "make -i test -n",
	"cd /a && pushd /b && go test ./...", "pushd /b && go test ./...", "pushd /b; go test ./...", "pushd +1 && go test ./...",
	"popd && go test ./...", "cd /a && popd && go test ./...",
	"cd a && # c\\\ncd b && go test ./...", "# c\\\ncd a && go test ./...", "cd a && #\\\n cd b && go test ./...",
}

// matcherDigest digests, for each line of matcherCorpus in order, the line,
// its verb_class, status_masked and runner_kind (a NUL byte for null) and
// whether runner_digest is set, with runnerListsDigest's separators.
func matcherDigest() string {
	orNull := func(p *string) string {
		if p == nil {
			return "\x00"
		}
		return *p
	}
	var b strings.Builder
	for _, cmd := range matcherCorpus {
		raw, _ := json.Marshal(map[string]string{"command": cmd})
		s := Derive("Bash", raw, []byte("key"))
		digest := "nil"
		if s.RunnerDigest != nil {
			digest = "set"
		}
		b.WriteString(strings.Join([]string{cmd, s.VerbClass, orNull(s.StatusMasked), orNull(s.RunnerKind), digest}, "\x1f"))
		b.WriteByte('\x1e')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// TestRulesVersion_Matchers: a change in how the tables are read that moves
// a recorded field on a corpus line cannot ship without a RulesVersion bump,
// or records written before and after it carry the same rules_version. Break:
// pass over, or stop passing over, a flag before a runner's row words and
// leave RulesVersion as it was.
func TestRulesVersion_Matchers(t *testing.T) {
	got := matcherDigest()
	want, ok := matcherPins[RulesVersion]
	if !ok || want != got {
		t.Fatalf("the matcher corpus digests to %s, and RulesVersion %d pins %q: a matcher changed without a bump. "+
			"Bump RulesVersion and add its pin here (and the runner-list, write-table, pass-list and location pins).", got, RulesVersion, want)
	}
}

// flagTablePins is, per RulesVersion, the sha256 of the matcher flag tables
// and the inline writer words (flagTablesDigest): the arguments that refuse a
// runner (notARun, notARunAny, mavenSkipProperties), the flags that may stand
// before its words (leadingFlags), the words mayWrite reads wherever they
// stand (inlineWriters, findWriteWords, curlLongOutputs, curlArgumentOptions),
// and from version 13 the programs a later stage may run that only print
// (printOnly).
// Versions 1 to 5 held these under the matcher pin's corpus lines alone and
// have no entry here; version 6's pin was computed from its tables when this
// test was added. A bump adds a pin; a pin is never edited.
var flagTablePins = map[int]string{
	6:  "c03726242fe0dd64c144087e62bc5dfdcbf229fae18f0b9a1b5fb69d2f13063f",
	7:  "c03726242fe0dd64c144087e62bc5dfdcbf229fae18f0b9a1b5fb69d2f13063f", // RulesVersion 7 changed when a runner's line is whole and perl's -0 in clusterHas; the flag tables are unchanged
	8:  "653466313cb604b05497c12430594ce777ba4507d3e4417640fd0836e5572427", // the hiding flags (make -i and --ignore-errors, mvn -fn, --fail-never and -Dmaven.test.failure.ignore, npm --if-present) leave notARun and mavenSkipProperties for leadingFlags, marked ! (2026-10-28)
	9:  "653466313cb604b05497c12430594ce777ba4507d3e4417640fd0836e5572427", // RulesVersion 9 ended a comment at its newline in the program search; the flag tables are unchanged
	10: "653466313cb604b05497c12430594ce777ba4507d3e4417640fd0836e5572427", // RulesVersion 10 named a Bash line's write targets (writeTargetPins); the flag tables are unchanged
	11: "653466313cb604b05497c12430594ce777ba4507d3e4417640fd0836e5572427", // RulesVersion 11 names the runner and the stage that hid it (RunnerName, MaskedBy; D229), which no pinned table or corpus field holds; unchanged
	12: "653466313cb604b05497c12430594ce777ba4507d3e4417640fd0836e5572427", // RulesVersion 12 added the lint, typecheck and scan runner lists (C8) and reads a hidden runner's printed exit status (PrintedStatus, STATUS-PROBE); this table or corpus is unchanged
	13: "526577e11c1e601bd81093d9d3275385e2c5147cc68ba08eb49d3866e9bbd899", // RulesVersion 13 reads a later echo or date stage as one that prints (printOnly, card F2c), a list of the writer words' pin (2026-11-03)
	14: "526577e11c1e601bd81093d9d3275385e2c5147cc68ba08eb49d3866e9bbd899", // RulesVersion 14 reads ruff check's --fix and --fix-only as writing in place (inPlaceEditors, RH-11); the flag tables and writer words are unchanged
	20: "526577e11c1e601bd81093d9d3275385e2c5147cc68ba08eb49d3866e9bbd899", // RulesVersion 20 reads a tox or nox line for the test gate by a runner's summary in its output (1f1cc613); 15 to 19 were bumped with no pin row; the flag tables and writer words are as at 14
	21: "526577e11c1e601bd81093d9d3275385e2c5147cc68ba08eb49d3866e9bbd899", // RulesVersion 21 reads a done word after a "before" as no claim (verify's accept, beforeAhead); the flag tables and writer words are unchanged
	22: "526577e11c1e601bd81093d9d3275385e2c5147cc68ba08eb49d3866e9bbd899", // RulesVersion 22 reads four more misreads of a done claim as no claim or a loose one (verify's claim reader); the flag tables and writer words are unchanged
	23: "526577e11c1e601bd81093d9d3275385e2c5147cc68ba08eb49d3866e9bbd899", // RulesVersion 23 reads a bare -D or --define and the next word as one Maven property (mavenWord); the flag tables and writer words are unchanged
	24: "ad081cf6c75197f11fc00d8f664df8b8266906a13db9d5ee5509e69867ee2ac0", // RulesVersion 24 reads a Maven or Gradle line word by word where the test row's words are not at its front (buildToolRuns); notARun gains mvn's -version, which Maven reads as --version
	25: "ad081cf6c75197f11fc00d8f664df8b8266906a13db9d5ee5509e69867ee2ac0", // RulesVersion 25 stops an empty_run read through a tail of a per-unit runner from deciding the run (verify's tailedPerUnit); the flag tables and writer words are unchanged
	26: "ad081cf6c75197f11fc00d8f664df8b8266906a13db9d5ee5509e69867ee2ac0", // RulesVersion 26 reads a line on which a guard can end it 0 before its runner has run as hiding the runner's status (runsAround); the flag tables and writer words are unchanged
	27: "ad081cf6c75197f11fc00d8f664df8b8266906a13db9d5ee5509e69867ee2ac0", // RulesVersion 27 reads Maven's and Gradle's test runs by their own rows in gateout's table (mvn, also launched as mvnw; gradle, also launched as gradlew); the flag tables and writer words are unchanged
	28: "cf19ae3c71be9b778d1dcd6e0412037270cc4fe473df2680b34ad418a8171060", // RulesVersion 28 leaves out of a test runner's words the flags that change no verdict (verdictFlags), and notARun gains npm, yarn, pnpm and bun (scriptNotARun: `npm test -v`, `npm test -- --listTests`); the digest holds verdictFlags from 28 on, and the other flag tables and writer words are unchanged
	29: "cf19ae3c71be9b778d1dcd6e0412037270cc4fe473df2680b34ad418a8171060", // RulesVersion 29 reads a bare [ or [[ that starts a command as the test it is (bracketTest) and keeps the pass of a per-unit runner behind a time limit that may have fired as no_summary (RunnerLimit); no table or corpus field moves, so it repeats the digest of version 28
	30: "cf19ae3c71be9b778d1dcd6e0412037270cc4fe473df2680b34ad418a8171060", // RulesVersion 30 adds CTest's row to gateout's tables (ctest), read by the count line of its summary with the tests it skipped counted from the block that follows it (skipList); it repeats the digest of version 29
	31: "1a55a2a2737e827cb0e9ebba75936d4e112cd83c0af71df9fa268762e420733f", // RulesVersion 31 adds --print-labels to the words with which ctest runs no test (notARun)
	32: "804ceb4f788293cd40901602b656061a0063823701b34968f5a415c0e5fc9167", // RulesVersion 32 adds the words with which pest, php artisan test and swift test run no test (notARun) and those that change no verdict (verdictFlags)
	33: "804ceb4f788293cd40901602b656061a0063823701b34968f5a415c0e5fc9167", // RulesVersion 33 names node --test as a test run; it repeats the digest of version 32
	34: "71aa76ac7aac833e1f1dbf3213ff7b68c10a7c847eb0e1a99caf01d4ffe67e4b", // RulesVersion 34 adds the words of bun test that change no verdict (verdictFlags)
	35: "71aa76ac7aac833e1f1dbf3213ff7b68c10a7c847eb0e1a99caf01d4ffe67e4b", // RulesVersion 35 names the lint, typecheck and scan runs behind a wrapper; it repeats the digest of version 34
	36: "71aa76ac7aac833e1f1dbf3213ff7b68c10a7c847eb0e1a99caf01d4ffe67e4b", // RulesVersion 36 adds dotnet test's row to gateout's table (dotnet); it repeats the digest of version 35
	37: "71aa76ac7aac833e1f1dbf3213ff7b68c10a7c847eb0e1a99caf01d4ffe67e4b", // RulesVersion 37 adds mix test's row to gateout's table (mix), with no word of mix's in notARun or verdictFlags, and names cp -t's sources and zsh's >! target among the write targets; it repeats the digest of version 36
}

// flagTablesDigest digests notARun (each runner in sorted order, then its
// words), notARunAny, mavenSkipProperties, leadingFlags (each program in
// sorted order, then its words), the writer words and printOnly, with
// runnerListsDigest's separators; and from version 28 verdictFlags, each
// entry in the table's order: its work and letters, words, dashWords and stop.
func flagTablesDigest() string {
	var b strings.Builder
	sorted := func(m map[string][]string) {
		for _, k := range slices.Sorted(maps.Keys(m)) {
			b.WriteString(strings.Join(append([]string{k}, m[k]...), "\x1f"))
			b.WriteByte('\x1e')
		}
		b.WriteByte('\x1d')
	}
	sorted(notARun)
	b.WriteString(strings.Join(notARunAny, "\x1f"))
	b.WriteByte('\x1d')
	b.WriteString(strings.Join(mavenSkipProperties, "\x1f"))
	b.WriteByte('\x1d')
	sorted(leadingFlags)
	for _, list := range [][]string{inlineWriters, findWriteWords, curlLongOutputs, {curlArgumentOptions}, printOnly} {
		b.WriteString(strings.Join(list, "\x1f"))
		b.WriteByte('\x1d')
	}
	for _, l := range verdictFlags {
		for _, list := range [][]string{{testCommandNames()[l.row], l.letters}, l.words, l.dashWords, l.stop} {
			b.WriteString(strings.Join(list, "\x1f"))
			b.WriteByte('\x1e')
		}
		b.WriteByte('\x1d')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// TestRulesVersion_FlagTables: the matcher flag tables and the inline writer
// words cannot change without a RulesVersion bump, or records written before
// and after the change carry the same rules_version and read as decided by
// the same tables. Break: add or drop a word of notARun, notARunAny,
// leadingFlags, mayWrite's inline writers or verdictFlags and leave
// RulesVersion as it was.
func TestRulesVersion_FlagTables(t *testing.T) {
	got := flagTablesDigest()
	want, ok := flagTablePins[RulesVersion]
	if !ok || want != got {
		t.Fatalf("the flag tables digest to %s, and RulesVersion %d pins %q: a table changed without a bump. "+
			"Bump RulesVersion and add its pin here (and the runner-list, write-table, matcher, pass-list and location pins).", got, RulesVersion, want)
	}
}

// matcherMayWrite is may_write on each line of matcherCorpus, read with
// version 9's mayWrite, before stageMayWrite was factored out of it: the
// indices of the lines that read true. matcherDigest holds no may_write, so
// this is what proves the factoring moved no answer. A bump that moves one
// edits this table and says so.
var matcherMayWrite = []int{5, 62, 63, 64, 65, 66, 67, 76, 77, 78, 79, 85, 100, 101}

// TestWT10_MayWriteUnchanged: may_write on every matcher corpus line is what
// version 9's mayWrite gave it. Break: let stageMayWrite answer true for a
// stage no word of which writes, or drop a source from it.
func TestWT10_MayWriteUnchanged(t *testing.T) {
	want := make(map[int]bool, len(matcherMayWrite))
	for _, k := range matcherMayWrite {
		want[k] = true
	}
	for k, cmd := range matcherCorpus {
		raw, _ := json.Marshal(map[string]string{"command": cmd})
		if got := Derive("Bash", raw, []byte("key")).MayWrite; got != want[k] {
			t.Errorf("matcherCorpus[%d] %q: may_write %t, version 9 read %t", k, cmd, got, want[k])
		}
	}
}

// writeTargetPins is, per RulesVersion, the sha256 of what WrittenPaths names
// for the lines of writeTargetCorpus (writeTargetDigest). Version 10 is the
// first to record written_paths. A bump adds a pin; a pin is never edited, and
// the corpus grows only with a bump.
var writeTargetPins = map[int]string{
	10: "eb0c049a1042ccd3443eb5d9ca7ca264639037081132ac604b25f4da717ecc2b",
	11: "eb0c049a1042ccd3443eb5d9ca7ca264639037081132ac604b25f4da717ecc2b", // RulesVersion 11 names the runner and the stage that hid it (RunnerName, MaskedBy; D229), which no pinned table or corpus field holds; unchanged
	12: "eb0c049a1042ccd3443eb5d9ca7ca264639037081132ac604b25f4da717ecc2b", // RulesVersion 12 added the lint, typecheck and scan runner lists (C8) and reads a hidden runner's printed exit status (PrintedStatus, STATUS-PROBE); this table or corpus is unchanged
	13: "eb0c049a1042ccd3443eb5d9ca7ca264639037081132ac604b25f4da717ecc2b", // RulesVersion 13 reads a later echo or date stage as one that prints (printOnly, card F2c); no write target moves on a corpus line
	14: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 14 reads ruff check's --fix and --fix-only as writing in place and names no file for ruff's subcommand, its first operand, while a later check or format and a word after -- are named (RH-11); the corpus gains ruff check --fix a.py and --fix --diff a.py and six rows for a path that spells the subcommand or follows --
	20: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 20 reads a tox or nox line for the test gate by a runner's summary in its output (1f1cc613); 15 to 19 were bumped with no pin row; what WrittenPaths names on the corpus is as at 14
	21: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 21 reads a done word after a "before" as no claim (verify's accept, beforeAhead); what WrittenPaths names on the corpus is unchanged
	22: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 22 reads four more misreads of a done claim as no claim or a loose one (verify's claim reader); what WrittenPaths names on the corpus is unchanged
	23: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 23 reads a bare -D or --define and the next word as one Maven property (mavenWord); what WrittenPaths names on the corpus is unchanged
	24: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 24 reads a Maven or Gradle line word by word where the test row's words are not at its front (buildToolRuns) and refuses mvn -version; what WrittenPaths names on the corpus is unchanged
	25: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 25 stops an empty_run read through a tail of a per-unit runner from deciding the run (verify's tailedPerUnit); what WrittenPaths names on the corpus is unchanged
	26: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 26 reads a line on which a guard can end it 0 before its runner has run as hiding the runner's status (runsAround); what WrittenPaths names on the corpus is unchanged
	27: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 27 reads Maven's and Gradle's test runs by their own rows in gateout's table (mvn, also launched as mvnw; gradle, also launched as gradlew); what WrittenPaths names on the corpus is unchanged
	28: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 28 leaves out of a test runner's words the flags that change no verdict (verdictFlags); what WrittenPaths names on the corpus is unchanged
	29: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 29 reads a bare [ or [[ that starts a command as the test it is (bracketTest) and keeps the pass of a per-unit runner behind a time limit that may have fired as no_summary (RunnerLimit); no table or corpus field moves, so it repeats the digest of version 28
	30: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 30 adds CTest's row to gateout's tables (ctest), read by the count line of its summary with the tests it skipped counted from the block that follows it (skipList); it repeats the digest of version 29
	31: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 31 reads any other Bash call's output for a runner's failing summary (gateout.OtherRun), unless its line only shows text (ShowsText); it repeats the digest of version 30
	32: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 32 reads Pest's and php artisan test's runs by one row and swift test's by another (gateout's pest and swift); it repeats the digest of version 31
	33: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 33 names node --test as a test run; it repeats the digest of version 32
	34: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 34 names the run forms of the test, lint and typecheck scripts and reads bun test by its own row; it repeats the digest of version 33
	35: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 35 names the lint, typecheck and scan runs behind a wrapper; it repeats the digest of version 34
	36: "b1d9cc5f26344d614ac11a09134db7c054a63b002d3343ce51be7970207f8639", // RulesVersion 36 adds dotnet test's row to gateout's table (dotnet); it repeats the digest of version 35
	37: "c8995becd34c7fa281bfd7bbfd89898aa8a3201d2915b2e30814b5c55289b781", // RulesVersion 37 names each source in the directory cp, mv and install's -t gives, alone or ending a cluster, where it named the directory as the one file written; leaves a recursive copy incomplete; reads the value of install's -m, -o and -g as no operand; and names zsh's target of `>! file` beside bash's, incomplete where the stage reads its operands by their place; the corpus gains four -t rows, cp -r src dst, install a b -m 755 and four `>!` rows
}

// writeTargetCorpus is the lines writeTargetPins digests, a frozen copy of the
// rows TestWT1 to TestWT13 held when version 10 was made, one or more per
// rule, then the rows a bump's tests added (14: TestRH11's ruff check --fix
// and --fix --diff and its rows for a path that spells the subcommand, and
// TestWT2_'s prettier --write -- -w; 37: TestWT4b_'s to TestWT4d_'s clustered
// -t, recursive copy and trailing option value, and TestWT1b_'s zsh `>!`). A
// row a test gains later is not copied here without a bump.
var writeTargetCorpus = []string{
	"cat a.txt > b.log", "cat a.txt >| b.log", "cat a.txt &> b.log", "cat a.txt 2> err.log", "cat <> a.log",
	"cat a.txt >&2", "cat < a.txt", "cat a.txt > $out", "echo x > a.log", "make > build.log",
	"sed -i -e s/x/y/ a.go", "sed -i s/x/y/ a.go b.go", "sed -i -f fix.sed a.go", "sed -i a.go -e s/x/y/",
	"sed -i '' s/x/y/ a.go", "perl -i -pe s/x/y/ a.go", "perl -pi fix.pl a.go", "gofmt -w a.go b.go",
	"go fmt ./...", "ruff format a.py", "prettier --write a.ts", "black a.py", "gofmt -w --diff a.go",
	"cat a | tee -a a.log", "go test ./... | tee test.log", "cp a.go b.go", "install -m 755 a b",
	"cp -t dir a.go b.go", "cp --target-directory=dir a.go", "cp a.go dir/", "truncate -s 0 a.log",
	"rm -rf", "git checkout -- a.go", "ls | xargs rm", "sudo touch a.go", "/bin/rm a.go",
	"rm $f", "touch {a,b}.go", "rm -- -f.txt", "rm a.go $f", "rm -r a/.", "cat a | tee /dev/null",
	"touch a.go; sed -i s/x/y/ b.go", "touch a.go\nrm b.go", "cp a b 2> err.log", "echo $(touch a.go) > b.log",
	"cd sub && go run gen.go > out.go", "cd a && cd /b && touch x", "cd sub; touch x", "cd ~ && touch x",
	"touch a && cd sub && touch b", "cat curl | cat -o",

	"ruff check --fix a.py", "ruff check --fix --diff a.py",
	"ruff check --fix check", "ruff format check", "ruff check --fix format", "ruff format format",
	"ruff check --fix -- --fix", "prettier --write -- -w",

	"cp -rt dir a b", "mv -vt dir a.go", "install -Dt dir a b", "cp -tdir sub/a.go", "cp -t dir $f a.go",
	"cp -r src dst", "install a b -m 755",
	"cat a.txt >! out.log", "cat a.txt >!out.log", "cp a.go b.go >! out.log", "cat a.txt > ! out.log",
}

// writeTargetDigest digests, for each line of writeTargetCorpus in order, the
// line, its targets and whether they are complete, with runnerListsDigest's
// separators.
func writeTargetDigest() string {
	var b strings.Builder
	for _, cmd := range writeTargetCorpus {
		raw, _ := json.Marshal(map[string]string{"command": cmd})
		targets, complete := WrittenPaths("Bash", raw)
		b.WriteString(strings.Join(append([]string{cmd}, targets...), "\x1f"))
		if complete {
			b.WriteString("\x1fcomplete")
		}
		b.WriteByte('\x1e')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// TestRulesVersion_WriteTargets: a change in how WrittenPaths reads a line
// that moves a target or the complete bit on a corpus line cannot ship
// without a RulesVersion bump, or records written before and after it carry
// the same rules_version and read as named by the same rule. Break: name sed's
// script as a file and leave RulesVersion as it was.
func TestRulesVersion_WriteTargets(t *testing.T) {
	got := writeTargetDigest()
	want, ok := writeTargetPins[RulesVersion]
	if !ok || want != got {
		t.Fatalf("the write-target corpus digests to %s, and RulesVersion %d pins %q: the write-target rule changed without a bump. "+
			"Bump RulesVersion and add its pin here (and the runner-list, write-table, matcher, flag-table, pass-list and location pins).", got, RulesVersion, want)
	}
}

// maskedStagePins is, per RulesVersion, the sha256 of the runner's name and the
// masking stage RunnerName and MaskedBy give the lines of maskedStageCorpus
// (maskedStageDigest). Version 11 is the first to name them (D229). A bump
// that moves a name or a stage on a corpus line adds a pin; a pin is never
// edited, and the corpus grows only with a bump.
var maskedStagePins = map[int]string{
	11: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c",
	12: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 12 added the lint, typecheck and scan runner lists (C8) and reads a hidden runner's printed exit status (PrintedStatus, STATUS-PROBE); this table or corpus is unchanged
	13: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 13 reads a later echo or date stage as one that prints (printOnly, card F2c); no runner name or masking stage moves
	14: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 14 reads ruff check's --fix and --fix-only as writing in place (inPlaceEditors, RH-11); no runner name or masking stage moves
	20: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 20 reads a tox or nox line for the test gate by a runner's summary in its output (1f1cc613); 15 to 19 were bumped with no pin row; no runner name or masking stage moves from 14
	21: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 21 reads a done word after a "before" as no claim (verify's accept, beforeAhead); no runner name or masking stage moves
	22: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 22 reads four more misreads of a done claim as no claim or a loose one (verify's claim reader); no runner name or masking stage moves
	23: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 23 reads a bare -D or --define and the next word as one Maven property (mavenWord); no runner name or masking stage moves
	24: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 24 reads a Maven or Gradle line word by word where the test row's words are not at its front (buildToolRuns) and refuses mvn -version; the corpus has no Maven or Gradle line, so no runner name or masking stage moves
	25: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 25 stops an empty_run read through a tail of a per-unit runner from deciding the run (verify's tailedPerUnit); no runner name or masking stage moves
	26: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 26 reads a line on which a guard can end it 0 before its runner has run as hiding the runner's status (runsAround); no runner name or masking stage moves
	27: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 27 reads Maven's and Gradle's test runs by their own rows in gateout's table (mvn, also launched as mvnw; gradle, also launched as gradlew); no runner name or masking stage moves
	28: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 28 leaves out of a test runner's words the flags that change no verdict (verdictFlags); no runner name or masking stage moves
	29: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 29 reads a bare [ or [[ that starts a command as the test it is (bracketTest) and keeps the pass of a per-unit runner behind a time limit that may have fired as no_summary (RunnerLimit); no table or corpus field moves, so it repeats the digest of version 28
	30: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 30 adds CTest's row to gateout's tables (ctest), read by the count line of its summary with the tests it skipped counted from the block that follows it (skipList); it repeats the digest of version 29
	31: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 31 reads any other Bash call's output for a runner's failing summary (gateout.OtherRun), unless its line only shows text (ShowsText); it repeats the digest of version 30
	32: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 32 reads Pest's and php artisan test's runs by one row and swift test's by another (gateout's pest and swift); it repeats the digest of version 31
	33: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 33 names node --test as a test run; it repeats the digest of version 32
	34: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 34 names the run forms of the test, lint and typecheck scripts and reads bun test by its own row; it repeats the digest of version 33
	35: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 35 names the lint, typecheck and scan runs behind a wrapper; it repeats the digest of version 34
	36: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 36 adds dotnet test's row to gateout's table (dotnet); it repeats the digest of version 35
	37: "0a1f0da24fa3a09fcf11622524c130234015e595a0652d269af0480928c50f0c", // RulesVersion 37 adds mix test's row to gateout's table (mix) and names cp -t's sources and zsh's >! target among the write targets; no runner name or masking stage moves, so it repeats the digest of version 36
}

// maskedStageCorpus is the lines maskedStagePins digests, a frozen copy of the
// rows TestMO1_TheMaskingStageIsNamed and TestMO1_OnlyAPipeIsAMaskingStage
// held when version 11 was made. A row a test gains later is not copied here
// without a bump.
var maskedStageCorpus = []string{
	"python3 -m pytest -q 2>&1 | tail -15", "python3 -m pytest -q | tail", "python3 -u -m pytest -q | tail -n 20",
	"go test ./... 2>&1 | tail -n 5", "go test ./... 2>&1 | tail -5 | tee out.log", "cargo test 2>&1 | tail -20",
	"go test ./... | tee test.log", "go test ./... 2>&1 | cat", "make test |& cat", "go test ./... | tail -n +3",
	"make release 2>&1 | tail", "python3 -m pytest | head -20", "python3 -m pytest | grep -E 'passed|failed'",
	"go test ./... | wc -l", "go test ./... | sort", "go test ./... | cut -c1-80", "go test ./... | sed s/a/b/",
	"go test ./... | tail | head -3", "go test ./... | head -3 | tail", "go test ./... | tail -c 100",
	"go test ./... | tail --bytes=100", "go test ./... | tail -qc 9", "go test ./... | tail somefile",
	"go test ./... | tail -n $N", "go test ./... | tail -n", "go test ./... | cat -n", "go test ./... | cat out.txt",
	"go test ./... | cat -", "(go test ./...) | tail -3", "cd /repo && python3 -m pytest | tail",
	"go test ./... || true", "go test ./...; echo $?", "go test ./... &", "go test ./... && echo ok",
	"set -o pipefail; go test ./... | tail", "echo hi | go test ./...", "zzrunner --canaryarg 2>&1 | tail -5",
}

// maskedStageDigest digests, for each line of maskedStageCorpus in order, the
// line, its runner name and its masking stage (a null as the empty word), with
// runnerListsDigest's separators.
func maskedStageDigest() string {
	word := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	var b strings.Builder
	for _, cmd := range maskedStageCorpus {
		raw, _ := json.Marshal(map[string]string{"command": cmd})
		s := Derive("Bash", raw, []byte("key"))
		b.WriteString(strings.Join([]string{cmd, word(s.RunnerName), word(s.MaskedBy)}, "\x1f"))
		b.WriteByte('\x1e')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// TestRulesVersion_MaskedStage: a change in how a line's runner is named or
// its masking stage is read that moves a name or a stage on a corpus line
// cannot ship without a RulesVersion bump, or records written before and
// after it carry the same rules_version and read as named by the same rule.
// Break: name `tee` as a stage that drops the summary and leave RulesVersion
// as it was; or leave RulesVersion at 10, which has no pin here.
func TestRulesVersion_MaskedStage(t *testing.T) {
	got := maskedStageDigest()
	want, ok := maskedStagePins[RulesVersion]
	if !ok || want != got {
		t.Fatalf("the masked-stage corpus digests to %s, and RulesVersion %d pins %q: the runner name or the masking stage changed without a bump. "+
			"Bump RulesVersion and add its pin here (and the runner-list, write-table, matcher, flag-table, write-target, pass-list and location pins).", got, RulesVersion, want)
	}
}
