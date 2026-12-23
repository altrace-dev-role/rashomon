//go:build !windows

package mutation

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A directory under the root with a go.mod of its own is another module, so
// the root's `./...` stops at it: the root's vet, its tests, the mutation
// sweep and the rubric tools never read it. Where its module path sits under
// the root's it may import the root's internal packages, and a root change
// can then break it with every root check green. Each such module has a CI
// job of its own, read here the way TestDEL17_EveryJobHasATimeout reads the
// workflows: by its lines.

// nestedModules is the directory of each go.mod under root whose module path
// is the root's followed by a slash, slash-separated and sorted. A testdata
// or vendor directory and one whose name starts with a dot or an underscore
// are not walked, as the go tool does not walk them, and a fixture's go.mod
// elsewhere names a module of another path.
func nestedModules(t *testing.T, root string) []string {
	t.Helper()
	modPath := func(file string) string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`(?m)^module\s+(\S+)`).FindSubmatch(b)
		if m == nil {
			t.Fatalf("%s: no module line", file)
		}
		return string(m[1])
	}
	own := modPath(filepath.Join(root, "go.mod"))
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if p != root && (n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "go.mod" || filepath.Dir(p) == root {
			return nil
		}
		if strings.HasPrefix(modPath(p), own+"/") {
			rel, err := filepath.Rel(root, filepath.Dir(p))
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// moduleJobs is the lines of each job of doc that runs in dir: one whose
// defaults give its run steps that working directory.
func moduleJobs(doc, dir string) []string {
	i := strings.Index(doc, "\njobs:\n")
	if i < 0 {
		return nil
	}
	body := doc[i+len("\njobs:"):]
	keys := regexp.MustCompile(`\n  [a-z0-9-]+:\n`).FindAllStringIndex(body, -1)
	var out []string
	for n, k := range keys {
		end := len(body)
		if n+1 < len(keys) {
			end = keys[n+1][0] + 1
		}
		job := body[k[0]+1 : end]
		if strings.Contains(job, "\n    defaults:\n      run:\n        working-directory: "+dir+"\n") {
			out = append(out, job)
		}
	}
	return out
}

// runLines is the command of each one-line run step of a job.
func runLines(job string) []string {
	var out []string
	for _, ln := range strings.Split(job, "\n") {
		if cmd, ok := strings.CutPrefix(strings.TrimSpace(ln), "run: "); ok {
			out = append(out, strings.TrimSpace(cmd))
		}
	}
	return out
}

// moduleJobProblems is what the one job of dir lacks, in words: the job
// itself, or one of the three steps. The format step lists files, so it is
// the step only where an empty list is required of it; the test step is one
// that runs every package and takes no cached result.
func moduleJobProblems(doc, dir string) []string {
	jobs := moduleJobs(doc, dir)
	if len(jobs) != 1 {
		return []string{"want one job whose run steps have working-directory " + dir + ", found " + strconv.Itoa(len(jobs))}
	}
	var fmtStep, vet, test bool
	for _, cmd := range runLines(jobs[0]) {
		words := strings.Fields(cmd)
		switch {
		case cmd == `test -z "$(gofmt -l .)"`:
			fmtStep = true
		case cmd == "go vet ./...":
			vet = true
		case len(words) > 2 && words[0] == "go" && words[1] == "test" &&
			words[len(words)-1] == "./..." && slices.Contains(words, "-count=1"):
			test = true
		}
	}
	var probs []string
	for _, c := range []struct {
		ok   bool
		what string
	}{
		{fmtStep, `no step runs test -z "$(gofmt -l .)"`},
		{vet, "no step runs go vet ./..."},
		{test, "no step runs go test -count=1 over ./..."},
	} {
		if !c.ok {
			probs = append(probs, "the job in "+dir+": "+c.what)
		}
	}
	return probs
}

// TestMOD1_EachModuleUnderTheRootHasACIJobOfItsOwn: enterprise/ and pgraph/
// are the two today, and each has one job that formats, vets and tests it in
// its own directory. A third module fails here until it has one too.
func TestMOD1_EachModuleUnderTheRootHasACIJobOfItsOwn(t *testing.T) {
	doc := ciWorkflow(t)
	mods := nestedModules(t, moduleRoot(t))
	for _, want := range []string{"enterprise", "pgraph"} {
		if !slices.Contains(mods, want) {
			t.Errorf("the walk found no module in %s (found %q): it would pass with nothing checked", want, mods)
		}
	}
	for _, m := range mods {
		for _, p := range moduleJobProblems(doc, m) {
			t.Errorf("ci.yaml: %s", p)
		}
	}
}

// TestMOD1b_TheJobReaderFailsClosed: the real tree cannot show a red, so
// these documents are the only ones the reader is seen to refuse.
func TestMOD1b_TheJobReaderFailsClosed(t *testing.T) {
	const head = "name: CI\n\njobs:\n  test:\n    timeout-minutes: 5\n    steps:\n      - run: go test ./...\n"
	job := func(dir string, runs ...string) string {
		s := "  mod:\n    timeout-minutes: 5\n    defaults:\n      run:\n        working-directory: " + dir + "\n    steps:\n"
		for _, r := range runs {
			s += "      - name: a step\n        run: " + r + "\n"
		}
		return s
	}
	const gofmt, vet, test = `test -z "$(gofmt -l .)"`, "go vet ./...", "go test -race -count=1 ./..."
	for _, c := range []struct {
		name, doc string
		want      int
	}{
		{"the three steps", head + job("m", gofmt, vet, test), 0},
		{"no job in the directory", head + job("other", gofmt, vet, test), 1},
		{"the root job's steps do not count", head, 1},
		{"two jobs in one directory", head + job("m", gofmt, vet, test) + strings.Replace(job("m", gofmt, vet, test), "  mod:", "  mod-2:", 1), 1},
		{"no test step", head + job("m", gofmt, vet), 1},
		{"no vet step", head + job("m", gofmt, test), 1},
		{"a listing that fails nothing", head + job("m", "gofmt -l .", vet, test), 1},
		{"a test of one package", head + job("m", gofmt, vet, "go test -count=1 ./studio"), 1},
		{"a test that may be cached", head + job("m", gofmt, vet, "go test ./..."), 1},
		{"a step in a comment", head + job("m", gofmt, vet) + "      # run: " + test + "\n", 1},
		{"nothing but the directory", head + job("m"), 3},
	} {
		if got := moduleJobProblems(c.doc, "m"); len(got) != c.want {
			t.Errorf("%s: %d problems, want %d: %q", c.name, len(got), c.want, got)
		}
	}
}
