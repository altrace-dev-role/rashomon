package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The note seam: T31 and T55 through the real entries.
//
// The note subtests of the Go rows read owedNote(v, nil).Packages, the function
// that composes the next prompt's note, from the Stop's view in process. That is
// not what the person's next prompt carries. The real Stop (recapTurn on a Stop
// payload, the body of cmdRecap) computes the owed record with the project's
// inferred gate and keeps it in the recap state (recap.ClaimStop); the real
// prompt entry (recapTurn on a pending payload) reads it back (recap.Turn),
// renders it (owedFinding, then steer.Route) and prints it. These rows drive
// both entries over the store the fixture's hooks wrote, and assert on the
// sentence the prompt printed on the model's channel (additionalContext). The
// in-process read is logged beside it and a subtest says whether the two agree,
// so a gap between the function and the prompt is a finding of its own.
//
// What the fixture's store lacks for the entries is set here and nothing more:
// the host guard's entrypoint (CLAUDE_CODE_ENTRYPOINT), the steer disclosure
// marker (steerEnv reads the marker, never consent.json), the field holdout's
// draw skipped, and no CI. benchInstall is not used: payload.Pin overwrites the
// install key and id under the records the hooks already wrote. The fixture's
// clock is January 2027 and recapTurn reads time.Now(), so the arrangement is
// moved to two hours before the real time before any call lands.
//
// History none only. The home history is built from calls at the fixture clock
// (establish), which the real entries would read as the future; it is added once
// this arrangement has run.

const (
	// vrNSTranscript is the transcript path the fixture's hooks name.
	vrNSTranscript = "/tmp/t.jsonl"
	// vrNSLead is what the owed packages' sentence says before its list
	// (internal/steer/render/render.go, owedPackages).
	vrNSLead = "no passing go test since: "
	// vrNSMessage is the turn's final message. It claims nothing, so the only
	// note the next prompt owes is the packages' one (a done claim adds the done
	// note, a second finding the router may batch).
	vrNSMessage = "Waiting for your next instruction."
	// vrNSRequest names no path and no identifier, so the prompt's own preflight
	// and graph notes have nothing to say beside the owed one.
	vrNSRequest = "please continue"
)

// vrNSArrange is the Go project of T30 and T31 under history none with the clock
// two hours before the real time, and calls landed on it. The coverage record
// newLW wrote at the fixture clock stays; the one written here is at the new
// clock, before any call.
func vrNSArrange(t *testing.T, calls func(x *vrFx)) *vrFx {
	t.Helper()
	x := newVR(t)
	x.now = time.Now().Add(-2 * time.Hour)
	x.cover("s")
	x.vrGoProject()
	calls(x)
	return x
}

// vrNSEnv is what the real entries need of the process and the store that the
// fixture does not give: Claude Code's entrypoint for the host guard, the steer
// disclosure marker, the holdout draw skipped, and no CI and no agent variable,
// as newLessonEnv has them (the prompt path's known fixture).
func vrNSEnv(t *testing.T, root string) {
	t.Helper()
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
	if err := store.WriteSteerDisclosureMarker(root, steer.DisclosureVersion); err != nil {
		t.Fatal(err)
	}
	t.Setenv(hook.EnvHoldout, "off")
	t.Setenv("CI", "")
	t.Setenv("AI_AGENT", "")
}

