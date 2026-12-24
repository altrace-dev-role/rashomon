package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/install"
)

// The replay behind `rashomon demo` is scripts/demo1.sh ported into the
// binary: one example session in three turns, each beat's payload handed
// to the entry an installed hook line names, then the session's report.
//
// The script pipes each payload through `sh -c` into the installed line. This
// replay cannot: the release binary carries no way to start a process (TRU-40
// keeps os/exec out of every release target, and the README's answer to "does
// it send anything anywhere" rests on that), so each installed line is read
// from the settings file watch wrote, its executable stripped, and the words
// that follow handed to run() with the payload as stdin, from the project
// directory, as Claude Code would. The script stays beside it as the
// independent reader: TestDEMO2_FullReplayEqualsTheShellReplay holds the two
// outputs equal line for line, which is the proof the shortcut reaches the same
// code.
//
// Nothing here is built at start-up (RES-2): the data is constants and what a
// replay builds as it runs.

const (
	demoSessionID = "demo-1"

	// The two header lines the script words differently: it spawns shells and
	// writes a log, and this replay does neither.
	demoHeader = "rashomon demo: one example session, three turns, each installed hook line replayed here."
	demoSetup  = "setup: rashomon watch --yes (exit 0; its screen is left out here)"
	demoMasked = "Masked: <tmp> is the run's scratch directory, <install> its install id, <generated> the report's clock, <steer> a note's id; the binary prints as rashomon."
)

// demoResult is what a replay leaves: the whole transcript, which --full
// prints, and the one line of it the short screen quotes.
type demoResult struct {
	full  string
	catch string
}

// demoHook is one installed line: its event, the command as watch wrote it,
// and the words that follow the executable, which are run's arguments.
type demoHook struct {
	event string
	cmd   string
	args  []string
}

// demoRun is one replay: the scratch tree it runs in, the example's words
// (demo_example.go), the installed lines it dispatches to, the transcript it
// keeps, and the text printed so far. A failure is kept in err and the first
// one wins, as bufio.Writer keeps its own, so the beats read as the script's
// do.
type demoRun struct {
	proj, config, transcript string
	ex                       demoWords
	lines                    int
	hooks                    []demoHook
	masks                    []string
	out                      strings.Builder
	catch                    string
	err                      error
	sigs                     *demoSignals
}

// replayDemo runs the session in root, which sealDemo has made and is the
// working directory of. It returns nothing on any failure: half a replay is
// not a result, and a signal is a failure (demoRun.stop).
func replayDemo(root string, sigs *demoSignals) (demoResult, error) {
	exe, err := install.Executable()
	if err != nil {
		return demoResult{}, fmt.Errorf("demo: %w", err)
	}
	d := &demoRun{
		proj:       filepath.Join(root, "proj"),
		config:     filepath.Join(root, "config"),
		transcript: filepath.Join(root, "transcripts", demoSessionID+".jsonl"),
		ex:         demoExample(),
		sigs:       sigs,
	}
	if err := os.WriteFile(d.transcript, nil, 0o600); err != nil {
		return demoResult{}, fmt.Errorf("demo: %w", err)
	}
	d.maskRun(root, exe)
	d.say(demoHeader)
	d.say(demoMasked)
	d.say("")
	if err := d.setup(exe); err != nil {
		return demoResult{}, err
	}
	d.session()
	d.report()
	// A signal during the last entry or the report has no step left to stop
	// at; it still means the screen is not printed.
	d.stop()
	switch {
	case d.err != nil:
		return demoResult{}, d.err
	case d.catch == "":
		return demoResult{}, fmt.Errorf("demo: the example session printed no line at the claim %q", d.ex.claim)
	}
	return demoResult{full: d.out.String(), catch: d.catch}, nil
}

func (d *demoRun) fail(err error) {
	if d.err == nil {
		d.err = err
	}
}

// stop reports whether a signal has arrived, and makes it the replay's
// failure when one has. The first failure wins, as with any other.
func (d *demoRun) stop() bool {
	s := d.sigs.arrived()
	if s != nil {
		d.fail(demoInterrupt{s})
	}
	return s != nil
}

