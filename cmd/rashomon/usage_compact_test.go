package main

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

// maxHelpLines is the most lines `rashomon --help` may print: one screen.
const maxHelpLines = 45

// Every spelling of help prints the one short screen, and --all the full
// usage, whichever spelling it follows.
func TestHelp_ShortByDefaultAndFullOnRequest(t *testing.T) {
	var full bytes.Buffer
	usage(&full)
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}, {"help", "watch"}} {
		out, errs, code := said(t, args...)
		if code != exitOK || errs != "" || out != compactUsage {
			t.Errorf("%v: exit %d, stderr %q, printed\n%s", args, code, errs, out)
		}
	}
	for _, args := range [][]string{{"help", "--all"}, {"--help", "--all"}, {"-h", "--all"}} {
		if out, errs, code := said(t, args...); code != exitOK || errs != "" || out != full.String() {
			t.Errorf("%v: exit %d, stderr %q, %d bytes; want the full usage", args, code, errs, len(out))
		}
	}
}

// The short screen is one screen, 80 columns wide, and holds the lines
// install.sh looks for, by the patterns install.sh looks with: without one,
// the installer stops offering that step and says nothing.
func TestHelp_IsOneScreenAndTheInstallerCanReadIt(t *testing.T) {
	out, _, _ := said(t, "--help")
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) > maxHelpLines {
		t.Errorf("--help is %d lines, want at most %d", len(lines), maxHelpLines)
	}
	for _, l := range lines {
		if len(l) > 80 {
			t.Errorf("a line is %d wide: %q", len(l), l)
		}
	}
	for _, pattern := range []string{
		`(?m)^ +rashomon demo( |$)`, `(?m)^ +rashomon edit-marks( |$)`,
		`(?m)^ +rashomon graph index( |$)`, `(?m)^ +rashomon watch --agent( |$)`,
	} {
		if !regexp.MustCompile(pattern).MatchString(out) {
			t.Errorf("install.sh finds no %s in\n%s", pattern, out)
		}
	}
	has(t, out, "  rashomon demo                  ", "--nono-audit", "rashomon graph workspace", "rashomon help --all")
}

// The short screen names no command, sub-command or flag the full usage does
// not: it is a selection of that text and cannot drift from it.
func TestHelp_NamesOnlyWhatTheFullUsageHas(t *testing.T) {
	texts := map[string]string{}
	for _, e := range usageEntries() {
		texts[e.verb] += e.text
	}
	n := 0
	for _, l := range strings.Split(compactUsage, "\n") {
		verb, ok := entryVerb(l)
		if !ok || verb == "COMMAND" || verb == "help" {
			continue
		}
		n++
		if texts[verb] == "" {
			t.Errorf("the full usage has no command %q", verb)
		}
		command, _, _ := strings.Cut(strings.TrimPrefix(l, "  rashomon "), "  ")
		for _, w := range strings.Fields(command)[1:] {
			if !strings.Contains(texts[verb], w) {
				t.Errorf("the full usage of %s has no %q", verb, w)
			}
		}
	}
	if n < 15 {
		t.Errorf("read %d commands off the short screen, so this checked little", n)
	}
	if !strings.Contains(texts["report"], "--nono-audit") {
		t.Error("the full usage of report has no --nono-audit")
	}
}
