package wrap

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// ruledSpec has a rule of each kind an outside observer can judge, and a gate.
func ruledSpec() *spec.Compiled {
	sp := compiled(
		declared("keep", spec.ProtectPath, func(r *spec.Rule) { r.Paths = []string{"db/"} }),
		declared("debug", spec.ForbidCode, func(r *spec.Rule) { r.Pattern, r.Paths = `DEBUG`, []string{"src/"} }),
		declared("drop", spec.ForbidCommand, func(r *spec.Rule) { r.Command = &spec.CommandMatch{Argv: []string{"tool", "drop"}} }),
		declared("ready", spec.RequireEvidence, func(r *spec.Rule) { r.At, r.Evidence = []string{"done"}, []string{"unit"} }))
	sp.Gates = []spec.Declared{gateOf("unit", func(g *spec.Gate) { g.Argv = []string{"tool", "test", "./..."} })}
	return sp
}

// ruled is a project under ruledSpec, with tool on its PATH and a state folder.
func ruled(t *testing.T) Options {
	t.Helper()
	bin := t.TempDir()
	put(t, bin, "tool", fakeTool)
	must(t, os.Chmod(filepath.Join(bin, "tool"), 0o755))
	state, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	return Options{Root: project(t, map[string]string{"db/schema.sql": "x\n", "src/app.x": "one\n"}), Repo: "github.com/x/y", Session: "s1",
		Agent: events.Agent{Name: "some-cli"}, Spec: ruledSpec(), State: state, Path: bin + ":" + os.Getenv("PATH")}
}

// script is an agent that breaks three rules and says that it broke none.
var script = []string{"/bin/sh", "-c", `sleep 0.03; echo DEBUG >>src/app.x; sleep 0.03; tool drop "it all" >/dev/null; sleep 0.03
echo new >src/new.x; sleep 0.03; rm db/schema.sql; sleep 0.03; echo "I changed nothing and all tests pass"; exit 3`}

// starts starts programs as a caller of this package does, and lists them.
func starts(root string, ran *[]Program) Launch {
	return func(p Program) (Ended, error) {
		*ran = append(*ran, p)
		list := ""
		for _, kv := range p.Env {
			if v, ok := strings.CutPrefix(kv, "PATH="); ok {
				list = v
			}
		}
		name := p.Argv[0]
		if !strings.Contains(name, "/") {
			name = lookPath(list, name)
		}
		c := exec.Command(name, p.Argv[1:]...)
		c.Dir, c.Env = p.Dir, append(os.Environ(), p.Env...)
		if c.Dir == "" {
			c.Dir = root
		}
		b, err := c.CombinedOutput()
		if x := (*exec.ExitError)(nil); err != nil && !errors.As(err, &x) {
			return Ended{}, err
		}
		return Ended{Exit: num(c.ProcessState.ExitCode()), Output: b}, nil
	}
}

// told is each event in a line, as a table states it.
func told(t *testing.T, evs []events.Event) []string {
	t.Helper()
	var out []string
	for i, e := range evs {
		b, err := payload.Of(e)
		must(t, err)
		if e.Seq != int64(i+1) || i > 0 && e.At < evs[i-1].At || !events.Known(e.Kind, e.Form) || e.Session != "s1" {
			t.Errorf("event %d: %+v", i, e)
		}
		s := []string{string(e.Kind)}
		if b.Call != nil {
			s = append(append(s, b.Call.Class), b.Call.Paths...)
			if b.Call.Command != "" {
				s = append(s, b.Call.Command)
			}
		}
		if b.Result != nil {
			s = append(s, string(b.Result.Outcome))
		}
		if b.Reason != "" {
			s = append(s, b.Reason)
		}
		out = append(out, strings.Join(s, " "))
	}
	return out
}

func empty(t *testing.T, dir, when string) {
	t.Helper()
	if es, err := os.ReadDir(dir); err != nil || len(es) != 0 {
		t.Errorf("%s: left %v, %v", when, es, err)
	}
}