// maskRun lists the replacements say applies, in the order the script applies
// them: the scratch directory's tails behind the "..." brief shows a long root
// with, the executable (quoted as the installed lines quote it, then bare),
// the scratch directory as macOS resolves it and as it was made. Each is
// replaced whole, one after another, so a longer spelling goes before the
// shorter one it contains. The install id joins them once the lines are read.
func (d *demoRun) maskRun(root, exe string) {
	resolved := "/private" + root
	for t := resolved; ; {
		d.masks = append(d.masks, "..."+t, "<tmp>")
		rest, ok := strings.CutPrefix(t, "/")
		if !ok {
			break
		}
		_, after, found := strings.Cut(rest, "/")
		if !found {
			break
		}
		t = "/" + after
	}
	d.masks = append(d.masks,
		install.ShellQuote(exe), "rashomon",
		"'"+exe+"'", "rashomon",
		exe, "rashomon",
		resolved, "<tmp>",
		root, "<tmp>")
}

// mask applies the replacements in order. A replacement whose text is empty is
// skipped: ReplaceAll would insert at every rune.
func (d *demoRun) mask(s string) string {
	for i := 0; i+1 < len(d.masks); i += 2 {
		if d.masks[i] != "" {
			s = strings.ReplaceAll(s, d.masks[i], d.masks[i+1])
		}
	}
	return s
}

// say prints one line, masked.
func (d *demoRun) say(s string) {
	d.out.WriteString(d.mask(s))
	d.out.WriteByte('\n')
}

// beat prints one beat: its caption and what the line printed, indented under
// it, or the caption and "(silent)" on one line.
func (d *demoRun) beat(caption, out string) {
	if out == "" {
		d.say(fmt.Sprintf("  %-43s (silent)", caption))
		return
	}
	d.say("  " + caption)
	d.say("      " + strings.ReplaceAll(demoHookText(out), "\n", "\n      "))
}

// demoHookText is a hook's stdout as a person reads it: the systemMessage's
// text when that is all there is, or all there is beside a note to the agent
// (hookSpecificOutput holding only hookEventName and additionalContext, which
// the systemMessage mirrors); anything else verbatim. It decodes the answer a
// hook entry of this same process has just printed into a buffer, never a
// payload or a tool_input span; only the demo verb calls it, and no hook entry
// does (RES-5 names it in res5Allowed, which is why its name starts with demo).
func demoHookText(raw string) string {
	var top map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &top) != nil || top == nil {
		return strings.TrimRight(raw, "\n")
	}
	for k := range top {
		if k != "systemMessage" && k != "hookSpecificOutput" {
			return strings.TrimRight(raw, "\n")
		}
	}
	msg, ok := top["systemMessage"]
	if hso, has := top["hookSpecificOutput"]; has {
		var inner map[string]json.RawMessage
		if json.Unmarshal(hso, &inner) != nil || inner == nil {
			return strings.TrimRight(raw, "\n")
		}
		for k := range inner {
			if k != "hookEventName" && k != "additionalContext" {
				return strings.TrimRight(raw, "\n")
			}
		}
	}
	var text string
	if !ok || string(msg) == "null" || json.Unmarshal(msg, &text) != nil {
		return strings.TrimRight(raw, "\n")
	}
	return text
}

// setup is watch --yes and the reading of what it installed: the ten lines,
// one per event, printed as the person would find them in settings.json.
func (d *demoRun) setup(exe string) error {
	var screen, errs bytes.Buffer
	if code := run([]string{"watch", "--yes"}, strings.NewReader(""), &screen, &errs); code != 0 {
		return fmt.Errorf("demo: watch --yes exited %d:\n%s%s", code, screen.String(), errs.String())
	}
	d.say(demoSetup)
	if err := d.demoInstalledLines(exe); err != nil {
		return err
	}
	d.say("setup: the ten lines it installed in settings.json, one per event:")
	for _, h := range d.hooks {
		d.say(fmt.Sprintf("  %-20s%s", h.event, h.cmd))
	}
	d.say("")
	return nil
}

