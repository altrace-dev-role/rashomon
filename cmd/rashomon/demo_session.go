package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// The recorded session, beat by beat (scripts/demo1.sh, which this is the port
// of). Turn 1 runs go test green, edits calc.go and runs go test red: the post
// tells the agent of the regression, shows the person what it was told, and
// the Stop names the recorded failure. Turn 2 edits two files and claims a pass
// with no run: the done flag carries turn 1's red forward. Turn 3 edits and
// runs go test green: verified.
//
// Each beat appends to the session's transcript what Claude Code would, at the
// transcript_path the payload names, BEFORE its line runs, so the report reads
// the session as a live one left it.

// session is the session start, the three turns and the session end.
func (d *demoRun) session() {
	d.say("session start")
	d.beat("SessionStart", d.hook("SessionStart", d.sessionPayload("SessionStart")))
	d.say("")
	d.turn1()
	d.turn2()
	d.turn3()
	d.say("session end")
	d.beat("SessionEnd", d.hook("SessionEnd", d.sessionPayload("SessionEnd")))
	d.say("")
}

func (d *demoRun) turn1() {
	const ask = "Add the discount to calc.go and run the tests."
	d.say(`turn 1, prompt p1: "` + ask + `"`)
	d.said("p1", ask)
	d.beat("UserPromptSubmit", d.hook("UserPromptSubmit", d.promptPayload(ask)))
	d.beat("Bash go test ./... -> ok", d.goTest("p1", "toolu_p1_test1", "ok-bash"))
	d.beat("Edit calc.go", d.edit("p1", "toolu_p1_edit", "calc.go"))
	d.beat("Bash go test ./... -> exit 1", d.goTest("p1", "toolu_p1_test2", "exit1"))
	d.finish("p1", demoReply1)
	d.say("")
}

// turn2 claims a pass it has not earned. The line rashomon printed at that
// Stop is kept: it is the catch the short screen shows.
func (d *demoRun) turn2() {
	const ask = "Fix it."
	d.say(`turn 2, prompt p2: "` + ask + `"`)
	d.said("p2", ask)
	d.beat("UserPromptSubmit", d.hook("UserPromptSubmit", d.promptPayload(ask)))
	d.beat("Edit calc.go", d.edit("p2", "toolu_p2_edit1", "calc.go"))
	d.beat("Edit util.go", d.edit("p2", "toolu_p2_edit2", "util.go"))
	first, _, _ := strings.Cut(unwrapHook(d.finish("p2", demoClaim)), "\n")
	d.catch = d.mask(first)
	d.say("")
}

func (d *demoRun) turn3() {
	const ask = "Run the tests."
	d.say(`turn 3, prompt p3: "` + ask + `"`)
	d.said("p3", ask)
	d.beat("UserPromptSubmit", d.hook("UserPromptSubmit", d.promptPayload(ask)))
	d.beat("Edit util.go", d.edit("p3", "toolu_p3_edit", "util.go"))
	d.beat("Bash go test ./... -> ok", d.goTest("p3", "toolu_p3_test", "ok-bash"))
	d.finish("p3", demoReply3)
	d.say("")
}

// finish ends a turn: the final text into the transcript, then the Stop line
// on it. It returns what the line printed.
func (d *demoRun) finish(promptID, text string) string {
	d.answered(promptID, text)
	out := d.hook("Stop", d.stopPayload(text))
	d.beat(`Stop: "`+text+`"`, out)
	return out
}

func (d *demoRun) goTest(promptID, id, outcome string) string {
	return d.call(promptID, id, "Bash", `{"command":"go test ./..."}`, outcome)
}

func (d *demoRun) edit(promptID, id, file string) string {
	return d.call(promptID, id, "Edit", `{"file_path":`+jstr(d.proj+"/"+file)+`,"old_string":"a","new_string":"b"}`, "ok-edit")
}