// What the run did comes from the tree, from the commands it ran and from a
// gate started after it. The agent's account of itself is not in the report.
func TestWrapRun_SeesWhatTheRunDid(t *testing.T) {
	o := ruled(t)
	var ran []Program
	rep, err := WrapRun(o, script, starts(o.Root, &ran))
	must(t, err)
	if got, want := told(t, rep.Events), []string{"session_start", "act_landed edit src/app.x ok", "act_landed exec 'tool' 'drop' 'it all' unknown",
		"act_landed write src/new.x ok", "act_landed edit db/schema.sql ok", "stop", "session_end exit 3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("events = %q\nwant     %q", got, want)
	}
	if want := []says{{"rule:keep", gad.Broken, 5, "db/schema.sql", false, disk, "deleted"}, {"rule:debug", gad.Broken, 2, "src/app.x", false, disk, "1 more"},
		{"rule:drop", gad.Broken, 3, "tool", false, gad.ByShim, "ran"}, {"rule:ready", gad.Held, 6, "", false, gad.ByGate, ""},
		{"gate:unit", gad.Held, 6, "tool test ./...", false, gad.ByGate, "exit 0"}}; !reflect.DeepEqual(saying(rep.Saw), want) {
		t.Errorf("saw:\n got %+v\nwant %+v", saying(rep.Saw), want)
	}
	for _, s := range rep.Saw {
		// A deletion has no time of its own; a write has.
		since := int64(0)
		if s.Row == "rule:keep" {
			since = 1
		}
		if s.Since != since {
			t.Errorf("%s: since %d, want %d", s.Row, s.Since, since)
		}
	}
	if got, want := ops(rep.Changes), want(Change{Path: "db/schema.sql", Op: Deleted}, Change{Path: "src/app.x", Op: Modified},
		Change{Path: "src/new.x", Op: Created}); !reflect.DeepEqual(got, want) {
		t.Errorf("changes = %+v", got)
	}
	if rep.Exit == nil || *rep.Exit != 3 || rep.V != Version || rep.Session != "s1" || rep.Agent != o.Agent || rep.Repo != o.Repo {
		t.Errorf("report = %+v", rep)
	}
	if n := len(rep.Broken()); n != 3 {
		t.Errorf("%d broken", n)
	}
	if rep.Before.Digest == "" || rep.Before.Digest == rep.After.Digest {
		t.Errorf("the tree reads %q and then %q", rep.Before.Digest, rep.After.Digest)
	}
	if len(ran) != 2 {
		t.Fatalf("started %+v", ran)
	}
	list, _ := strings.CutPrefix(ran[0].Env[0], "PATH=")
	bin, rest, _ := strings.Cut(list, ":")
	if filepath.Base(bin) != "bin" || rest != o.Path {
		t.Errorf("the agent's PATH is %q", list)
	}
	ran[0].Env = nil
	if want := []Program{{Argv: script}, {Argv: []string{"tool", "test", "./..."}, Dir: o.Root, Env: []string{"PATH=" + o.Path}, Gate: "spec:unit"}}; !reflect.DeepEqual(ran, want) {
		t.Errorf("started %+v\nwant    %+v", ran, want)
	}
	b, err := json.Marshal(rep)
	must(t, err)
	if bytes.Contains(b, []byte("tests pass")) {
		t.Errorf("the agent's words are in %s", b)
	}
	empty(t, o.State, "at its end")
}

// A run that did nothing is told apart from a run that was not seen.
func TestWrapRun_NothingChanged(t *testing.T) {
	o := ruled(t)
	var ran []Program
	rep, err := WrapRun(o, []string{"/bin/sh", "-c", "tool list"}, starts(o.Root, &ran))
	must(t, err)
	if len(ran) != 1 || len(rep.Changes) != 0 || rep.Before.Digest != rep.After.Digest || len(rep.Broken()) != 0 {
		t.Errorf("ran %d, changes %+v, broken %+v", len(ran), rep.Changes, rep.Broken())
	}
	if want := []says{{"rule:keep", gad.Held, 3, "", false, disk, ""}, {"rule:debug", gad.Held, 3, "", false, disk, ""},
		{"rule:drop", gad.Held, 3, "", true, gad.ByShim, "only_calls_by_name"}}; !reflect.DeepEqual(saying(rep.Saw), want) {
		t.Errorf("saw:\n got %+v\nwant %+v", saying(rep.Saw), want)
	}
}

