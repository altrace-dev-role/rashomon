//go:build perf

package perf

// PW1c, the wiring card's measurement: what platform.Symbols costs a process,
// the read the prompt hook makes, now that each symbol it gives carries a
// fan-in figure. It is read in a child of its own (test/perf/figprobe
// -symbols) under the limits the hook entries run under, on three logs: the
// one pgraph writes for a copy of this checkout, a generated one of 63 MiB, a
// MiB under the 64 MiB a read takes, and a small one whose possible callers
// are in as many packages as the read can hash. The last is the wall time of
// the one cost the figure adds, hashing the packages of possible callers,
// which the 2 s guard of the prompt hook does not bound: it bounds the log
// read, and the hashing is bounded by the platform package's count of 512
// files hashed for one read and by 8 MiB for one file. The test reports and
// gates nothing: it has no budget row, and a person reads its log before one
// is proposed.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/test/perf/peakrss"
)

const (
	// symFileBytes is about the size of each source file of the hashing log. A
	// real package's files are of every size; the worst case the platform
	// package allows, 512 files of 8 MiB, is not generated.
	symFileBytes = 32 << 10
	// symCallersUnder and symCallersPast are the hashing log's numbers of
	// caller packages, with the platform package's count of 512 files hashed
	// for one read: two files are hashed for the declaring package and for
	// the package of the second name, so 510 caller packages reach the count
	// with the last and 511 pass it.
	symCallersUnder = 510
	symCallersPast  = 511
)

// symEntry is one symbol as figprobe -symbols prints it.
type symEntry struct {
	Name           string
	Dir            string
	Callers        int
	CallerPackages int
	FanIn          figure.Figure
}

// TestPW1c_SymbolsIsMeasuredInAChildProcess: platform.Symbols on the log of a
// copy of this checkout with one name and with four, on a generated log of 63
// MiB with one and four, and on a log whose possible callers are in 510 and
// in 511 packages. Each reading is five child processes' peak RSS and wall
// time, logged with every symbol's answer. A reading whose answer does not
// hold what its log was made to give fails the test: it is not a read of what
// the label says.
func TestPW1c_SymbolsIsMeasuredInAChildProcess(t *testing.T) {
	bin := buildFigProbe(t)
	t.Run("this checkout", func(t *testing.T) { symbolsOnCheckout(t, bin) })
	t.Run("a log near the limit", func(t *testing.T) { symbolsOnGeneratedLog(t, bin) })
	t.Run("the hashed count near its limit", func(t *testing.T) { symbolsNearTheHashCount(t, bin) })
}

// symProbeOnce runs figprobe -symbols once on repo's log for names, through
// the reaper, and returns its peak RSS in MiB, its wall time in ms and what it
// answered. Where the reaper cannot attribute the reading to the child (the
// floor) the RSS is 0 and why is its reason; the child still ran and answered.
func symProbeOnce(t *testing.T, bin, repo string, names []string) (rss, ms float64, got []symEntry, why string) {
	t.Helper()
	cmd := exec.Command(bin, "-symbols", repo, strings.Join(names, ","))
	cmd.Env = measuredEnv(append(os.Environ(), concurrentGCEnv), runtime.GOOS)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	start := time.Now()
	rss, err := reaper.Run(cmd)
	ms = float64(time.Since(start).Microseconds()) / 1000
	if errors.Is(err, peakrss.ErrUnavailable) {
		t.Skip(err)
	}
	if notAttributable, reason := floorOutcome(err); notAttributable {
		why, err = reason, nil
	}
	if err != nil {
		t.Fatalf("figprobe -symbols on %d names: %v\n%s", len(names), err, errb.String())
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("figprobe -symbols printed %q: %v", out.String(), err)
	}
	return rss, ms, got, why
}

