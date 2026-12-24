package acceptance

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// The complete set of keys each record type may carry, as dotted paths.
//
// These are assertions about the key set, not about the absence of one named
// key. Asserting that "difference_count" is absent is vacuously true whenever
// the code never produces that key, and stays true while a different content
// field is added beside it.
var (
	declarationKeys = []string{
		"type", "schema_version", "seq", "recorded_at_unix_ms",
		"tool_use_id", "session_id", "prompt_id", "agent_id", "agent_type",
		"transcript_path", "permission_mode", "tool_name",
		"shape", "shape.program", "shape.verb_class", "shape.argc", "shape.digest",
		// v3. One bit: the line may write files whatever its program's class.
		"shape.may_write",
		// v4. A closed word -- none, test or build -- saying a
		// recognised runner's exit status is not the line's, and a keyed
		// digest of that runner's words: 64 hex characters, never the words.
		"shape.status_masked", "shape.runner_digest",
		// v6. A closed word -- test or build -- naming the list the digested
		// runner is on.
		"shape.runner_kind",
		// v11 (STORE-SCHEMA11). after_run, on a line whose stages run after
		// its runner's pipeline: a count and two bits (afterRunKeys), never a
		// path or a word of the line; null on every other line.
		"shape.after_run",
		// v2. Hostnames only: the extractor returns a canonical hostname or
		// nothing, so neither list can carry a path, a query or a credential.
		// They are here rather than under shape because the report joins on
		// them and a nested list is harder to read back than a top-level one.
		"hosts", "ssh_hosts",
		// v3, RESERVED and not yet written. host_source says which entries of
		// `hosts` were read from a URL-valued field and which were extracted
		// from command text -- a closed two-value enum, so it can carry no
		// text. rule_match is the rule-match layer's verdict, an object whose
		// shape that layer owns; it is reserved here so that layer adds
		// behaviour rather than a second schema bump. Both are null on every
		// record this build writes.
		// file_label is the label layer's reservation: what the file a call
		// named LOOKS LIKE, from a closed vocabulary, never the path. Null on
		// every record this build writes.
		"host_source", "rule_match", "file_label",
		// D173b. One bit: whether the call's input named rashomon's store
		// root. The root is compared and dropped, never stored.
		"store_named",
		// v3. A keyed digest of the directory its command starts in: 64 hex
		// characters, never the path.
		"cwd_digest",
		// v4. An integer: which runner lists decided the shape.
		"rules_version",
		// v5. The writing binary's version, then the declaration's v5 keys
		// (store.DeclarationV5), every one present and null until the change
		// that fills it lands. The command and the paths are stored masked
		// and capped once captured; the objects below them (command_cut,
		// masked spans, target, edit_marks_before) hold offsets, closed words,
		// counts and checked values, never free text.
		"writer",
		"command", "command_bytes", "command_cut", "masked", "command_withheld",
		"cwd", "project", "file_path", "written_paths", "written_paths_complete",
		"target", "edit_marks_before",
		"written_paths_withheld", "file_path_withheld", "cwd_withheld", "project_withheld",
		"target_withheld", "edit_marks_before_withheld", "prompt_id_withheld",
		"agent_id_withheld", "agent_type_withheld", "hosts_withheld", "ssh_hosts_withheld",
		"harness_id", "harness_tool_name", "declared_via",
	}
	// omittedWhenFalseKeys are the declaration keys that are present only when
	// true: location_unread (call schema 9, 5.14b), a bit about the parse, and
	// launch and probe_only (call schema 10, LAUNCH-ANY1 and #52), bits about the
	// words, and start_shown (call schema 12, rulings 129, 130 and 133), a bit
	// about the words and the disk. The places a key is absent where the fact
	// is false, so the key sets above stay the ones every record carries, and
	// these are allowed beside them.
	omittedWhenFalseKeys = []string{"location_unread", "launch", "probe_only", "start_shown"}

	executionKeys = []string{
		"type", "schema_version", "seq", "recorded_at_unix_ms",
		"tool_use_id", "session_id", "tool_name",
		// v2. An enum from a closed set, an integer parsed out of a fixed
		// prefix, a boolean, and the client's own millisecond count. None can
		// carry a substring of a tool response: the failure MESSAGE is read to
		// produce exit_code and has no field it could be assigned to.
		"outcome", "exit_code", "is_interrupt", "duration_ms",
		// v2. A keyed digest of the executed input: 64 hex characters, fixed
		// width, and the only thing that survives reading tool_input on the
		// post path.
		"executed_digest",
		// v3, RESERVED. See the note on the declaration list.
		"rule_match",
		// v3. One bit: whether a Bash call's tool_response names a background
		// task. The id and the rest of the response are never decoded.
		"backgrounded",
		// v4. The shape's status_masked and runner_digest for the line as it
		// ran: a closed word and a keyed digest, never the words.
		"status_masked", "runner_digest",
		// v6. The shape's runner_kind for the line as it ran: a closed word.
		"runner_kind",
		// v8. The runner's words in its row of the binary's lists, and the
		// stage of the pipe that hid its status: closed words the binary
		// ships, never a substring of the command (D229).
		"runner_name", "masked_by",
		// v4. An integer: which runner lists decided them.
		"rules_version",
		// v5. The writing binary's version, then the execution's v5 keys
		// (store.ExecutionV5), every one present and null until the change
		// that fills it lands. The failure class, output evidence and gate
		// output are closed words, booleans and counts computed from text
		// that is never stored.
		"writer",
		"executed_command", "executed_command_reason", "executed_command_bytes",
		"executed_command_cut", "executed_masked",
		"failure", "output_evidence", "edit_marks", "head_after", "gate_output", "credmech",
		"executed_command_withheld", "failure_withheld", "output_evidence_withheld",
		"edit_marks_withheld", "head_after_withheld",
		"harness_id", "harness_tool_name", "declared_via", "outcome_source", "failure_type",
		"mcp_server_source",
		// v6, P5A. The sha256 of the file a named write names, read after
		// the call: 64 hex, fixed width, and null below record_scope v5
		// with the content fields, since an unkeyed digest of a small file
		// can be confirmed by guessing it.
		"content_sha256",
		// v11 (STORE-SCHEMA11). The check by file state's digest of the post's
		// table, one word for whether the call moved a listed file, the count
		// of folders its walk skipped, and a gate run's summary counts
		// (gateCountsKeys): null where the post filled none, and null below
		// record scope v5 with the content fields (store.GateExecution).
		"tree_state", "call_state", "tree_skipped", "gate_counts",
	}
	// gateOutputKeys are a gate run's gate_output keys (card GATEOUT-WIRE1):
	// three closed words -- the result kind, the parser's program name and,
	// for unread, why -- the whole of what survives the post reading the
	// run's output. Every other call's gate_output is null, so they are not
	// in executionKeys, which is an ordinary call's key set; the store check
	// allows them on any execution.
	gateOutputKeys = []string{"gate_output.kind", "gate_output.parser", "gate_output.reason"}
	// gateCountsKeys are a gate run's gate_counts keys (STORE-SCHEMA11): the
	// number its summary line printed beside each outcome word, at record
	// scope v5 only. Every other call's gate_counts is null, so, as with
	// gateOutputKeys, the store check allows them on any execution and they
	// are not in executionKeys. A literal list, so a word the code adds is
	// named here as off the list.
	gateCountsKeys = []string{"gate_counts.failed", "gate_counts.passed", "gate_counts.skipped",
		"gate_counts.deselected", "gate_counts.xfailed", "gate_counts.xpassed", "gate_counts.errors"}
	// afterRunKeys are shape.after_run's keys (STORE-SCHEMA11): a count and
	// two bits. Every other line's after_run is null, so the store check
	// allows them on any declaration and they are not in declarationKeys.
	afterRunKeys = []string{"shape.after_run.paths", "shape.after_run.unnamed", "shape.after_run.unread"}

	terminalKeys = []string{
		"type", "schema_version", "seq", "recorded_at_unix_ms",
		"tool_use_id", "session_id", "outcome", "reason",
		// v5. Which invocation wrote this terminal: call or post, set only
		// on a flush_failed marker. Null on an ordinary closing terminal.
		"phase",
		// v5. The writing binary's version, and nothing else.
		"writer",
	}
	coverageKeys = []string{
		"type", "schema_version", "recorded_at_unix_ms",
		"session_id", "install_id", "phase", "state", "reason", "hook_entry", "probe",
		// v2. The working directory, which is the novelty baseline's project
		// key. Metadata of the same class as transcript_path, which this store
		// has always kept verbatim. Note what is still absent: Coverage has no
		// numeric field, so the rule that a run whose instrumentation failed
		// cannot report a count is untouched.
		"cwd",
	}
	gapKeys = []string{
		"type", "schema_version", "recorded_at_unix_ms",
		"session_id", "reason", "from_unix_ms", "to_unix_ms", "removed_records",
		// v2. A keyed HMAC of the forgotten host, empty for a window forget.
		// Not the hostname: the report must recognise the host again while
		// `forget --host` must make the name leave the store's bytes.
		"host_digest",
	}
	// forgotten-hosts.ndjson at the store root: one record per forget --host,
	// whatever it removed. The keyed digest and nothing else -- the name it
	// was given must leave the store, as it does for a gap.
	forgottenHostKeys = []string{
		"type", "schema_version", "recorded_at_unix_ms", "host_digest",
	}
	// The verify checkpoint (schema 5, card 2.4 D92) the Stop hook's recap
	// appends to records.ndjson: verify.Checkpoint's keys and the objects
	// keyPaths descends into. Its lists (gates, claims, spec_verdicts,
	// integrity.unresolved, background_in_flight, practice.not_applicable)
	// are arrays, whose elements keyPaths does not walk.
	checkpointKeys = []string{
		"type", "schema_version", "critical", "seq", "recorded_at_unix_ms",
		"session_id", "prompt_id", "agent_id",
		"point", "point_seq", "point_tool_use_id", "task_ref",
		"verify_version", "rules_version", "spec_digest", "spec_trust",
		"recording", "project_root",
		"gates", "gates_omitted", "claims", "claims_omitted",
		"spec_verdicts", "spec_verdicts_omitted",
		"integrity", "integrity.unresolved", "integrity.counts", "integrity.counts.tests_delta",
		"integrity.counts.skips_added", "integrity.counts.suppressions_added",
		"integrity.unknown_marks", "integrity.unread_bases", "integrity_omitted",
		"background_in_flight", "background_omitted",
		"practice", "practice.practice_version", "practice.score", "practice.components",
		"practice.components.gates", "practice.components.claims", "practice.components.spec",
		"practice.components.integrity", "practice.components.hygiene", "practice.not_applicable",
		"practice_omitted", "record_green", "written", "written_omitted", "written_unknown",
		// Card RC-8: the Stop's pins, a closed row word, two bits and a keyed
		// digest of the inferred gate's directory and words, never a word of the
		// command. The gates' tree pins (counts, a bit and a closed bind word)
		// sit on the gates array's elements, which keyPaths does not walk.
		"stop", "stop.row", "stop.inferred", "stop.inferred.argv_digest",
		"stop.inferred.learned", "stop.inferred.pending", "stop.indexed",
		"truncated",
	}
	// specEventKeys are a spec_event's keys (card SPEC-RULES-STOP1): the
	// rule's id and its spec file's digest, never a command's text.
	specEventKeys = []string{
		"type", "schema_version", "critical", "seq", "recorded_at_unix_ms", "session_id",
		"reason", "event", "rule_id", "source_digest", "landed_seq",
	}
	// afterHitKeys are an after_hit's keys (card SPEC-RULES1 1b, #216 ruling
	// 1): the rule's id and its spec file's digest, how the After call
	// ended and where, never a command's text.
	afterHitKeys = []string{
		"type", "schema_version", "critical", "seq", "recorded_at_unix_ms", "session_id",
		"event", "rule_id", "source_digest", "landed_seq", "exit_code", "foreground", "cwd_digest", "maybe",
	}
	// thenCheckKeys are a then_check's keys (card ORDER-LIVE1): the rule's id,
	// its spec file's digest, the seq and the verdict, never a command's text.
	thenCheckKeys = []string{
		"type", "schema_version", "critical", "seq", "recorded_at_unix_ms", "session_id",
		"rule_id", "source_digest", "landed_seq", "then",
	}
	// planCheckKeys are a plan_check's keys (card W-M2.6 hook half): the
	// covering rules' ids, three counts and the covered paths as keyed
	// digests, never a path or a word of the plan.
	planCheckKeys = []string{
		"type", "schema_version", "critical", "seq", "recorded_at_unix_ms", "session_id",
		"landed_seq", "rule_ids", "named", "planned", "matched", "path_digests",
	}
	// unitBriefMissKeys are a unitbrief_miss's keys (card m2-unitbrief-hook1
	// D7): the edit's seq, the unit as a keyed digest and the reason, never
	// a path, a unit's name or a word of a brief.
	unitBriefMissKeys = []string{
		"type", "schema_version", "critical", "seq", "recorded_at_unix_ms", "session_id",
		"landed_seq", "unit", "reason",
	}
	// conflictCheckKeys are a conflict_check's keys (card m2-seam1 D4): the
	// edit's seq, the index commit, the file as a keyed digest and the rows,
	// never a word of the prompt; a row's unit path is empty below scope v5.
	conflictCheckKeys = []string{
		"type", "schema_version", "critical", "seq", "recorded_at_unix_ms", "session_id",
		"landed_seq", "commit", "file", "rows",
	}
	// outcomeJoinKeys are an outcome_join's keys (card BG-OUTCOME phase 1):
	// a background call's id and how it ended, never the notification's text.
	outcomeJoinKeys = []string{
		"type", "schema_version", "critical", "seq", "recorded_at_unix_ms", "session_id",
		"tool_use_id", "outcome", "exit_code", "outcome_source", "parser_version",
	}
	// instructionsKeys are an instructions record's keys (PF-HD9): which file
	// of instructions loaded, why and its digest, never a word of it.
	instructionsKeys = []string{
		"type", "schema_version", "critical", "seq", "recorded_at_unix_ms", "session_id",
		"prompt_id", "agent_id", "file_path", "memory_type", "load_reason", "trigger_file_path", "globs_count", "file_sha256",
		"prompt_id_withheld", "agent_id_withheld", "file_path_withheld", "trigger_file_path_withheld",
	}
)