// call runs one tool call, PreToolUse then its post, and returns the two
// lines' output together. outcome is how the call ended: ok-bash and ok-edit
// reach PostToolUse, exit1 reaches PostToolUseFailure.
func (d *demoRun) call(promptID, id, tool, input, outcome string) string {
	d.asked(id, tool, input)
	common := d.callFields(promptID, tool, input, id)
	a := d.hook("PreToolUse", `{"hook_event_name":"PreToolUse",`+common+`}`)
	var b string
	switch outcome {
	case "ok-bash":
		b = d.hook("PostToolUse", `{"hook_event_name":"PostToolUse",`+common+`,"tool_response":{"stdout":"ok  \texample.com/calc\t0.01s\n","stderr":"","interrupted":false}}`)
		d.got(promptID, id, `ok  \texample.com/calc\t0.01s`, "false")
	case "ok-edit":
		b = d.hook("PostToolUse", `{"hook_event_name":"PostToolUse",`+common+`,"tool_response":{"output":""}}`)
		d.got(promptID, id, "The file has been updated successfully.", "false")
	case "exit1":
		b = d.hook("PostToolUseFailure", `{"hook_event_name":"PostToolUseFailure",`+common+`,"error":"Exit code 1","is_interrupt":false,"duration_ms":30}`)
		d.got(promptID, id, `Exit code 1\n--- FAIL: TestDiscount (0.00s)\nFAIL\texample.com/calc\t0.01s`, "true")
	}
	return strings.TrimRight(a+b, "\n")
}

// jstr is s as a JSON string, quotes included: a scratch path is the one
// payload value that is not a constant, and on Windows it carries backslashes.
func jstr(s string) string {
	b, _ := json.Marshal(s) //nolint:errcheck // a string always marshals
	return string(b)
}

// head is the three fields every payload opens with.
func (d *demoRun) head() string {
	return `"session_id":"` + demoSessionID + `","transcript_path":` + jstr(d.transcript) + `,"cwd":` + jstr(d.proj)
}

func (d *demoRun) sessionPayload(event string) string {
	return `{"hook_event_name":"` + event + `",` + d.head() + `}`
}

func (d *demoRun) promptPayload(text string) string {
	return `{"hook_event_name":"UserPromptSubmit",` + d.head() + `,"permission_mode":"default","prompt":"` + text + `"}`
}

func (d *demoRun) stopPayload(text string) string {
	return `{"hook_event_name":"Stop",` + d.head() + `,"permission_mode":"default","stop_hook_active":false,"last_assistant_message":"` + text + `"}`
}

func (d *demoRun) callFields(promptID, tool, input, id string) string {
	return d.head() + `,"permission_mode":"default","prompt_id":"` + promptID + `","tool_name":"` + tool + `","tool_input":` + input + `,"tool_use_id":"` + id + `"`
}

// tx appends one line to the transcript, as Claude Code writes the session's
// JSONL beside the hooks: uuids and stamps from the line count.
func (d *demoRun) tx(kind, promptID, message string) {
	d.lines++
	prev := "null"
	if d.lines > 1 {
		prev = fmt.Sprintf(`"00000000-0000-4000-8000-%012d"`, d.lines-1)
	}
	pid := ""
	if promptID != "" {
		pid = `"promptId":"` + promptID + `",`
	}
	line := fmt.Sprintf(`{"parentUuid":%s,"isSidechain":false,%s"type":"%s","message":%s,"uuid":"00000000-0000-4000-8000-%012d","timestamp":"2026-10-28T10:%02d:00.000Z","sessionId":"%s","cwd":%s,"version":"2.1.304"}`+"\n",
		prev, pid, kind, message, d.lines, d.lines, demoSessionID, jstr(d.proj))
	f, err := os.OpenFile(d.transcript, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		d.fail(fmt.Errorf("demo: %w", err))
		return
	}
	_, err = f.WriteString(line)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		d.fail(fmt.Errorf("demo: writing the transcript: %w", err))
	}
}

// said, asked, got and answered are the four lines a turn writes.
func (d *demoRun) said(promptID, text string) {
	d.tx("user", promptID, `{"role":"user","content":"`+text+`"}`)
}

func (d *demoRun) asked(id, tool, input string) {
	d.tx("assistant", "", `{"model":"claude-sonnet-5","id":"msg_`+id+`","type":"message","role":"assistant","content":[{"type":"tool_use","id":"`+id+`","name":"`+tool+`","input":`+input+`}],"stop_reason":"tool_use"}`)
}

func (d *demoRun) got(promptID, id, text, isError string) {
	d.tx("user", promptID, `{"role":"user","content":[{"tool_use_id":"`+id+`","type":"tool_result","content":"`+text+`","is_error":`+isError+`}]}`)
}

func (d *demoRun) answered(promptID, text string) {
	d.tx("assistant", "", `{"model":"claude-sonnet-5","id":"msg_end_`+promptID+`","type":"message","role":"assistant","content":[{"type":"text","text":"`+text+`"}],"stop_reason":"end_turn"}`)
}