// symSeries runs figprobe -symbols figRuns times on repo for names, logs the
// peak RSS and wall readings and each symbol's answer under label, and fails
// the test where premise, given the last run's answer, names a reason: the
// answer is not the read the label says. It returns that answer.
func symSeries(t *testing.T, label, bin, repo string, names []string, premise func([]symEntry) string) []symEntry {
	t.Helper()
	var peaks, walls []float64
	var floor string
	var got []symEntry
	for attempt := 0; attempt < figRuns; attempt++ {
		rss, ms, entries, why := symProbeOnce(t, bin, repo, names)
		peaks, walls, got = append(peaks, rss), append(walls, ms), entries
		if why != "" {
			floor = why
		}
	}
	medianWall, _ := Median(walls)
	if floor != "" {
		t.Logf("%s: %d runs, one at least below the reaper's floor (%s); wall ms median %.1f, max %.1f",
			label, figRuns, floor, medianWall, slices.Max(walls))
	} else {
		medianPeak, _ := Median(peaks)
		t.Logf("%s: peak RSS MiB %.2f, median %.2f, max %.2f; wall ms median %.1f, max %.1f",
			label, peaks, medianPeak, slices.Max(peaks), medianWall, slices.Max(walls))
	}
	if reason := premise(got); reason != "" {
		t.Errorf("%s: %s, so these readings are not the read this test measures", label, reason)
	}
	for _, entry := range got {
		t.Logf("%s: %s", label, describeSymbol(entry))
	}
	return got
}

// describeSymbol is one symbol's answer as a line of the log.
func describeSymbol(entry symEntry) string {
	return fmt.Sprintf("%s in %s: %d callers in %d packages; fan-in %s",
		entry.Name, entry.Dir, entry.Callers, entry.CallerPackages, describeFigure(entry.FanIn))
}

// anyAnswer is the premise of a read that is asked for no name: it holds
// nothing to check, and the child still ran.
func anyAnswer([]symEntry) string { return "" }

// knownInclusive is the premise of a read of a log whose callers are all in
// packages the digests vouch for: the answer holds a symbol whose inclusive
// fan-in is known, so the child read the log, found a symbol and made its
// figure.
func knownInclusive(got []symEntry) string {
	if slices.ContainsFunc(got, func(entry symEntry) bool { return entry.FanIn.InclusiveKnown }) {
		return ""
	}
	return fmt.Sprintf("the answer holds no symbol with a known inclusive fan-in (%d symbols)", len(got))
}

// hashingPremise is the premise of a read of the hashing log: Target and
// Ordinary are both given, Ordinary's figure is known whatever the count, and
// Target's inclusive figure is known where wantKnown is set and the zero
// figure where it is not.
func hashingPremise(wantKnown bool) func([]symEntry) string {
	return func(got []symEntry) string {
		var target, ordinary *symEntry
		for index := range got {
			switch got[index].Name {
			case "Target":
				target = &got[index]
			case "Ordinary":
				ordinary = &got[index]
			}
		}
		switch {
		case target == nil || ordinary == nil:
			return fmt.Sprintf("the answer lacks Target or Ordinary (%d symbols)", len(got))
		case target.FanIn.InclusiveKnown != wantKnown:
			return fmt.Sprintf("Target's inclusive fan-in is known: %v, want %v", target.FanIn.InclusiveKnown, wantKnown)
		case !ordinary.FanIn.InclusiveKnown:
			return "Ordinary's inclusive fan-in is unknown"
		}
		return ""
	}
}

// symbolsOnCheckout syncs a copy of this checkout with pgraph, as
// figuresOnCheckout does, and reads the symbols of the names it picks.
func symbolsOnCheckout(t *testing.T, bin string) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "checkout")
	files := copyCheckout(t, root, repo)
	syncCheckout(t, repo)
	if info, err := os.Stat(filepath.Join(repo, ".pgraph", "pgraph.log")); err == nil {
		t.Logf("copy of the checkout: %d files; the synced log is %d bytes of the 67108864 a read takes", files, info.Size())
	}
	names := figNames(t, repo, 4)
	if len(names) == 0 {
		t.Fatal("the synced log declares no function that a PROVEN call reaches, so there is no name to ask for")
	}
	t.Logf("names picked, most called first: %q", names)
	symSeries(t, "Symbols, no names (the process's own floor)", bin, repo, nil, anyAnswer)
	for _, count := range []int{1, 4} {
		asked := names[:min(count, len(names))]
		symSeries(t, fmt.Sprintf("Symbols, %d names asked", len(asked)), bin, repo, asked, knownInclusive)
	}
}

