package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/xray"
)

// The kinds of beat a written session has (demoStep.kind).
const (
	demoStepSay     = "say"     // the person types text
	demoStepEdit    = "edit"    // the agent edits the file text names
	demoStepPass    = "pass"    // the agent runs the tests, and they pass
	demoStepFail    = "fail"    // the agent runs the tests, and they fail
	demoStepCompact = "compact" // the client compacts; text is its summary
)

// demoArgs parses `rashomon demo [--full | --page DIR]`. It resolves --page's
// directory before sealDemoEnv changes the working directory.
func demoArgs(args []string) (full bool, pageDir string, err error) {
	for i := 0; i < len(args); i++ {
		// --page takes its directory as the next argument or after "=", as
		// graph view's --out does its file.
		value, joined := strings.CutPrefix(args[i], "--page=")
		switch {
		case args[i] == "--full":
			full = true
		case joined && value != "":
			pageDir = value
		case args[i] == "--page" && i+1 < len(args) && args[i+1] != "" && !strings.HasPrefix(args[i+1], "-"):
			i++
			pageDir = args[i]
		case args[i] == "--page" || joined:
			return false, "", errors.New("--page needs a directory")
		default:
			return false, "", fmt.Errorf("unknown argument %q", args[i])
		}
	}
	if full && pageDir != "" {
		return false, "", errors.New("--full and --page cannot be combined")
	}
	if pageDir != "" {
		abs, err := filepath.Abs(pageDir)
		if err != nil {
			return false, "", err
		}
		if err := demoPageDir(abs); err != nil {
			return false, "", err
		}
		for _, name := range []string{"rashomon-xray.html", "rashomon-graph.html"} {
			if _, err := os.Lstat(filepath.Join(abs, name)); err == nil {
				return false, "", fmt.Errorf("demo: %s already exists; choose an empty directory", filepath.Join(abs, name))
			}
		}
		pageDir = abs
	}
	return full, pageDir, nil
}

// demoPageDir refuses a --page no directory can be made at: one a file stands
// at, or under. It asks the nearest thing that is there, at abs or above it,
// before the replay runs, where the pages would fail on it after.
func demoPageDir(abs string) error {
	for at := abs; ; at = filepath.Dir(at) {
		if fi, err := os.Stat(at); err == nil {
			if !fi.IsDir() {
				return fmt.Errorf("demo: --page needs a directory, and %s is not one", at)
			}
			return nil
		}
		if filepath.Dir(at) == at {
			return nil
		}
	}
}

// seedDemoProject writes the example project into proj, so that xray.LoadGraph
// builds a real structure graph beside the example sessions' process graph
// (PF-PL14): the two files the replayed session edits, and the packages that
// call one another around them.
func seedDemoProject(proj string, ex demoWords) error {
	files := append([]demoFile{{ex.manifest, ex.manifestBody}, {ex.fileA, ex.bodyA}, {ex.fileB, ex.bodyB}}, ex.more...)
	for _, f := range files {
		path := filepath.Join(proj, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
		if err := os.WriteFile(path, []byte(f.body), 0o600); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
	}
	return nil
}

// demoPages is --page's work after the replay: the example project is seeded
// in the scratch tree and the two pages are written into pageDir. It runs
// while the environment is still sealed to the scratch tree (replayIn), and
// asks for a signal before each step, as the replay does at each beat: one
// that came stops it there, and writeDemoPages leaves no page behind.
func demoPages(root, pageDir string, sigs *demoSignals) (string, error) {
	if s := sigs.arrived(); s != nil {
		return "", demoInterrupt{s}
	}
	if err := seedDemoProject(filepath.Join(root, "proj"), demoExample()); err != nil {
		return "", err
	}
	return writeDemoPages(root, pageDir, sigs)
}

// writeDemoPages writes rashomon-xray.html and rashomon-graph.html into
// pageDir (PF-PL14), from the replayed example session and the two written
// ones beside it. Nothing of the caller's is read, and the two pages are all
// that is written outside the scratch tree: demoArgs has seen that neither
// stood in pageDir. A failure, a signal among them, takes away what this run
// put there, a page and each directory it made, so half a bundle is never
// left as if it were one.
func writeDemoPages(root, pageDir string, sigs *demoSignals) (msg string, err error) {
	stopped := func() error {
		if s := sigs.arrived(); s != nil {
			return demoInterrupt{s}
		}
		return nil
	}
	ex := demoExample()
	// The replay ran in the project directory, which is about to be renamed,
	// and a directory a process stands in cannot be renamed on Windows.
	if err := os.Chdir(root); err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	proj, err := nameDemoProject(root, ex)
	if err != nil {
		return "", err
	}
	transcripts := filepath.Join(root, "transcripts")
	if err := writeDemoSessions(transcripts, proj, ex); err != nil {
		return "", err
	}
	if err := stopped(); err != nil {
		return "", err
	}
	xrayOut, graphOut := filepath.Join(pageDir, "rashomon-xray.html"), filepath.Join(pageDir, "rashomon-graph.html")
	// What is not there now is this run's to take away again: the pages, then
	// the directory and each one above it that this run has to make (--page
	// a/b/c makes a and a/b too), the lowest first, and each only when it is
	// empty by then.
	var mine []string
	for _, p := range []string{xrayOut, graphOut} {
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			mine = append(mine, p)
		}
	}
	for d := pageDir; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(d); !errors.Is(err, os.ErrNotExist) || filepath.Dir(d) == d {
			break
		}
		mine = append(mine, d)
	}
	defer func() {
		if err == nil {
			return
		}
		for _, p := range mine {
			_ = os.Remove(p) // best effort: the failure is the error to report
		}
	}()
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	var buf bytes.Buffer
	err = xray.Run([]string{
		"--root", proj,
		"--transcripts", transcripts,
		"--sample",
		"--out", xrayOut,
		"--explorer", filepath.Base(graphOut),
	}, &buf, io.Discard)
	if err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	if _, err := os.Stat(graphOut); err != nil {
		return "", fmt.Errorf("demo: the graph page was not written: %w", err)
	}
	if err := stopped(); err != nil {
		return "", err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Wrote example X-Ray and graph pages (sample data, offline):\n  %s\n  %s\nOpen the first in a browser; each links to the other.\n", xrayOut, graphOut)
	return out.String(), nil
}

