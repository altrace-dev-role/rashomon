//go:build perf

package perf

// PW1b, the render pair's measurement: what platform.Figures costs a process,
// read in a child of its own (test/perf/figprobe) under the limits the hook
// entries run under, before any hook path calls it. Two logs are read: the
// one pgraph writes for a copy of this checkout, and a generated one of 63
// MiB, a MiB under the 64 MiB a read takes. The test reports and gates
// nothing: it has no budget row, and a person reads its log before Figures
// is wired to a hook.

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	// figRuns is the child processes one reading is taken over.
	figRuns = 5
	// figSyncLimit is the longest this test lets pgraph sync run: the perf
	// step has no -timeout, so go test's ten minutes cover the whole binary.
	figSyncLimit = 4 * time.Minute
	// figLogBytes is the generated log's size, a MiB under the platform
	// package's limit of 64 MiB.
	figLogBytes = 63 << 20
	// figPackages and figSymbols are the generated module's.
	figPackages = 50
	figSymbols  = 50_000
)

// figOffsets are the calls rounds' offsets: in round k, counting from 0,
// symbol i calls symbol i plus figOffsets[k], wrapping past figSymbols. Every
// sum of up to three of them is different, so a symbol with nine callers has
// 219 different callers within three hops, more than the bound's 200 nodes.
// The log reaches its size in the tenth round, so the last two are spare.
var figOffsets = [...]int{1, 4, 13, 32, 71, 124, 218, 375, 572, 744, 1208, 1556}

// figEntry is one name's answer as figprobe prints it.
type figEntry struct {
	Name   string
	Dir    string
	FanIn  figure.Figure
	FanOut figure.Figure
	Reach  figure.Figure
}

// TestPW1b_FiguresIsMeasuredInAChildProcess: platform.Figures on the log of a
// copy of this checkout, with one name, four and twenty (it keeps four), and
// on a generated log of 63 MiB with one and four. Each reading is five child
// processes' peak RSS and wall time, logged with every name's answer, so the
// bound's placeholder numbers can be read against a real log. A call given
// names that answers none fails the test: it read nothing, so its figures
// are not the cost of a read.
func TestPW1b_FiguresIsMeasuredInAChildProcess(t *testing.T) {
	bin := buildFigProbe(t)
	t.Run("this checkout", func(t *testing.T) { figuresOnCheckout(t, bin) })
	t.Run("a log near the limit", func(t *testing.T) { figuresOnGeneratedLog(t, bin) })
}

// buildFigProbe is figprobe built with the release flags, and the path of the
// binary.
func buildFigProbe(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "figprobe")
	build := exec.Command("go", "build", "-tags", "perf", "-trimpath", "-ldflags", "-s -w", "-o", bin, "./test/perf/figprobe")
	build.Dir = root
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building figprobe: %v\n%s", err, out)
	}
	return bin
}

// probeOnce runs figprobe once on repo's log for names, through the reaper,
// and returns its peak RSS in MiB, its wall time in ms and what it answered.
// Where the reaper cannot attribute the reading to the child (the floor) the
// RSS is 0 and why is its reason; the child still ran and answered.
func probeOnce(t *testing.T, bin, repo string, names []string) (rss, ms float64, got []figEntry, why string) {
	t.Helper()
	cmd := exec.Command(bin, repo, strings.Join(names, ","))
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
		t.Fatalf("figprobe on %d names: %v\n%s", len(names), err, errb.String())
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("figprobe printed %q: %v", out.String(), err)
	}
	return rss, ms, got, why
}