// symbolsOnGeneratedLog reads the symbols of a generated log of figLogBytes,
// with one name and with four, the log of figuresOnGeneratedLog.
func symbolsOnGeneratedLog(t *testing.T, bin string) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "generated")
	size, rows := writeGeneratedLog(t, repo)
	t.Logf("generated log: %d bytes (%.2f MiB), %d rows, %d symbols in %d packages", size, float64(size)/(1<<20), rows, figSymbols, figPackages)
	names := []string{"F000001", "F000002", "F000003", "F000004"}
	for _, count := range []int{1, 4} {
		symSeries(t, fmt.Sprintf("Symbols, generated log, %d names asked", count), bin, repo, names[:count], knownInclusive)
	}
}

// symbolsNearTheHashCount reads the symbols of the hashing log with symCallersUnder
// and with symCallersPast caller packages: the read that hashes as many files as
// the platform package allows, and the one that is cut by it. It is the wall
// time of the hashing that the 2 s guard of the prompt hook does not bound.
func symbolsNearTheHashCount(t *testing.T, bin string) {
	t.Helper()
	for _, tc := range []struct {
		label   string
		callers int
		known   bool
	}{
		{"caller packages up to the count", symCallersUnder, true},
		{"caller packages one past the count", symCallersPast, false},
	} {
		repo := filepath.Join(t.TempDir(), "hashing")
		packages := writeHashingLog(t, repo, tc.callers)
		t.Logf("%s: %d packages of one file of about %d bytes each; a read hashes at most 512 files", tc.label, packages, symFileBytes)
		symSeries(t, "Symbols, "+tc.label, bin, repo, []string{"Target", "Ordinary"}, hashingPremise(tc.known))
	}
}

// writeHashingLog makes repo a module as a sync leaves it, of a declaring
// package d, a package q and callers packages p000 and on, each of one file of
// about symFileBytes, and a log of two declares rows, Target in d and
// Ordinary in q, and one may-call row from each caller package to Target. The
// digests and the walk file that vouch for the pair are computed from what was
// written. It returns how many packages it wrote.
func writeHashingLog(t *testing.T, repo string, callers int) int {
	t.Helper()
	const module = "example.test/hash"
	const tail = "\tlinux/amd64/cgo=0/tags=\tc1\tgotypes@v2\n"
	packages := []string{"d", "q"}
	for index := 0; index < callers; index++ {
		packages = append(packages, fmt.Sprintf("p%03d", index))
	}
	files := map[string]string{"go.mod": "module " + module + "\n\ngo 1.25\n"}
	digests := "pgraph-digests v0\n"
	for _, name := range packages {
		body := "package " + name + "\n" + strings.Repeat("// padding of a source file, one line\n", symFileBytes/38)
		file := name + "/" + name + ".go"
		files[file] = body
		digests += module + "/" + name + "\t" + file + "\t" + sha256Hex([]byte(body)) + "\n"
	}
	log := "pgraph-log v0\n" +
		"+\tpkg:" + module + "/d\tdeclares\tfunc:" + module + "/d.Target\tPROVEN" + tail +
		"+\tpkg:" + module + "/q\tdeclares\tfunc:" + module + "/q.Ordinary\tPROVEN" + tail
	for _, name := range packages[2:] {
		log += "+\tfunc:" + module + "/" + name + ".C\tmay-call\tfunc:" + module + "/d.Target\tALGORITHMIC" + tail
	}
	files[".pgraph/pgraph.log"] = log
	files[".pgraph/pgraph.digests"] = digests
	files[".pgraph/pgraph.walk"] = "pgraph-walk v0\nwalk\t" + sha256Hex([]byte("walk")) +
		"\nlog\t" + sha256Hex([]byte(log)) + "\ndigests\t" + sha256Hex([]byte(digests)) + "\n"
	writeFixture(t, repo, files)
	return len(packages)
}