func TestH13_RecordKeySetsAreClosed(t *testing.T) {
	e := newEnv(t)
	e.watched(testSession)
	e.mustHook(defaultPayload().build(t))
	e.mustPost(defaultPost().build(t))
	e.probe("end", testSession)

	// A path-naming tool as well as the Bash call defaultPayload builds.
	//
	// Without this second declaration the item is blind to one whole class of
	// regression. shape.Label returns the empty string for Bash, so a Bash
	// declaration's file_label is null whatever the hook path does with the
	// field -- and a null is indistinguishable from a value nobody wrote. The
	// allowlist comparison cannot see it either: it compares the schema
	// document against the static slice above, never against a record.
	pathCall := defaultPayload()
	pathCall.ToolName = "Read"
	pathCall.ToolUseID = "toolu_2"
	pathCall.ToolInput = map[string]any{"file_path": "/home/u/.ssh/id_rsa"}
	e.mustHook(pathCall.build(t))

	for _, d := range e.declarations(testSession) {
		assertKeySet(t, d, declarationKeys)
	}
	assertKeySet(t, e.executions(testSession)[0], executionKeys)
	assertKeySet(t, e.terminals(testSession)[0], terminalKeys)
	// The post phase writes a coverage record like any other phase, and phase
	// is a key the allowlist already carries: a new phase adds no key.
	for _, phase := range []string{"start", "call", "post", "end"} {
		assertKeySet(t, e.coverage(testSession, phase)[0], coverageKeys)
	}
}

