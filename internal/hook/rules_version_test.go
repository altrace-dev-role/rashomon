package hook

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
)

// locationPins is, per shape.RulesVersion, the sha256 of the cwd digests the
// hook records for the pairs of locationCorpus (locationDigest). cwd_digest is
// a recorded field decided by a rule -- which leading cd steps are read
// (shape's leadingCd), how they fold onto the payload's cwd (startDirectory),
// and the location of a fold that is not read (shape.UnreadCWDDigest) -- so a
// change to the rule needs a bump as a table change does. A bump adds a pin; a
// pin is never edited, and the corpus grows only with a bump. Version 4's pin
// was computed with version 4's handle.go and shape package, startDirectory
// over DeriveWithDirs's directories, when this test was added.
var locationPins = map[int]string{
	4:  "c0f954e27713c24c174615b33ecffbd571aa3fcc7c61a4594d7682b5670e3740",
	5:  "e22b69da181e207739b0bbb3615684f1e2a02d397d9ce71c37584277dc252c50", // `~` read with the hook's home; an unread fold's location in its own domain, keyed on the payload's cwd and the fold (2026-10-24)
	6:  "e22b69da181e207739b0bbb3615684f1e2a02d397d9ce71c37584277dc252c50", // RulesVersion 6 changed checkOnly, make's -j and the flag-table pins; the cwd rule is unchanged
	7:  "e22b69da181e207739b0bbb3615684f1e2a02d397d9ce71c37584277dc252c50", // RulesVersion 7 changed when a runner's line is whole and perl's -0 cluster; the cwd rule is unchanged
	8:  "e3a671f14c9c1922425e28caa9348428c3e1c9fd51480f579fa5a5ae3e58650f", // `pushd DIR &&` folds as `cd DIR &&` does: `pushd /b && go test ./...` and `cd /a && pushd /b && go test ./...` record /b (2026-10-28)
	9:  "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // a comment ending in a backslash continues nothing: `cd a && # c\` NL `cd b && go test ./...` records a/b, and `# c\` NL `cd a && go test ./...` records a (2026-10-28)
	10: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // RulesVersion 10 named a Bash line's write targets; the cwd rule is unchanged
	11: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // RulesVersion 11 named the runner and the stage that hid its status; the cwd rule is unchanged
	12: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // RulesVersion 12 added the lint, typecheck and scan runner lists and reads a hidden runner's printed exit status (STATUS-PROBE); the cwd rule is unchanged
	13: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 13 reads a later echo or date stage as one that prints (printOnly, card F2c); the cwd rule is unchanged
	14: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 14 reads ruff check's --fix and --fix-only as writing in place (inPlaceEditors, RH-11); the cwd rule is unchanged
	20: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 20 reads a tox or nox line for the test gate by a runner's summary in its output (1f1cc613); 15 to 19 were bumped with no pin row; the cwd rule is as at 14
	21: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 21 reads a done word after a "before" as no claim (verify's accept, beforeAhead); the cwd rule is unchanged
	22: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 22 reads four more misreads of a done claim as no claim or a loose one (verify's claim reader); the cwd rule is unchanged
	23: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 23 reads a bare -D or --define and the next word as one Maven property (mavenWord); the cwd rule is unchanged
	24: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 24 reads a Maven or Gradle line word by word where the test row's words are not at its front (buildToolRuns) and refuses mvn -version; the cwd rule is unchanged: Maven's -f and Gradle's -p are not read (R7, held)
	25: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 25 stops an empty_run read through a tail of a per-unit runner from deciding the run (verify's tailedPerUnit); the cwd rule is unchanged
	26: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 26 reads a line on which a guard can end it 0 before its runner has run as hiding the runner's status (runsAround); the cwd rule is unchanged
	27: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 27 reads Maven's and Gradle's test runs by their own rows in gateout's table (mvn, also launched as mvnw; gradle, also launched as gradlew); the cwd rule is unchanged
	28: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 28 leaves out of a test runner's words the flags that change no verdict (verdictFlags); the cwd rule is unchanged
	29: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 29 reads a bare [ or [[ that starts a command as the test it is (bracketTest) and keeps the pass of a per-unit runner behind a time limit that may have fired as no_summary (RunnerLimit); no table or corpus field moves, so it repeats the digest of version 27
	30: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 30 adds CTest's row to gateout's tables (ctest), read by the count line of its summary with the tests it skipped counted from the block that follows it (skipList); it repeats the digest of version 29
	31: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 31 reads any other Bash call's output for a runner's failing summary (gateout.OtherRun), unless its line only shows text (ShowsText); it repeats the digest of version 30
	32: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 32 reads Pest's and php artisan test's runs by one row and swift test's by another (gateout's pest and swift); it repeats the digest of version 31
	33: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 33 names node --test as a test run; it repeats the digest of version 32
	34: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 34 names the run forms of the test, lint and typecheck scripts and reads bun test by its own row; it repeats the digest of version 33
	35: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 35 names the lint, typecheck and scan runs behind a wrapper; it repeats the digest of version 34
	36: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 36 adds dotnet test's row to gateout's table (dotnet); it repeats the digest of version 35
	37: "b67bdc7531ebeb98a863c1cdada63a92a2b4eac03964a5bc0754100190807057", // shape.RulesVersion 37 adds mix test's row to gateout's table (mix) and names cp -t's sources and zsh's >! target among the write targets; it repeats the digest of version 36
}

// locationCorpus is the (line, payload cwd) pairs locationPins digests, a
// frozen copy: every fold the program search passes and leadingCd does not
// read, the directory options after a runner's words, the named home, the
// fold's bound read and unread, and the pushd lines, from two payload cwds and
// from none.
var locationCorpus = [][2]string{
	{"cd $REPO && go test ./...", "/tmp/project"}, {"cd /tmp; go test ./...", "/tmp/project"},
	{"cd - && go test ./...", "/tmp/project"}, {`cd "/tmp" && go test ./...`, "/tmp/project"},
	{"cd ~/x && go test ./...", "/tmp/project"}, {"cd -P /tmp && go test ./...", "/tmp/project"},
	{"X=1 cd /tmp && go test ./...", "/tmp/project"}, {"cd /a && cd $B && go test ./...", "/tmp/project"},
	{"(cd /tmp && go test ./...)", "/tmp/project"}, {"{ cd /tmp && go test ./...; }", "/tmp/project"},
	{"(cd /tmp && go test ./...) | tail", "/tmp/project"},

	{"make test -C sub", "/tmp/project"}, {"cargo test --manifest-path sub/Cargo.toml", "/tmp/project"},
	{"go test -C sub ./...", "/tmp/project"}, {"npm test --prefix web", "/tmp/project"},

	{"cd /tmp && go test ./...", "/tmp/project"}, {"cd ~/x && go test ./... 2>&1 | tail -20", "/tmp/project"},
	{`cd "$REPO" && go test ./...`, "/tmp/project"}, {"cd ~ && go test ./...", "/tmp/project"},
	{"cd ~user/x && go test ./...", "/tmp/project"}, {"cd ~+/x && go test ./...", "/tmp/project"},
	{"cd ~-/x && go test ./...", "/tmp/project"}, {"cd && go test ./...", "/tmp/project"},
	{"cd sub && cd - && go test ./...", "/tmp/project"}, {"cd /x && cd - && go test ./...", "/tmp/project"},
	{"cd /a && cd ~ && go test ./...", "/tmp/project"}, {"cd ~/x && cd sub && go test ./...", "/tmp/project"},
	{"cd /a && (cd b && go test ./...)", "/tmp/project"}, {"(cd /x); go test ./...", "/tmp/project"},
	{"cd sub && go test ./...", "/tmp/project"}, {"cd .. && go test ./...", "/tmp/project"},
	{"go test ./...", "/tmp/project"}, {"cd /tmp && ls", "/tmp/project"}, {"cd ~/x && ls", "/tmp/project"},
	{"cd /repo\r && ls", "/tmp/project"},
	{strings.Repeat("cd a && ", 64) + "go test ./...", "/tmp/project"},
	{strings.Repeat("cd a && ", 65) + "go test ./...", "/tmp/project"},
	{strings.Repeat("cd $D && ", 65) + "go test ./...", "/tmp/project"},
	{"pushd /b && go test ./...", "/tmp/project"}, {"cd /a && pushd /b && go test ./...", "/tmp/project"},
	{"cd a && # c\\\ncd b && go test ./...", "/tmp/project"}, {"# c\\\ncd a && go test ./...", "/tmp/project"},
	{"cd a && #\\\n cd b && go test ./...", "/tmp/project"},

	{"cd $REPO && go test ./...", "/srv/b"}, {"cd /tmp; go test ./...", "/srv/b"},
	{"cd sub && go test ./...", ""}, {"go test ./...", ""},
}

// locationDigest digests, for each pair of locationCorpus in order, the line,
// the payload cwd and the cwd digest Locate gives them under the key "key" (a
// NUL byte for ""), with the home pinned, since `~` expands with the hook's
// own home.
func locationDigest(t *testing.T) string {
	t.Setenv("HOME", "/home/pin")
	// The pin is the fold's rules, one value on every host. What a corpus
	// path resolves to is the host's (macOS's /tmp is /private/tmp), and the
	// resolving is held by TestCS1_LocateKeysTheDirectoryAsItIsOnDisk.
	old := evalSymlinks
	evalSymlinks = func(p string) (string, error) { return p, nil }
	t.Cleanup(func() { evalSymlinks = old })
	key := []byte("key")
	h := sha256.New()
	for _, c := range locationCorpus {
		in, err := json.Marshal(map[string]string{"command": c[0]})
		if err != nil {
			t.Fatal(err)
		}
		// locate with the cwd as its own physical form: Locate would resolve it
		// with filepath.EvalSymlinks (baseline.Resolve), which the pin above does
		// not cover, so a host where the corpus directory exists would digest
		// another path.
		_, d, _, _ := locate(key, "Bash", in, c[1], c[1])
		if d == "" {
			d = "\x00"
		}
		h.Write([]byte(c[0] + "\x1f" + c[1] + "\x1f" + d + "\x1e"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestRulesVersion_Locations: a change in which leading cd steps are read,
// how they fold, or where an unread fold is recorded, that moves a cwd digest
// on a corpus pair, cannot ship without a shape.RulesVersion bump, or records
// written before and after it carry the same rules_version and read as keyed
// by the same rule. Break: read `cd DIR;`, or join `~` under the cwd, and
// leave the version as it was.
func TestRulesVersion_Locations(t *testing.T) {
	got := locationDigest(t)
	want, ok := locationPins[shape.RulesVersion]
	if !ok || want != got {
		t.Fatalf("the location corpus digests to %s, and RulesVersion %d pins %q: the location rule changed without a bump. "+
			"Bump shape.RulesVersion and add its pin here (and the shape package's runner-list, write-table and matcher pins, and report's pass-list pin).", got, shape.RulesVersion, want)
	}
}