// figSeries runs figprobe figRuns times on repo for names, logs the peak RSS
// and wall readings and each name's answer under label, and returns the last
// run's answer.
func figSeries(t *testing.T, label, bin, repo string, names []string) []figEntry {
	t.Helper()
	var peaks, walls []float64
	var floor string
	var got []figEntry
	for attempt := 0; attempt < figRuns; attempt++ {
		rss, ms, entries, why := probeOnce(t, bin, repo, names)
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
	if len(names) > 0 && len(got) == 0 {
		t.Errorf("%s: figprobe answered none of %q, so these readings are not a read of the log", label, names)
	}
	for _, entry := range got {
		t.Logf("%s: %s", label, describeFigures(entry))
	}
	return got
}

// describeFigures is one name's answer as a line of the log.
func describeFigures(entry figEntry) string {
	return fmt.Sprintf("%s in %s: fan-in %s; fan-out %s; reach %s",
		entry.Name, entry.Dir, describeFigure(entry.FanIn), describeFigure(entry.FanOut), describeFigure(entry.Reach))
}

// describeFigure is one figure with every field it holds.
func describeFigure(fig figure.Figure) string {
	return fmt.Sprintf("proven %d, inclusive %d (known %v and %v, truncated %v)",
		fig.Proven, fig.Inclusive, fig.ProvenKnown, fig.InclusiveKnown, fig.Truncated)
}

// figuresOnCheckout syncs a copy of this checkout with pgraph and reads the
// log it wrote. The copy leaves out .git and .pgraph, since pgraph writes
// .pgraph under the root it syncs and this test never writes the checkout.
func figuresOnCheckout(t *testing.T, bin string) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "checkout")
	files := copyCheckout(t, root, repo)
	syncCheckout(t, repo)
	if info, err := os.Stat(filepath.Join(repo, ".pgraph", "pgraph.log")); err == nil {
		t.Logf("copy of the checkout: %d files; the synced log is %d bytes of the 67108864 a read takes", files, info.Size())
	}
	names := figNames(t, repo, 20)
	if len(names) == 0 {
		t.Fatal("the synced log declares no function that a PROVEN call reaches, so there is no name to ask for")
	}
	t.Logf("names picked, most called first: %q", names)
	figSeries(t, "no names (the process's own floor)", bin, repo, nil)
	for _, count := range []int{1, 4, 20} {
		asked := names[:min(count, len(names))]
		figSeries(t, fmt.Sprintf("%d names asked (Figures keeps four)", len(asked)), bin, repo, asked)
	}
}

// copyCheckout copies the regular files of src to dst, without .git and
// .pgraph, and returns how many it copied.
func copyCheckout(t *testing.T, src, dst string) int {
	t.Helper()
	files := 0
	err := filepath.WalkDir(src, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, current)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == ".pgraph" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		body, err := os.ReadFile(current)
		if err != nil {
			return err
		}
		files++
		return os.WriteFile(filepath.Join(dst, rel), body, 0o644)
	})
	if err != nil {
		t.Fatalf("copying the checkout: %v", err)
	}
	return files
}

// syncCheckout builds pgraph as pgraphHookCase does and syncs repo with it,
// stopping it after figSyncLimit, and logs what it printed and how long it
// took.
func syncCheckout(t *testing.T, repo string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "pgraph")
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", bin, "./cmd/pgraph")
	build.Dir = filepath.Join(root, "pgraph")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building pgraph: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, "sync", "-timeout", "10m", repo)
	var printed bytes.Buffer
	cmd.Stdout, cmd.Stderr = &printed, &printed
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatalf("pgraph sync: %v", err)
	}
	guard := time.AfterFunc(figSyncLimit, func() { _ = cmd.Process.Kill() })
	err := cmd.Wait()
	stopped := !guard.Stop()
	t.Logf("pgraph sync of the copy: %s, result %v, stopped by the %s guard %v; it printed:\n%s",
		time.Since(start).Round(time.Millisecond), err, figSyncLimit, stopped, printed.String())
	if err != nil {
		t.Fatal("pgraph sync did not write the log the read needs")
	}
}

// figNames is up to count names from the synced log at repo: the spellings
// of functions the log declares with a PROVEN fact, declares once under that
// spelling, and PROVEN calls reach, the most called first. A name that more
// than two declarations share is left out, since Figures answers none for
// it. A fact is live as the platform package reads it: keyed by its first
// five fields after the sign, a minus sign deleting it. It logs how many
// records the log holds and how many facts are live.
func figNames(t *testing.T, repo string, count int) []string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repo, ".pgraph", "pgraph.log"))
	if err != nil {
		t.Fatalf("the synced log: %v", err)
	}
	live := map[string][]string{}
	records := 0
	for index, line := range strings.Split(string(body), "\n") {
		if index == 0 || line == "" {
			continue
		}
		field := strings.Split(line, "\t")
		if len(field) < 6 {
			continue
		}
		records++
		key := strings.Join(field[1:6], "\t")
		switch field[0] {
		case "+":
			live[key] = field
		case "-":
			delete(live, key)
		}
	}
	t.Logf("the synced log holds %d records, %d of them live facts after the deletions", records, len(live))
	declared := map[string]bool{}
	tails := map[string]int{}
	callers := map[string]map[string]bool{}
	for _, field := range live {
		subject, predicate, object, tier := field[1], field[2], field[3], field[4]
		if tier != "PROVEN" {
			continue
		}
		switch predicate {
		case "declares":
			declared[object] = true
			tails[object[strings.LastIndex(object, ".")+1:]]++
		case "calls":
			if callers[object] == nil {
				callers[object] = map[string]bool{}
			}
			callers[object][subject] = true
		}
	}
	type pick struct {
		name  string
		count int
	}
	var picks []pick
	for object, from := range callers {
		name := object[strings.LastIndex(object, ".")+1:]
		if strings.HasPrefix(object, "func:") && declared[object] && tails[name] == 1 {
			picks = append(picks, pick{name: name, count: len(from)})
		}
	}
	slices.SortFunc(picks, func(first, second pick) int {
		if first.count != second.count {
			return cmp.Compare(second.count, first.count)
		}
		return strings.Compare(first.name, second.name)
	})
	var names []string
	for _, chosen := range picks[:min(count, len(picks))] {
		names = append(names, chosen.name)
	}
	return names
}