// TestH13_RecordWidthIsIndependentOfInputSize is the assertion that survives an
// encoding. A canary search proves only that one literal is absent, which any
// base64 or hex or chunked representation defeats; a record whose serialized
// width does not move when the input grows by three orders of magnitude cannot
// be carrying the input.
//
// The premise is guarded first. Width is allowed to depend on argument count,
// which is a count and not content, so the two commands are constructed to have
// the same program and the same argc and to differ only in how many bytes the
// argument occupies.
func TestH13_RecordWidthIsIndependentOfInputSize(t *testing.T) {
	e := newEnv(t)
	short := "echo " + strings.Repeat("a", 20)
	long := "echo " + strings.Repeat("a", 20480)

	decls := e.declarationsAfter(short, long)
	a, b := decls[0], decls[1]

	argcA, _ := nested(a, "shape.argc")
	argcB, _ := nested(b, "shape.argc")
	if argcA != argcB {
		t.Fatalf("premise broken: argc differs (%v vs %v), so width is allowed to differ", argcA, argcB)
	}
	progA, _ := nested(a, "shape.program")
	progB, _ := nested(b, "shape.program")
	if progA != progB {
		t.Fatalf("premise broken: program differs (%v vs %v)", progA, progB)
	}

	if len(a.raw) != len(b.raw) {
		t.Errorf("record width tracks input size: %d bytes for a %d-byte command, %d bytes for a %d-byte command",
			len(a.raw), len(short), len(b.raw), len(long))
	}
}