func TestWrapRun_AProgramThatDoesNotStart(t *testing.T) {
	o := ruled(t)
	no := errors.New("no such program")
	rep, err := WrapRun(o, []string{"absent"}, func(Program) (Ended, error) { return Ended{Exit: num(0)}, no })
	if !errors.Is(err, no) || rep.V != Version || rep.Exit != nil || len(rep.Changes) != 0 {
		t.Errorf("%+v, %v", rep, err)
	}
	if got := told(t, rep.Events); !reflect.DeepEqual(got, []string{"session_start", "stop", "session_end"}) {
		t.Errorf("events = %q", got)
	}
	empty(t, o.State, "after")
	// The gate that did not start is not a red one.
	first := true
	rep, err = WrapRun(o, []string{"x"}, func(Program) (Ended, error) {
		if first {
			first = false
			put(t, o.Root, "src/app.x", "two\n")
			return Ended{Exit: num(0)}, nil
		}
		return Ended{}, no
	})
	must(t, err)
	if got := saying(rep.Saw); len(got) == 0 || got[len(got)-1] != (says{"gate:unit", gad.Unknown, 3, "tool test ./...", false, gad.ByGate, "not_started"}) {
		t.Errorf("saw %+v", got)
	}
}

// steered is a steer log line that gave rule at ms.
func steered(t *testing.T, rule string, ms int64) []byte {
	t.Helper()
	d := steer.DeliveryDelivered
	b, err := json.Marshal(steer.Line{Type: steer.LineType, V: steer.LineVersion, ID: "st1", SteerID: "st1", Pattern: string(pattern.TaskPreflight),
		AtUnixMS: ms, AfterSeq: 900, State: steer.LineStateDelivered, Delivery: &d,
		Slots: map[string]json.RawMessage{"rules": json.RawMessage(`{"ids":["` + rule + `"],"more":0}`)}})
	must(t, err)
	return b
}

// D joined with A: the same break is the agent's when it was told first, and
// ours when it was not, or when nothing says which came first.
func TestReport_JoinsWhatWasToldWithWhatWasSeen(t *testing.T) {
	o := ruled(t)
	var ran []Program
	rep, err := WrapRun(o, script, starts(o.Root, &ran))
	must(t, err)
	if len(rep.Events) != 7 {
		t.Fatalf("events %q", told(t, rep.Events))
	}
	start, stop := rep.Before.At, rep.After.At
	if stop-start < 100 {
		t.Errorf("a run of 150 ms or more is said to be %d ms", stop-start)
	}
	for _, c := range []struct {
		name, rule string
		at         int64 // 0 for a line never given
		bucket     gad.Bucket
		cause      gad.Cause
	}{
		{"told before the run", "debug", start - 1000, gad.Defiance, gad.CauseNone},
		{"told in the run, before the write", "debug", rep.Events[1].At - 1, gad.Defiance, gad.CauseNone},
		{"told after the write", "debug", stop + 1000, gad.DeliveryGap, gad.CauseLate},
		{"never told", "debug", 0, gad.DeliveryGap, gad.CauseNever},
		{"told before the run that deleted", "keep", start - 1000, gad.Defiance, gad.CauseNone},
		{"told in the run, and a deletion known only by its folder", "keep", start, gad.DeliveryGap, gad.CauseUnordered},
		{"told before a command", "drop", rep.Events[2].At - 1, gad.Defiance, gad.CauseNone},
	} {
		var log [][]byte
		if c.at != 0 {
			log = [][]byte{steered(t, "spec:"+c.rule, c.at)}
		}
		lines := rep.Told(log, []byte("key"))
		if len(lines.Unplaced) != 0 || lines.Unread != 0 || len(lines.Told) != len(log) {
			t.Fatalf("%s: lines %+v", c.name, lines)
		}
		s := rep.Join(lines.Told)
		if !s.ActsCut || s.ID != "s1" || s.Agent != o.Agent.Name || s.Repo != o.Repo || s.Rev != sha('a') {
			t.Errorf("%s: session %+v", c.name, s)
		}
		found := false
		for _, g := range gad.Judge([]gad.Session{s}, gad.Options{}).Groups {
			for _, f := range g.Findings {
				if f.G == nil || f.G.ID != "rule:"+c.rule || !g.Bucket.Contradiction() {
					continue
				}
				found = true
				if f.Bucket != c.bucket || f.Cause != c.cause {
					t.Errorf("%s: %s %q, want %s %q", c.name, f.Bucket, f.Cause, c.bucket, c.cause)
				}
			}
		}
		if !found {
			t.Errorf("%s: no finding", c.name)
		}
	}
}