// figuresOnGeneratedLog reads a generated log of figLogBytes, with one name
// and with four. Every symbol has nine or ten callers, and every walk from it
// meets the bound's node limit, so each reading is the read of a log that
// fills the limit and a walk that is cut.
func figuresOnGeneratedLog(t *testing.T, bin string) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "generated")
	size, rows := writeGeneratedLog(t, repo)
	t.Logf("generated log: %d bytes (%.2f MiB), %d rows, %d symbols in %d packages", size, float64(size)/(1<<20), rows, figSymbols, figPackages)
	names := []string{"F000001", "F000002", "F000003", "F000004"}
	for _, count := range []int{1, 4} {
		figSeries(t, fmt.Sprintf("generated log, %d names asked", count), bin, repo, names[:count])
	}
}

// writeGeneratedLog makes repo a module as a sync leaves it, with a log of
// figLogBytes: figPackages packages of one file each, figSymbols functions
// declared across them, and then PROVEN calls rows in rounds, one for each
// of figOffsets. The offsets are all different and none is a multiple of
// figSymbols, so every calls fact is distinct and no symbol calls itself,
// and a walk from any symbol meets more than the bound's 200 symbols and is
// cut by the node limit. The last round stops where the log reaches its
// size, in the tenth. The digests and the walk file that vouch for the pair
// are computed from what was written. It returns the log's bytes and rows.
func writeGeneratedLog(t *testing.T, repo string) (size, rows int) {
	t.Helper()
	const module = "example.test/gen"
	const tail = "\tlinux/amd64/cgo=0/tags=\tc1\tgotypes@v2\n"
	pkgName := func(index int) string { return fmt.Sprintf("p%02d", index%figPackages) }
	symbol := func(index int) string {
		return "func:" + module + "/" + pkgName(index) + fmt.Sprintf(".F%06d", index)
	}

	files := map[string]string{"go.mod": "module " + module + "\n\ngo 1.25\n"}
	digests := "pgraph-digests v0\n"
	for index := 0; index < figPackages; index++ {
		name := pkgName(index)
		body := "package " + name + "\n"
		file := name + "/" + name + ".go"
		files[file] = body
		digests += module + "/" + name + "\t" + file + "\t" + sha256Hex([]byte(body)) + "\n"
	}

	logPath := filepath.Join(repo, ".pgraph", "pgraph.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	hash := sha256.New()
	out := bufio.NewWriterSize(io.MultiWriter(logFile, hash), 1<<20)
	header := "pgraph-log v0\n"
	out.WriteString(header)
	size = len(header)
	put := func(row string) bool {
		if size+len(row) > figLogBytes {
			return false
		}
		out.WriteString(row)
		size += len(row)
		rows++
		return true
	}
	for index := 0; index < figSymbols; index++ {
		put("+\tpkg:" + module + "/" + pkgName(index) + "\tdeclares\t" + symbol(index) + "\tPROVEN" + tail)
	}
fill:
	for _, offset := range figOffsets {
		for index := 0; index < figSymbols; index++ {
			if !put("+\t" + symbol(index) + "\tcalls\t" + symbol((index+offset)%figSymbols) + "\tPROVEN" + tail) {
				break fill
			}
		}
	}
	if err := out.Flush(); err != nil {
		t.Fatalf("writing the generated log: %v", err)
	}
	if info, err := os.Stat(logPath); err != nil || info.Size() != int64(size) || size > 64<<20 {
		t.Fatalf("the generated log is %v (%v), want %d bytes and no more than 64 MiB", info, err, size)
	}

	files[".pgraph/pgraph.digests"] = digests
	files[".pgraph/pgraph.walk"] = "pgraph-walk v0\nwalk\t" + sha256Hex([]byte("walk")) +
		"\nlog\t" + hex.EncodeToString(hash.Sum(nil)) + "\ndigests\t" + sha256Hex([]byte(digests)) + "\n"
	writeFixture(t, repo, files)
	return size, rows
}