// TestH13_CanaryNeverReachesDisk is the second line of defence, and only that.
//
// The canary is placed everywhere a command line carries a value that is not
// the program. An argument is the obvious place, and was once the only one
// here -- which left blind the place a parser that finds the program by
// skipping what cannot be one is likeliest to go wrong: a redirect whose
// operator the tokenizer emits as two tokens, so that skipping "the operator
// and the word after it" skips the operator's second half and keeps the word.
// That shipped once, and put a redirect target's filename in the program field
// of the store and of every render.
func TestH13_CanaryNeverReachesDisk(t *testing.T) {
	const canary = "CANARY-7f3a1e2b-must-not-persist"
	for _, tc := range []struct{ name, command string }{
		{"argument", "echo " + canary},
		{"redirect target after >&", ">& /tmp/" + canary + " ls"},
		{"redirect target after >|", ">| /tmp/" + canary + " ls"},
		{"redirect target after <>", "<> /tmp/" + canary + " ls"},
		{"here-string", "<<< " + canary + " cat"},
		{"process substitution", "<(cat /tmp/" + canary + ") ls"},
		// Each of these put data in the program field once, from inside a
		// construct the program search skipped into without parsing.
		{"array assignment", "arr=(/tmp/" + canary + " /x) ; ls"},
		{"heredoc body", "<<EOF\n" + canary + " line\nEOF"},
		{"redirect then heredoc body", "> /tmp/out.txt <<'EOF'\n" + canary + "\nEOF"},
		{"arithmetic substitution", "n=$(( " + canary + " % 97 ))"},
		{"arithmetic command", "(( " + canary + " > 3 ))"},
		{"zsh >>| target", ">>| /tmp/" + canary + " ls"},
		{"zsh >&| target", ">&| /tmp/" + canary + " ls"},
		{"backtick in assignment", "x=`cat /tmp/" + canary + "`"},
		{"append assignment", "PATH+=:/tmp/" + canary},
		{"quoted brace", "'{' /tmp/" + canary},
		{"comment", "#" + canary + " comment"},
		// Each of these is a word the tokenizer split where the shell does
		// not, or two operators it joined across a blank.
		{"numeric glob inside the command word", "/tmp/" + canary + "-<1-3>/run.sh --prod"},
		{"process substitution glued to the command word", "/tmp/" + canary + "<(true) --flag"},
		{"computed command word", "$x:gs/" + canary + "//"},
		{"blank between > and |", "> | grep " + canary + " f"},
		{"a NUL before a comment", "\x00#" + canary + " ls"},
		{"a line joined by U+00A0", "git\u00a0push\u00a0" + canary},
		{"function definition with a redirect between the names", canary + " >x deploy_prod () { ls; }"},
		// A redirect with no target, words that can never name a program, a
		// separator inside a group, and a control byte that is not a NUL.
		{"a redirect with ; for its target", "> ; /tmp/" + canary + " x"},
		{"a directory in command position", "/tmp/" + canary + "/ --prod"},
		{"a user's home directory", "~" + canary},
		{"zsh's ^ negation", "/usr/bin/^" + canary},
		{"a separator inside $( ) between function names", canary + " $(x; y) () { ls; }"},
		{"a C0 control where a redirect target belongs", ">\x01 /tmp/" + canary},
		// A redirect whose target is another redirect, and a quote bash and
		// zsh read differently hiding a function definition's ().
		{"a redirect then a redirect", "> > /tmp/x " + canary},
		{"$$' read two ways", canary + " $$'\\' () { ls; }'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.watched(testSession)

			p := defaultPayload()
			p.ToolInput = map[string]any{
				"command":     tc.command,
				"description": canary,
				"nested":      map[string]any{"deep": canary},
			}
			res := e.hook(p.build(t))
			if res.exitCode != 0 {
				t.Fatalf("exit code %d, want 0", res.exitCode)
			}
			e.probe("end", testSession)
			// Every form of the report: they render the same records through
			// different code, and a renderer is exactly where a field nobody
			// meant to print gets printed. --redact is the one written to be
			// pasted somewhere public.
			repJSON := e.run("", nil, "report", "--json", "--session", testSession)
			repText := e.run("", nil, "report", "--session", testSession)
			repRedact := e.run("", nil, "report", "--redact", "--session", testSession)

			// watch consents to record scope v5, where written_paths holds
			// the files a line's redirects name, as the line names them
			// (card 1.2w): a target the user agreed to record. The canary
			// may stand there as that whole path, and in no other field,
			// file or output.
			for rel, f := range walkStore(t, e.home) {
				if bytes.Contains(withoutWrittenPath(t, f.body, "/tmp/"+canary), []byte(canary)) {
					t.Errorf("%s contains the canary", rel)
				}
			}
			// Hook stdout and stderr are written to Claude Code's debug log,
			// which puts them on disk just as surely as the store does. And
			// report is output.
			for name, s := range map[string]string{
				"hook stdout":     res.stdout,
				"hook stderr":     res.stderr,
				"report --json":   repJSON.stdout,
				"report text":     repText.stdout,
				"report --redact": repRedact.stdout,
			} {
				if strings.Contains(s, canary) {
					t.Errorf("%s contains the canary", name)
				}
			}
		})
	}
}