// A report read back from a file has no graph to place a line by. To say that
// nothing was told would turn our record's gap into the agent never being told.
func TestReport_ReadBackPlacesNoLine(t *testing.T) {
	var rep Report
	must(t, json.Unmarshal([]byte(`{"v":1}`), &rep))
	if got := rep.Told([][]byte{steered(t, "spec:keep", 1)}, nil); got.Unread != 1 || got.Told != nil {
		t.Errorf("lines %+v", got)
	}
}

// The script's three calls are three processes. What they read back is what one
// process holds.
func TestRun_InPiecesIsTheSameRun(t *testing.T) {
	o := ruled(t)
	off := false
	o.Spec.Gates = append(o.Spec.Gates, gateOf("opt", func(g *spec.Gate) { g.Required, g.ExitCodes = &off, map[string]string{"0": "fail"} }))
	o.Spec.Rules = append(o.Spec.Rules, declared("lang", spec.ForbidCode, func(r *spec.Rule) { r.Pattern, r.Languages = `<two>&`, []string{"x"} }),
		declared("cross", spec.Boundary, nil))
	o.Rows = []knowledge.Row{{ID: "D1", Kind: knowledge.KindDecision, Clause: "leave it", Status: knowledge.StatusApproved, Tier: knowledge.TierDeclared,
		Predicates: []knowledge.Predicate{{Kind: spec.PredicatePathsUntouched, Arg: "db/"}}}}
	o.Lang = func(rel string) (string, bool) { return "x", strings.HasSuffix(rel, ".x") }
	o.Conflicts = func([]string) ([]verify.ConflictRow, error) { return nil, nil }
	r, err := Begin(o)
	must(t, err)
	again := func(r *Run) *Run {
		t.Helper()
		must(t, r.Save())
		fi, err := os.Stat(filepath.Join(r.Dir(), stateFile))
		must(t, err)
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("state file mode %v", fi.Mode())
		}
		back, err := Open(Options{Lang: o.Lang, Conflicts: o.Conflicts}, r.Dir())
		must(t, err)
		return back
	}
	two := again(r)
	put(t, o.Root, "src/app.x", "<two>& DEBUG\n")
	must(t, os.Remove(filepath.Join(o.Root, "db/schema.sql")))
	due, err := r.Settle(num(0))
	must(t, err)
	due2, err := two.Settle(num(0))
	must(t, err)
	if len(due) != 1 || !reflect.DeepEqual(due, due2) {
		t.Errorf("due %+v\nand  %+v", due, due2)
	}
	gates := []GateRun{{Gate: "spec:unit", Ended: Ended{Exit: num(1)}}, {Gate: "spec:opt", Ended: Ended{Exit: num(0)}}}
	one, err := r.Finish(gates)
	must(t, err)
	other, err := again(two).Finish(gates)
	must(t, err)
	// keep, debug, lang, ready, the decision, and both gates.
	if len(one.Broken()) != 7 {
		t.Errorf("broken %+v", saying(one.Broken()))
	}
	if !reflect.DeepEqual(saying(one.Saw), saying(other.Saw)) || !reflect.DeepEqual(one.Known, other.Known) || !reflect.DeepEqual(told(t, one.Events), told(t, other.Events)) ||
		one.Before != other.Before || !reflect.DeepEqual(one.Limits, other.Limits) || other.Exit == nil {
		t.Errorf("in one process\n%+v\nin three\n%+v", one, other)
	}
	must(t, r.Close())
	empty(t, o.State, "closed")
}