// demoInstalledLines reads the installed lines back out of the settings file:
// for each event watch installs into, the one command that carries the install
// marker. Each must start with this binary, quoted as watch quotes it, or the
// replay would be running something other than what was installed. The file is
// the scratch settings.json that this process's own watch --yes has just
// written under the verb's scratch directory, decoded by plain json.Unmarshal
// into a typed struct (a key it does not name is dropped, not refused); it is
// no payload and no tool_input span, only the demo verb calls this, and no
// hook entry does (RES-5 names it in res5Allowed, which is why its name starts
// with demo).
func (d *demoRun) demoInstalledLines(exe string) error {
	b, err := os.ReadFile(filepath.Join(d.config, "settings.json"))
	if err != nil {
		return fmt.Errorf("demo: reading what watch installed: %w", err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return fmt.Errorf("demo: reading what watch installed: %w", err)
	}
	marked, quoted := " "+install.Marker+" ", install.ShellQuote(exe)+" "
	for _, event := range install.Events() {
		var found []string
		for _, g := range doc.Hooks[event] {
			for _, h := range g.Hooks {
				if strings.Contains(h.Command, marked) {
					found = append(found, h.Command)
				}
			}
		}
		if len(found) != 1 {
			return fmt.Errorf("demo: watch installed %d lines for %s, want one", len(found), event)
		}
		rest, ok := strings.CutPrefix(found[0], quoted)
		if !ok {
			return fmt.Errorf("demo: the installed line for %s does not run %s", event, exe)
		}
		d.hooks = append(d.hooks, demoHook{event: event, cmd: found[0], args: strings.Fields(rest)})
	}
	first := d.hooks[0].cmd
	d.masks = append(d.masks, first[strings.LastIndex(first, marked)+len(marked):], "<install>")
	return nil
}

// hook runs event's installed line on payload and returns what it printed: its
// stdout, then any stderr or nonzero exit, which a hook line never has. The
// result has no trailing newline, as a shell's command substitution leaves
// none.
func (d *demoRun) hook(event, payload string) string {
	// No entry runs after a signal: the replay stops at its next step.
	if d.stop() {
		return ""
	}
	for _, h := range d.hooks {
		if h.event != event {
			continue
		}
		var out, errs bytes.Buffer
		code := run(h.args, strings.NewReader(payload), &out, &errs)
		s := strings.TrimRight(out.String(), "\n")
		if errs.Len() > 0 {
			s += "\n(stderr: " + strings.TrimRight(errs.String(), "\n") + ")"
		}
		if code != 0 {
			s += fmt.Sprintf("\n(exit %d)", code)
		}
		return strings.TrimRight(s, "\n")
	}
	d.fail(fmt.Errorf("demo: no installed line for %s", event))
	return ""
}

// report is the session's report, its clock and its notes' ids masked, a
// failure of it a failure of the replay.
func (d *demoRun) report() {
	d.say("$ rashomon report --session " + demoSessionID)
	var out bytes.Buffer
	if code := run([]string{"report", "--session", demoSessionID}, strings.NewReader(""), &out, &out); code != 0 {
		d.fail(fmt.Errorf("demo: report exited %d:\n%s", code, out.String()))
		return
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "rashomon report -- generated ") {
			lines[i] = "rashomon report -- generated <generated>"
			continue
		}
		lines[i] = maskSteerID(l)
	}
	d.say(strings.Join(lines, "\n"))
}

// maskSteerID is l with the id of a note the agent was given masked, where l
// is the report's line on one ("     A  <32 hex> on ..."): the id is random,
// so two replays would print two. The script's sed masks the same lines.
func maskSteerID(l string) string {
	rest, ok := strings.CutPrefix(strings.TrimLeft(l, " "), "A  ")
	id, after, on := strings.Cut(rest, " on ")
	if !ok || !on || l[0] != ' ' || len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" {
		return l
	}
	return l[:len(l)-len(rest)] + "<steer> on " + after
}