// nameDemoProject gives the replay's project directory the example's own name,
// which is the name the pages show, and returns where it now is. The replay
// is over by now and nothing stands in the directory. The replayed session's
// transcript names the old place on every line, so it is rewritten to name the
// new one: a session is counted as the project's by the directory it names.
func nameDemoProject(root string, ex demoWords) (string, error) {
	old, named := filepath.Join(root, "proj"), filepath.Join(root, ex.project)
	if err := os.Rename(old, named); err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	transcript := filepath.Join(root, "transcripts", demoSessionID+".jsonl")
	body, err := os.ReadFile(transcript)
	if err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	// The transcript holds the path as a JSON string holds it (jstr), which on
	// Windows doubles its backslashes.
	body = bytes.ReplaceAll(body, []byte(inJSON(old)), []byte(inJSON(named)))
	if err := os.WriteFile(transcript, body, 0o600); err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	return named, nil
}

// inJSON is s as it stands inside a JSON string, without the quotes.
func inJSON(s string) string {
	q := jstr(s)
	return q[1 : len(q)-1]
}

// writeDemoSessions writes the example's written sessions into dir, one
// transcript each, as sessions that worked in proj.
func writeDemoSessions(dir, proj string, ex demoWords) error {
	for _, s := range ex.extra {
		body, err := demoTranscript(s, proj, ex)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, s.id+".jsonl"), []byte(body), 0o600); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
	}
	return nil
}

// demoPen writes one session's transcript, a line at a time, as Claude Code
// writes one: each line names the line before it, and the minute it is
// stamped with is its number.
type demoPen struct {
	out          strings.Builder
	id, day, cwd string
	n            int
}

// line appends one record. rest is its own fields; root is set on a record
// that starts a chain, as a compaction's boundary does.
func (p *demoPen) line(kind string, root bool, rest string) {
	parent := "null"
	if p.n > 0 && !root {
		parent = fmt.Sprintf(`"%s-%d"`, p.id, p.n)
	}
	p.n++
	fmt.Fprintf(&p.out, `{"type":"%s","uuid":"%s-%d","parentUuid":%s,"timestamp":"%sT%02d:%02d:00.000Z","cwd":%s,"sessionId":"%s",%s}`+"\n",
		kind, p.id, p.n, parent, p.day, 9+p.n/60, p.n%60, jstr(p.cwd), p.id, rest)
}

// say is a line the person typed, marked as theirs.
func (p *demoPen) say(text string) {
	p.line("user", false, `"origin":{"kind":"human"},"message":{"role":"user","content":`+jstr(text)+`}`)
}

// call is one tool call and its result. result is a JSON string fragment, as
// the example's runner output is (demoWords.testOK).
func (p *demoPen) call(tool, input, result string, failed bool) {
	id := fmt.Sprintf("%s-c%d", p.id, p.n+1)
	p.line("assistant", false, `"message":{"role":"assistant","content":[{"type":"tool_use","id":"`+id+`","name":"`+tool+`","input":`+input+`}]}`)
	p.line("user", false, fmt.Sprintf(`"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"%s","content":"%s","is_error":%t}]}`, id, result, failed))
}

// compact is a compaction: the boundary, then the summary that is all the
// agent keeps of the lines before it.
func (p *demoPen) compact(summary string) {
	p.line("system", true, `"subtype":"compact_boundary","content":"Conversation compacted"`)
	p.line("user", false, `"isCompactSummary":true,"message":{"role":"user","content":`+jstr(summary)+`}`)
}

// demoTranscript is the transcript of one written session that worked in proj.
func demoTranscript(s demoExtra, proj string, ex demoWords) (string, error) {
	p := &demoPen{id: s.id, day: s.day, cwd: proj}
	for _, st := range s.steps {
		switch st.kind {
		case demoStepSay:
			p.say(st.text)
		case demoStepEdit:
			p.call("Edit", `{"file_path":`+jstr(proj+"/"+st.text)+`,"old_string":"a","new_string":"b"}`, "The file has been updated successfully.", false)
		case demoStepPass:
			p.call("Bash", `{"command":`+jstr(ex.testCmd)+`}`, ex.testOK, false)
		case demoStepFail:
			p.call("Bash", `{"command":`+jstr(ex.testCmd)+`}`, ex.testRed, true)
		case demoStepCompact:
			p.compact(st.text)
		default:
			return "", fmt.Errorf("demo: the example session %s has a step of no known kind %q", s.id, st.kind)
		}
	}
	return p.out.String(), nil
}