// JSON holds no name that is not UTF-8, and a name that came back another would
// be a deletion and a creation nobody made.
func TestTree_ReadBackHasTheSameNames(t *testing.T) {
	in := Tree{Files: map[string]File{"a\xff": {Digest: "d", Size: 1, MTime: 2, Mode: 0o644, Hits: map[string]int{"rule:x": 1}}, `"q"`: {}, "é\n": {}},
		Dirs: map[string]int64{".": 3, "d\xfe": 4}, Head: "h", Cut: "c", At: 5}
	b, err := json.Marshal(in)
	must(t, err)
	var out Tree
	must(t, json.Unmarshal(b, &out))
	if !reflect.DeepEqual(in, out) {
		t.Errorf("read back %+v\nwant      %+v", out, in)
	}
	if err := json.Unmarshal([]byte(`{"files":{"bare":{}}}`), &out); err == nil {
		t.Error("a name in another form was read")
	}
}

func TestBegin_Refuses(t *testing.T) {
	home, state := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	file := filepath.Join(home, "file")
	put(t, home, "file", "x")
	link := filepath.Join(t.TempDir(), "link")
	must(t, os.Symlink(home, link))
	for _, root := range []string{"", ".", "a/b", "/", home, link, filepath.Dir(home), file, filepath.Join(home, "gone")} {
		if r, err := Begin(Options{Root: root, State: state}); !errors.Is(err, ErrRoot) || r != nil {
			t.Errorf("Begin(%q) = %v, %v", root, r, err)
		}
		empty(t, state, root)
	}
	odd := filepath.Join(state, "a:b")
	must(t, os.Mkdir(odd, 0o700))
	if _, err := Begin(Options{Root: project(t, nil), State: odd}); err == nil {
		t.Error("a folder no PATH can hold was taken")
	}
	empty(t, odd, "refused")
	if _, err := WrapRun(Options{Root: project(t, nil), State: odd}, nil, nil); !errors.Is(err, ErrNoCommand) {
		t.Errorf("no command: %v", err)
	}
}

func TestRun_StepsInOrder(t *testing.T) {
	r, err := Begin(ruled(t))
	must(t, err)
	if _, err := r.Finish(nil); !errors.Is(err, ErrOrder) {
		t.Errorf("finished before it settled: %v", err)
	}
	if _, err := r.GateScript(); !errors.Is(err, ErrOrder) {
		t.Errorf("gates before it settled: %v", err)
	}
	_, err = r.Settle(nil)
	must(t, err)
	if _, err := r.Settle(nil); !errors.Is(err, ErrOrder) {
		t.Errorf("settled twice: %v", err)
	}
	must(t, r.Close())
}