// vrNSEntry runs recapTurn, the body of cmdRecap, on one payload as a settings
// entry does, so an error is seen where cmdRecap would drop it, and returns what
// it printed.
func (x *vrFx) vrNSEntry(args []string, payload map[string]any) (stdout, stderr string) {
	x.t.Helper()
	in, err := json.Marshal(payload)
	if err != nil {
		x.t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if err := recapTurn(args, bytes.NewReader(in), &out, &errb); err != nil {
		x.t.Fatalf("recapTurn %v: %v (stderr %q)", args, err, errb.String())
	}
	return out.String(), errb.String()
}

// vrNSPackages is the packages the owed sentence names in note: the text after
// the sentence's lead up to its closing full stop, split on commas, each with
// its quotes taken off. found is false where the note has no such sentence.
func vrNSPackages(note string) (pkgs []string, found bool) {
	_, rest, ok := strings.Cut(note, vrNSLead)
	if !ok {
		return nil, false
	}
	end := len(rest)
	for i := 0; i < len(rest); i++ {
		if rest[i] == '.' && (i+1 == len(rest) || rest[i+1] == ' ' || rest[i+1] == '\n') {
			end = i
			break
		}
	}
	for _, p := range strings.Split(rest[:end], ", ") {
		pkgs = append(pkgs, strings.Trim(strings.TrimSpace(p), "'\""))
	}
	return pkgs, true
}

// vrNSResult is what one turn left: the packages the in-process read names, and
// what the real Stop and the real next prompt printed.
type vrNSResult struct {
	inProcess []string
	carried   []string
	found     bool
	stop      string
	stopErr   string
	prompt    string
	context   string
	system    string
}

// vrNSTurn lands calls on the project twice, on two stores. The first is read in
// process, as T31 and T55 read it (owedNote on the Stop's view). The second ends
// in the real Stop and then meets a new prompt in the real entry, whose
// additionalContext is searched for the owed packages' sentence. The fixtures
// are apart because the Stop writes the project index and the recap state: a
// second Stop over one store would read the first's.
func vrNSTurn(t *testing.T, what string, calls func(x *vrFx)) vrNSResult {
	t.Helper()
	a := vrNSArrange(t, calls)
	v, line := a.stop("s")
	a.show("s", v, line)
	vrGoRows(t, v)
	r := vrNSResult{inProcess: owedNote(v, nil).Packages}
	t.Logf("%s: in process, the note names packages %v", what, r.inProcess)

	x := vrNSArrange(t, calls)
	root := x.st.Root()
	vrNSEnv(t, root)
	if err := x.st.Flush(); err != nil {
		t.Fatal(err)
	}
	args := []string{install.Marker, x.st.InstallID()}
	r.stop, r.stopErr = x.vrNSEntry(args, map[string]any{
		"session_id": "s", "hook_event_name": "Stop", "transcript_path": vrNSTranscript, "cwd": x.cwd,
		"permission_mode": "default", "prompt_id": x.prompt, "stop_hook_active": false,
		"last_assistant_message": vrNSMessage,
	})
	t.Logf("%s: the real Stop printed %q (stderr %q)", what, r.stop, r.stopErr)
	var errText string
	r.prompt, errText = x.vrNSEntry(append([]string{"pending"}, args...), map[string]any{
		"session_id": "s", "hook_event_name": "UserPromptSubmit", "transcript_path": vrNSTranscript, "cwd": x.cwd,
		"permission_mode": "default", "prompt": vrNSRequest, "prompt_id": "p2",
	})
	t.Logf("%s: the real next prompt printed %d bytes (stderr %q)", what, len(r.prompt), errText)
	if r.prompt != "" {
		var o struct {
			SystemMessage      string `json:"systemMessage"`
			HookSpecificOutput struct {
				AdditionalContext string `json:"additionalContext"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(r.prompt), &o); err != nil {
			t.Fatalf("%s: the prompt printed %q, not one JSON object: %v", what, r.prompt, err)
		}
		r.context, r.system = o.HookSpecificOutput.AdditionalContext, o.SystemMessage
	}
	t.Logf("%s: model-facing note (additionalContext):\n%s", what, r.context)
	t.Logf("%s: person-facing message (systemMessage):\n%s", what, r.system)
	r.carried, r.found = vrNSPackages(r.context)
	if st, err := store.OpenExisting(root); err == nil {
		lines, skipped, rerr := st.ReadSteer("s")
		t.Logf("%s: steer log of session s: %d lines, %d skipped, err %v", what, len(lines), skipped, rerr)
		for _, l := range lines {
			t.Logf("steer line: %s", l)
		}
	}
	return r
}

// vrNSRow is one row's seam. The control comes first and fails the row as an
// arrangement: an edit of a Go package that no go test follows, through the same
// two entries, must put package a in the next prompt's note, or the entries as
// set up here cannot carry the note at all and a row that says "names exactly
// [a]" would fail for the setup and not for the product.
func vrNSRow(t *testing.T, what string, calls func(x *vrFx)) {
	t.Helper()
	ctl := vrNSTurn(t, "control, an edit and no run", func(x *vrFx) { x.edit("s", x.file("a/b_test.go", vrGoSelfBody)) })
	if !slices.Equal(ctl.inProcess, []string{"a"}) {
		t.Fatalf("arrangement: in process, the control's note names %v; want [a], so the control does not stand for an owed package", ctl.inProcess)
	}
	if !ctl.found || !slices.Equal(ctl.carried, []string{"a"}) {
		t.Fatalf("arrangement: the real Stop and the real next prompt did not carry package a for an edit no go test followed (carried %v, sentence found %v); the seam cannot show what a row's prompt carries.\nStop printed %q, stderr %q\nprompt printed %q\nmodel-facing note:\n%s\nperson-facing message:\n%s",
			ctl.carried, ctl.found, ctl.stop, ctl.stopErr, ctl.prompt, ctl.context, ctl.system)
	}
	got := vrNSTurn(t, what, calls)
	t.Run("next-prompt-carries-package-a-and-no-other", func(t *testing.T) {
		if !got.found {
			t.Errorf("%s: the next prompt's note has no sentence on Go packages owed a go test; note:\n%s", what, got.context)
			return
		}
		if !slices.Equal(got.carried, []string{"a"}) {
			t.Errorf("%s: the next prompt's note names %v; want exactly [a]", what, got.carried)
		}
	})
	t.Run("what-the-prompt-carries-is-what-the-function-composes", func(t *testing.T) {
		if !slices.Equal(got.carried, got.inProcess) {
			t.Errorf("%s: the prompt's note names %v where owedNote on the Stop's view names %v", what, got.carried, got.inProcess)
		}
	})
}

// TestVR_T31_Seam_NextPromptCarriesPackageAThroughTheEntries: T31 (one call
// writes a test file and its go test fails, ruling 47) as the person's next
// prompt receives it: the real Stop, then the real prompt entry, and the note
// the prompt printed names package a and no other.
func TestVR_T31_Seam_NextPromptCarriesPackageAThroughTheEntries(t *testing.T) {
	vrNSRow(t, "same-call Go write and failing run", func(x *vrFx) {
		x.sameCall("s", vrGoSelfRun, "a/b_test.go", vrGoSelfBody, "", "Exit code 1\n"+vrGoFail)
	})
}

// TestVR_T55_Seam_NextPromptCarriesPackageAThroughTheEntries: T55 (the edit,
// then a later compound go test line that fails, rulings 54 and 63) as the
// person's next prompt receives it.
func TestVR_T55_Seam_NextPromptCarriesPackageAThroughTheEntries(t *testing.T) {
	vrNSRow(t, "later-call compound go test after an edit", func(x *vrFx) {
		x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
		x.bashFail("s", vrGoLaterRun, vrGoFail)
	})
}