// TestGO1f_StdoutSentinelNeverLands is the canary above, extended to the one
// place the post now reads tool output: a gate run's stdout and stderr, and a
// failure event's error after its first line (card GATEOUT-WIRE1). The post
// decodes them into a buffer it clears, classifies, and keeps three closed
// words; the sentinel reaches no store file, neither hook stream and no form
// of the report.
func TestGO1f_StdoutSentinelNeverLands(t *testing.T) {
	const canary = "CANARY-go1f-5b8e0c3d-must-not-persist"
	for _, tc := range []struct {
		name  string
		event string
		body  map[string]any
	}{
		{"stdout", "PostToolUse", map[string]any{"tool_response": map[string]any{"stdout": canary + "\nok  \tpkg\t0.01s\n", "stderr": ""}}},
		{"stderr", "PostToolUse", map[string]any{"tool_response": map[string]any{"stdout": "running 1 test\n", "stderr": canary + "\n"}}},
		{"failure error", "PostToolUseFailure", map[string]any{"error": "Exit code 1\n" + canary + "\nFAIL\tpkg\t0.01s\n", "is_interrupt": false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.watched(testSession)
			pre := defaultPayload()
			pre.ToolInput = map[string]any{"command": "go test ./..."}
			if res := e.hook(pre.build(t)); res.exitCode != 0 {
				t.Fatalf("hook exit code %d, want 0", res.exitCode)
			}
			body := map[string]any{"hook_event_name": tc.event, "session_id": testSession, "transcript_path": "/tmp/transcripts/sess-1.jsonl",
				"cwd": "/tmp/project", "permission_mode": "default", "tool_name": "Bash", "tool_use_id": testToolUseID,
				"tool_input": map[string]any{"command": "go test ./..."}}
			for k, v := range tc.body {
				body[k] = v
			}
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			res := e.post(string(raw))
			if res.exitCode != 0 {
				t.Fatalf("post exit code %d, want 0", res.exitCode)
			}
			e.probe("end", testSession)
			xs := e.executions(testSession)
			if len(xs) != 1 {
				t.Fatalf("premise: %d executions, want one", len(xs))
			}
			if kind, _ := nested(xs[0], "gate_output.kind"); kind == nil {
				t.Fatalf("premise: the execution has no gate_output kind; the sweep would prove nothing")
			}
			// The key set, closed: the read adds gate_output's three words and
			// nothing else.
			assertKeySet(t, xs[0], append(append([]string(nil), executionKeys...), gateOutputKeys...))
			repJSON := e.run("", nil, "report", "--json", "--session", testSession)
			repText := e.run("", nil, "report", "--session", testSession)
			repRedact := e.run("", nil, "report", "--redact", "--session", testSession)
			for rel, f := range walkStore(t, e.home) {
				if bytes.Contains(f.body, []byte(canary)) {
					t.Errorf("%s contains the canary", rel)
				}
			}
			for name, s := range map[string]string{
				"post stdout":     res.stdout,
				"post stderr":     res.stderr,
				"report --json":   repJSON.stdout,
				"report text":     repText.stdout,
				"report --redact": repRedact.stdout,
			} {
				if strings.Contains(s, canary) {
					t.Errorf("%s contains the canary", name)
				}
			}
		})
	}
}