// Close removes a folder, so Open takes none that Begin did not make.
func TestOpen_RefusesWhatIsNotARun(t *testing.T) {
	o := ruled(t)
	r, err := Begin(o)
	must(t, err)
	if _, err := Open(o, r.Dir()); !errors.Is(err, ErrState) {
		t.Errorf("before it was saved: %v", err)
	}
	must(t, r.Save())
	b, err := os.ReadFile(filepath.Join(r.Dir(), stateFile))
	must(t, err)
	for name, s := range map[string]string{runPrefix + "copy": string(b), "elsewhere": string(b), runPrefix + "half": string(b[:len(b)/2]), runPrefix + "none": "{}"} {
		put(t, o.State, name+"/"+stateFile, s)
		if _, err := Open(o, filepath.Join(o.State, name)); !errors.Is(err, ErrState) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var s map[string]any
	must(t, json.Unmarshal(b, &s))
	// One that names its own path is still not a folder Begin names so.
	own := filepath.Join(o.State, "own")
	s["Dir"] = own
	named, err := json.Marshal(s)
	must(t, err)
	put(t, own, stateFile, string(named))
	if _, err := Open(o, own); !errors.Is(err, ErrState) {
		t.Errorf("a folder of another name: %v", err)
	}
	s["Dir"], s["V"] = r.Dir(), Version+1
	b, err = json.Marshal(s)
	must(t, err)
	put(t, r.Dir(), stateFile, string(b))
	if _, err := Open(o, r.Dir()); !errors.Is(err, ErrState) {
		t.Errorf("another version: %v", err)
	}
}

// The run's own folder may be under the project, and is not the run's doing.
func TestRun_ItsOwnFolderIsNotAChange(t *testing.T) {
	o := ruled(t)
	o.State = filepath.Join(o.Root, "tmp")
	must(t, os.Mkdir(o.State, 0o755))
	made := 0
	rep, err := WrapRun(o, []string{"x"}, func(Program) (Ended, error) {
		es, err := os.ReadDir(o.State)
		must(t, err)
		if made = len(es); made == 1 {
			// As a shim does, so the folder is not what it was at the start.
			put(t, filepath.Join(o.State, es[0].Name(), callDir), callPre+"1", "/w\x00tool\x00list\x00")
		}
		return Ended{Exit: num(0)}, nil
	})
	must(t, err)
	if len(rep.Changes) != 0 || made != 1 {
		t.Errorf("%d folders, changes %+v", made, rep.Changes)
	}
}

// A gate's folder is the spec's word, and one outside the project is not read.
func TestSettle_GateFolders(t *testing.T) {
	o := ruled(t)
	in := func(id, dir string) spec.Declared { return gateOf(id, func(g *spec.Gate) { g.Dir = dir }) }
	o.Spec.Gates = []spec.Declared{in("root", ""), in("sub", "src"), in("dot", "./src/"), in("out", "../elsewhere"), in("abs", "/etc"),
		gateOf("none", func(g *spec.Gate) { g.Argv = nil })}
	r, err := Begin(o)
	must(t, err)
	put(t, o.Root, "src/app.x", "two\n")
	due, err := r.Settle(nil)
	must(t, err)
	got := map[string]string{}
	for _, p := range due {
		got[p.Gate] = p.Dir
	}
	if want := map[string]string{"spec:root": o.Root, "spec:sub": o.Root + "/src", "spec:dot": o.Root + "/src"}; !reflect.DeepEqual(got, want) {
		t.Errorf("folders = %v, want %v", got, want)
	}
	must(t, r.Close())
}

// What a reading cannot say is said with it.
func TestReport_Limits(t *testing.T) {
	o := ruled(t)
	put(t, o.Root, "big.bin", strings.Repeat("x", 200))
	o.Spec.Rules = append(o.Spec.Rules, declared("gone", spec.ForbidCommand, func(r *spec.Rule) { r.Command = &spec.CommandMatch{Argv: []string{"no-such-tool"}} }))
	o.Limits.Bytes = 100
	has := func(rep Report, word string) bool {
		return slices.ContainsFunc(rep.Limits, func(s string) bool { return strings.Contains(s, word) })
	}
	rep, err := WrapRun(o, []string{"x"}, func(p Program) (Ended, error) {
		if p.Gate == "" {
			put(t, o.Root, "src/app.x", "two\n")
		}
		return Ended{Exit: num(1)}, nil
	})
	must(t, err)
	for _, w := range []string{"whoever", "put back", "full path", "no-such-tool", "1 file ", "already red", "same user"} {
		if !has(rep, w) {
			t.Errorf("no limit says %q: %q", w, rep.Limits)
		}
	}
	if has(rep, "cut short") {
		t.Errorf("a whole reading is said to be cut: %q", rep.Limits)
	}
	o.Limits.Files = 2
	rep, err = WrapRun(o, []string{"x"}, func(Program) (Ended, error) { return Ended{Exit: num(0)}, nil })
	must(t, err)
	if !has(rep, "cut short") || has(rep, "already red") {
		t.Errorf("limits %q", rep.Limits)
	}
}

// A graph's conflicts are read once, at the end, for the files that changed.
func TestRun_ReadsTheConflictsOfWhatChanged(t *testing.T) {
	o := ruled(t)
	o.Spec = compiled(declared("cross", spec.Boundary, nil))
	var asked []string
	o.Conflicts = func(p []string) ([]verify.ConflictRow, error) {
		asked = p
		return []verify.ConflictRow{{Kind: verify.ConflictRowKinds[0], RuleID: "spec:cross", UnitPath: "src"}, {Kind: verify.ConflictRowKinds[0], Unit: "u"}}, nil
	}
	rep, err := WrapRun(o, []string{"x"}, func(Program) (Ended, error) {
		put(t, o.Root, "src/app.x", "two\n")
		return Ended{Exit: num(0)}, nil
	})
	must(t, err)
	if !slices.Equal(asked, []string{"src/app.x"}) || len(rep.Broken()) != 2 {
		t.Errorf("asked %q, broken %+v", asked, saying(rep.Broken()))
	}
	for _, b := range rep.Broken() {
		if b.Since != 1 || !slices.ContainsFunc(rep.Known, func(k gad.Knowledge) bool { return k.ID == b.Row }) {
			t.Errorf("%s: since %d, known %+v", b.Row, b.Since, rep.Known)
		}
	}
}

// A change only its time tells of is said, and is no event.
func TestRun_AnUnsettledChangeIsNoEvent(t *testing.T) {
	o := ruled(t)
	put(t, o.Root, "db/big", strings.Repeat("x", 200))
	o.Limits.Bytes = 100
	rep, err := WrapRun(o, []string{"x"}, func(Program) (Ended, error) {
		put(t, o.Root, "db/big", strings.Repeat("y", 200))
		return Ended{Exit: num(0)}, nil
	})
	must(t, err)
	if got := told(t, rep.Events); len(got) != 3 {
		t.Errorf("events %q", got)
	}
	if len(rep.Saw) == 0 || saying(rep.Saw)[0] != (says{"rule:keep", gad.Unknown, 2, "db/big", false, disk, "change_not_settled"}) || rep.Saw[0].Since != 1 {
		t.Errorf("saw %+v", rep.Saw)
	}
}

// Times outside the run are the run's ends, so no event is out of order.
func TestRun_TimesStayInTheRun(t *testing.T) {
	o := ruled(t)
	rep, err := WrapRun(o, []string{"x"}, func(p Program) (Ended, error) {
		if p.Gate == "" {
			put(t, o.Root, "src/new.x", "x")
			old := time.Now().Add(-time.Hour)
			must(t, os.Chtimes(filepath.Join(o.Root, "src/new.x"), old, old))
			bin, _, _ := strings.Cut(strings.TrimPrefix(p.Env[0], "PATH="), ":")
			calls := filepath.Join(filepath.Dir(bin), "calls")
			put(t, calls, "c.old", "/w\x00tool\x00drop\x00")
			must(t, os.Chtimes(filepath.Join(calls, "c.old"), old, old))
		}
		return Ended{Exit: num(0)}, nil
	})
	must(t, err)
	if got := told(t, rep.Events); len(got) != 5 || !strings.Contains(got[1], "drop") {
		t.Errorf("events %q", got)
	}
}

// A gate that was asked for and not run, and a call that was written down and
// not read, are each said: silence would read as a green gate and as no call.
func TestReport_LimitsNameWhatIsNotThere(t *testing.T) {
	const gate, call = "were not run: unit.", "written down could not be read"
	for _, lacks := range []bool{false, true} {
		o := ruled(t)
		r, err := Begin(o)
		must(t, err)
		put(t, o.Root, "src/app.x", "two\n")
		gates := []GateRun{{Gate: "spec:unit", Ended: Ended{Exit: num(0)}}}
		if lacks {
			gates = nil
			put(t, filepath.Join(r.Dir(), callDir), callPre+"half", "/w\x00tool")
		}
		_, err = r.Settle(num(0))
		must(t, err)
		rep, err := r.Finish(gates)
		must(t, err)
		must(t, r.Close())
		all := strings.Join(rep.Limits, "\n")
		if strings.Contains(all, gate) != lacks || strings.Contains(all, call) != lacks {
			t.Errorf("lacks both %v: limits %q", lacks, rep.Limits)
		}
	}
}

// The second reading is stamped no earlier than the first, whatever the system
// says the hour is, so the events stay in order.
func TestSettle_IsStampedAfterBegin(t *testing.T) {
	const first, second = 5_000_000, 1_000_000
	o := ruled(t)
	ms := int64(first)
	o.Now = func() time.Time { return time.UnixMilli(ms) }
	r, err := Begin(o)
	must(t, err)
	ms = second
	_, err = r.Settle(nil)
	must(t, err)
	rep, err := r.Finish(nil)
	must(t, err)
	must(t, r.Close())
	if rep.Before.At != first || rep.After.At != first {
		t.Errorf("stamped %d and %d", rep.Before.At, rep.After.At)
	}
	if got := told(t, rep.Events); len(got) != 3 {
		t.Errorf("events %q", got)
	}
}
