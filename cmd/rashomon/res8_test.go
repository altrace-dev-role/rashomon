// Peak RSS is read from the child's Unix rusage (Maxrss), which Windows'
// syscall.Rusage does not have; GOOS=windows go vet ./... failed here.

//go:build !windows

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/test/perf/peakrss"
)

const res8Child = "RASHOMON_RES8_CHILD"

// buildReportStore creates a store at root with n sessions, each one
// declaration naming a transcript whose final assistant message is
// finalBytes long -- enough data that holding every session's transcript at
// once, rather than one at a time, is measurable in peak RSS.
func buildReportStore(t *testing.T, root string, n, finalBytes int) {
	t.Helper()
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	final := strings.Repeat("a", finalBytes)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("res8-%d", i)
		path := filepath.Join(root, "transcripts", id+".jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		lines := []string{
			`{"message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_` + id + `"}]}}`,
			`{"message":{"role":"assistant","content":[{"type":"text","text":"` + final + `"}]}}`,
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := st.AppendDeclaration(store.Declaration{
			Type: "declaration", SchemaVersion: 2, SessionID: id, ToolUseID: "toolu_" + id,
			ToolName: "Bash", TranscriptPath: path, RecordedAtMS: time.Now().UnixMilli(),
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// serialisedRuntime is env plus, on linux, the two runtime settings
// test/perf's measuredEnv takes every Linux peak-RSS reading under:
// GOMAXPROCS=1 and GODEBUG=gcstoptheworld=2. They take out the concurrent
// collector and sweeper, the part of a child's peak that depends on how many
// cores it is given while other test binaries run. They are safe on this
// child because `report` is not a hook entry and has no soft memory limit
// (applyHookRuntimeLimits): beside a limit gcstoptheworld=2 runs a full cycle
// for every new span, and the prompt entry's graph read ran past three
// minutes under it (concurrentGCCases in test/perf/rss_test.go). An ambient
// GODEBUG is replaced for the child, the last duplicate in Env being the one
// os/exec uses. Other platforms are left as they were.
func serialisedRuntime(env []string, goos string) []string {
	if goos != "linux" {
		return env
	}
	return append(append([]string(nil), env...), "GOMAXPROCS=1", "GODEBUG=gcstoptheworld=2")
}

// reportMaxRSS runs `rashomon report --json` over the store at home in a
// child process through reaper, and returns its peak RSS in MiB.
func reportMaxRSS(t *testing.T, reaper *peakrss.Reaper, home string) float64 {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestRES8_ReportPeakHeapStaysFlatAsSessionCountGrows$")
	cmd.Env = serialisedRuntime(append(os.Environ(), res8Child+"=1", "RASHOMON_HOME="+home), runtime.GOOS)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = io.Discard, &out
	rss, err := reaper.Run(cmd)
	if err != nil {
		t.Fatalf("report child: %v\n%s", err, out.String())
	}
	return rss
}

// leastMaxRSS is the least of runs reportMaxRSS readings over the store at
// home. What moves one reading from the next -- how far the heap ran past
// its goal before a collection finished, how much freed memory the scavenger
// had not yet handed back -- only ever adds to a peak, so the least of a few
// is the run's own cost and a one-off spike is not. Retention is in every
// run, so the least still carries it.
func leastMaxRSS(t *testing.T, reaper *peakrss.Reaper, home string, runs int) float64 {
	t.Helper()
	least := reportMaxRSS(t, reaper, home)
	for i := 1; i < runs; i++ {
		least = min(least, reportMaxRSS(t, reaper, home))
	}
	return least
}

// TestRES8_ReportPeakHeapStaysFlatAsSessionCountGrows: a report over 60
// sessions costs what one over 3 does plus the transcript buffers for the
// session Assemble is rendering, and peak RSS does not scale with the store's
// history. Read loading every session's transcript, ID set and final text
// before Assemble renders any of them breaks this: peak RSS there scales with
// the number of sessions.
func TestRES8_ReportPeakHeapStaysFlatAsSessionCountGrows(t *testing.T) {
	if os.Getenv(res8Child) == "1" {
		run([]string{"report", "--json"}, strings.NewReader(""), io.Discard, io.Discard)
		os.Exit(0)
	}
	if testing.Short() {
		t.Skip("runs report in child processes")
	}
	// darwin under -race measures load, not retention (D129): the race
	// detector puts about 30 MiB of shadow under the child (measured
	// 2026-10-28, outside a full run: 44.98 MiB at 3 sessions and 47.38 at
	// 60 with -race, 15.17 and 16.44 without), and macOS compresses idle
	// pages out of resident size when memory is short, so inside a full
	// -race run the 3-session reading fell far enough to fail the bound.
	// linux under -race and darwin without it still catch Read holding
	// every session.
	if runtime.GOOS == "darwin" && raceEnabled {
		t.Skip("darwin under -race: macOS compresses the child's race shadow out of resident size under memory pressure, so the 3-session reading moves by about the bound with load (D129)")
	}
	reaper, err := peakrss.NewReaper(t.TempDir())
	if errors.Is(err, peakrss.ErrUnavailable) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	const finalBytes = 500_000 // 500 KB per session's final assistant message

	// The least of three runs each: one macOS CI run read 27.69 MiB at 60
	// sessions where the others, there and on a laptop, read 16 to 19, with
	// 3 sessions at 13.8 in the same run (job 117905428041). Holding every
	// session would cost about 30 MB more in every run.
	const runs = 3
	fewHome := t.TempDir()
	buildReportStore(t, fewHome, 3, finalBytes)
	few := leastMaxRSS(t, reaper, fewHome, runs)

	manyHome := t.TempDir()
	buildReportStore(t, manyHome, 60, finalBytes)
	many := leastMaxRSS(t, reaper, manyHome, runs)

	t.Logf("report peak RSS, least of %d: %.2f MiB at 3 sessions, %.2f MiB at 60 sessions (500 KB each)", runs, few, many)
	// 60 sessions hold 30 MB of final text against 3 sessions' 1.5 MB if every
	// session is read before any is assembled. Streaming one session at a
	// time costs only the one transcript currently being read and rendered,
	// so the growth bound is far under that 28.5 MB difference; 12 MiB leaves
	// headroom for GC and runner noise without hiding the defect, which this
	// test failed against by over 20 MiB before gather.Build read one session
	// at a time.
	//
	// The bound is unchanged and the readings are not: on linux the child runs
	// under serialisedRuntime. Before that, on GitHub-hosted linux/amd64 runners
	// (CI run 49028138204, three runs each at 262b32df and at aa1e95d9), this
	// growth read 0.80 to 1.67 MiB with the test alone and 2.67 to 11.46 MiB
	// under a full `go test ./...`, the worst 0.54 MiB under the bound. The
	// store was the same in every run, so that spread is the load's.
	growthBound := 12.0
	if many-few > growthBound {
		t.Errorf("60 sessions cost %.2f MiB more than 3 did (500 KB final text each); want under %.1f MiB -- Read is holding every session at once", many-few, growthBound)
	}
}