// withoutWrittenPath is body with every written_paths entry equal to path
// taken out of each line that is a JSON object holding the list. Any other
// line, and any other field, is searched as it was written.
func withoutWrittenPath(t *testing.T, body []byte, path string) []byte {
	t.Helper()
	lines := bytes.Split(body, []byte("\n"))
	for i, line := range lines {
		var rec map[string]any
		if json.Unmarshal(line, &rec) != nil {
			continue
		}
		list, ok := rec["written_paths"].([]any)
		if !ok {
			continue
		}
		kept := []any{}
		for _, v := range list {
			if v != path {
				kept = append(kept, v)
			}
		}
		rec["written_paths"] = kept
		b, err := json.Marshal(rec)
		if err != nil {
			t.Fatal(err)
		}
		lines[i] = b
	}
	return bytes.Join(lines, []byte("\n"))
}

// TestH12_InternalErrorCoverageCarriesNoCount covers the failure half of H-12
// -- a panic at store.write, which the record names as recovered_panic; the
// SIGTERM half is in h12_signal_test.go.
//
// The guarantee is structural: store.Coverage has no field that could hold a
// count, so a run whose instrumentation failed cannot report a number even by
// mistake. This assertion is what stops someone adding one later.
func TestH12_InternalErrorCoverageCarriesNoCount(t *testing.T) {
	e := newEnv(t)
	e.watched(testSession)
	res := e.hook(defaultPayload().build(t), "RASHOMON_FAULT="+pointStoreWrite+":plain_panic")
	if res.exitCode != 0 {
		t.Fatalf("exit code %d, want 0", res.exitCode)
	}

	cov := e.coverage(testSession, "call")
	if len(cov) != 1 {
		t.Fatalf("got %d call coverage records, want 1", len(cov))
	}
	assertKeySet(t, cov[0], coverageKeys)
	if got := cov[0].str("state"); got != "unverified" {
		t.Errorf("state is %q, want \"unverified\"", got)
	}
	if got := cov[0].str("reason"); got != "recovered_panic" {
		t.Errorf("reason is %q, want \"recovered_panic\"", got)
	}
}
