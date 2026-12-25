// Package shape derives the recorded shape of a tool call.
//
// This package is the only one that looks inside tool_input, and it exists so
// that exactly one package has to be audited to believe the no-content
// guarantee.
// Everything it returns is drawn from a closed vocabulary, a count or a keyed
// digest, with four exceptions, each returned by one named function: the
// hostnames a call names (Hosts), which the report lists and forget --host
// matches as written; the path a file-changing tool names (DeclaredPath),
// which the declaration carries so that a reader can tell which file a call
// touched; the write targets a Bash line names (WrittenPaths), which the
// declaration carries for the same reader; and a shell tool's command line
// (CommandLine), which a post matches against the spec's rules in memory and
// no record stores. No other substring of the input reaches a result.
//
// Every function here that takes a tool_input (Derive, LeadingDirectory,
// Hosts, Label, DeclaredPath, WrittenPaths, CommandLine) requires one JSON value that json.Valid
// accepts, as the tool_input span of a payload hookio.Intake returned is. Its
// fields are located by jsonscan.Field, which trusts that validation: on bytes
// that did not pass it, a field can be found where a decoder would have
// refused the whole input, bytes after the object among them.
package shape

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"
	"path"
)

// Verb classes. A closed set: an unrecognized program is "execute" and an
// unrecognized tool is "unknown", so the vocabulary never grows to fit the
// input and can never carry a value from it.
const (
	VerbRead    = "read"
	VerbWrite   = "write"
	VerbNetwork = "network"
	VerbExecute = "execute"
	VerbVCS     = "vcs"
	VerbPackage = "package"
	VerbAgent   = "agent"
	VerbMCP     = "mcp"
	VerbUnknown = "unknown"

	// VerbTest is a shell call whose command position holds a recognised
	// test runner (testCommands). It is decided against a fixed list, and the
	// words that decided it are compared and dropped: the record carries the
	// word "test" and nothing else, so `go test ./secret/...` and `go test`
	// store the same class.
	VerbTest = "test"
)

// VerbClasses is the vocabulary, for the schema enum test to compare against,
// for the reason Labels() exists: a closed set that is not exported through a
// function drifts from the published schema in silence.
func VerbClasses() []string {
	return []string{
		VerbRead, VerbWrite, VerbNetwork, VerbExecute, VerbVCS,
		VerbPackage, VerbAgent, VerbMCP, VerbUnknown, VerbTest,
	}
}

// Shape is the derived description of one tool call.
//
// Program and Argc are pointers because "we could not tell" is a real outcome
// and has to be distinguishable from a real answer. A command that will not
// tokenize has an unknown argument count, which is null -- never 0, because 0
// is a count and we do not have one.
type Shape struct {
	Program   *string `json:"program"`
	VerbClass string  `json:"verb_class"`
	Argc      *int    `json:"argc"`
	Digest    string  `json:"digest"`

	// MayWrite is set on a shell call whose line may write files whatever
	// its class says (v3; see mayWrite): `find . -delete` is class read and
	// deletes, `grep -rl x | xargs sed -i` is read and rewrites. One bit, and
	// only the bit: the words that set it are compared and dropped. Always
	// false on a tool that is not a shell, whose class already says what it
	// does, and on a record written before v3, which could not say.
	MayWrite bool `json:"may_write"`

	// Launch reports a shell line one of whose commands may start a gate's
	// run that no runner list names: a script, or a shell running a script
	// or a line (launches; card LAUNCH-ANY1), past the line's first program
	// too, so `mkdir -p out && ./run-tests.sh` launches and `goslot.sh
	// status` and `bash -n x.sh` do not. One bit, read from the words and
	// dropped. json:"-": the declaration carries it as its own key, launch,
	// present only when true (call schema 10), beside location_unread. In
	// MayWrite's padding, so a shape is no larger.
	Launch bool `json:"-"`

	// PyLaunch reports a line whose record names python on which a command
	// launches or a Python file runs (pyLaunches; card PY-FILE of 11-27), read
	// by the hooks beside Launch (HookLaunch). Never kept, under no key of its
	// own, so the launch bit stays Launch's. In the same padding.
	PyLaunch bool `json:"-"`

	// Probe reports a shell line of nothing but probes, each asking whether
	// programs are installed and running none (probes; issue #52): which or
	// type with a name, or command -v or -V with one, so `which pytest` and
	// `which jq; type -P yq` are probes and `which pytest && pytest -q`,
	// whose exit is pytest's, is not. One bit, read from the words and
	// dropped. json:"-": the declaration carries it as its own key,
	// probe_only, present only when true (call schema 10), beside launch.
	Probe bool `json:"-"`

	// StatusMasked says whether a recognised build or test runner on a shell
	// line has an exit status the line does not return (see statusMasked):
	// the line exits 0 when the runner fails, or the same either way, or (from
	// rules version 26) a command before the runner can fail and the line then
	// ends 0, or at an end that is not known, with the runner not run.
	// MaskedTest for `make test 2>&1 | tail -40` or `make test &`,
	// MaskedBuild for `make release; ls dist`, MaskedNone for a line read to
	// its end on which every runner's failure is the line's and no path that
	// ends 0 leaves the runner out, or which has no runner. The call's own
	// outcome is recorded as it was; this says that, for the runner, an ok
	// outcome is not a pass. A closed word, decided against fixed lists whose
	// words are compared and dropped.
	//
	// Null on a tool that is not a shell, on a line that could not be read
	// to its end or on which the parser is not sure the runner's status
	// reaches the line's, and on a record written before this field existed,
	// which could not say: each is "not known", never "none".
	StatusMasked *string `json:"status_masked"`

	// RunnerDigest is the keyed digest of the words of that hidden runner,
	// or, when none is hidden, of the runner whose failure the line returns
	// (the last, if several) -- redirections left out, and from
	// VerdictFlagsRulesVersion a test runner's verdict flags (verdictDrop). It
	// lets a reader tell that a later `make test` or `make test && echo ok`
	// ran the same runner as an earlier `make test 2>&1 | tail`, whose whole
	// lines digest apart, and that `pytest -q` ran the runner `pytest` did. A
	// record written before that version digested every word: DeriveWritten
	// gives a line's digest as such a record has it.
	// Null when there is no such runner, when two runners are hidden (no one
	// later run follows both up), and when a cd, pushd or popd ran before it
	// past the line's leading fold, since where it ran is then not known. The
	// leading cd steps the program search steps over are passed over, read
	// or not, at most MaxLeadingCd of them: past that bound no step is, and
	// a runner after the steps is null (RES-10); nor is any step where the
	// line's two readings step over different ones (agreedFold). Where it ran
	// is the cwd digest's to say.
	RunnerDigest *string `json:"runner_digest"`

	// RunnerKind names the list RunnerDigest's runner is on: RunnerTest or
	// RunnerBuild. Set exactly when RunnerDigest is, from the same runner, so
	// a reader that finds the digest finds the kind (D9). It is the field
	// that says a line ran a test runner whatever followed the runner:
	// `go test ./... && echo ok` is class package and masked none (B27).
	// Null wherever RunnerDigest is, and on a record written before schema
	// 6, which could not say.
	RunnerKind *string `json:"runner_kind"`

	// RunnerName names the runner RunnerDigest digests, in the words of the
	// row it is on in the runner lists: "python3 -m pytest" for `python3 -u -m
	// pytest -q tests/`, "go test" for `go test ./...`, "make" for `make
	// release`. The binary's own string, read from its list by the row's
	// index (runnerRow): never a substring of the command, so an argument, a
	// path or a program that no row names is not in it, and a line whose
	// runner no row names has none -- null, never a word of the line. Set
	// exactly when RunnerDigest is, from the same runner (D229).
	//
	// json:"-": the declaration does not carry it. The execution record does,
	// as runner_name (call schema 8), where verify reads it to name the
	// runner and to key gateout's tables by it.
	RunnerName *string `json:"-"`

	// MaskedBy names the stage of a pipe that hid the runner's status when
	// the line is masked (status_masked test or build) by a pipeline: one of
	// MaskedByWords. A stage that keeps the runner's summary (MaskedByKeeps:
	// `tail` without -c or --bytes, `tee`, a bare `cat`) when every stage
	// after the runner is one, else the first stage that drops it (head,
	// grep, wc, sort, cut, or other for any command no list names). Null when
	// the line is not masked, when the runner is hidden by something that is
	// not a pipe (`|| true`, `; echo $?`, `&`), and wherever RunnerName is
	// null. json:"-" for the reason RunnerName is (D229).
	MaskedBy *string `json:"-"`

	// AfterRun is what the line does past RunnerDigest's runner (rule 9,
	// item 10): a count and two bits, no word of the line. Set only where
	// RunnerDigest is and a stage runs after that runner's pipeline, or where
	// the line names no runner and a stage runs after the pipeline of its
	// first command that launches (a wrapper's, item 11a2), that command's
	// -c line's own stages past its run among them where it is a shell's -c
	// (card -C ORDER); null on every other record. The declaration carries
	// it from call schema 11 (STORE-SCHEMA11), always present.
	AfterRun *AfterRun `json:"after_run"`
}

// Derive builds the shape of a call to toolName with the given raw tool_input.
//
// key is the per-install HMAC key. Two installs holding different keys produce
// different digests for identical input, so a store cannot be used as a lookup
// table against a dictionary of known commands.
func Derive(toolName string, toolInput json.RawMessage, key []byte) Shape {
	// A record below schema 5 has no field for the cut, and the hook writes
	// those: see DeriveCut, which is what a writer that can carry it calls.
	s, _ := DeriveCut(toolName, toolInput, key)
	return s
}

// DeriveCut is Derive, and whether the shape was derived from a shell line
// read only in part: to the token bound (RES-9) or past the leading-cd fold
// (RES-10), where the hook records the start directory as unknown. What
// follows the cut is unknown rather than absent, so a path or a host the
// line names there is not in what was derived, and a reader must not take a
// short list for a complete one. It is schema 5's shape.truncated (Archive
// 85.3.10, "Token or cd bound"), which P-11 serialises; a v4 record does not
// carry it. Always false for a tool that is not a shell.
func DeriveCut(toolName string, toolInput json.RawMessage, key []byte) (Shape, bool) {
	s, cut, _ := deriveCut(toolName, toolInput, key)
	return s, cut
}

// Dirs is what a reading of a shell line holds about the directories it
// runs in, beside its shape (DeriveWithDirs).
type Dirs struct {
	// Leading is the leading `cd DIR &&` directories, LeadingDirectory's own
	// answer.
	Leading []string
	// Unread is the view of the leading cd steps the program search steps
	// over where leadingRun reads none of them (unreadFold): "" where the
	// steps are read, past MaxLeadingCd or not, and where there are none.
	Unread string
	// GitC is the DIR of a `git -C DIR` that is the first command past the
	// leading run, read by LeadingDirectory's word rules: git runs there,
	// not where the line started. "" otherwise.
	GitC string
	// Later reports a line that may run in a second directory past where it
	// starts: a cd, pushd or popd word anywhere past the leading run, or a
	// line read only in part or uncertainly, whose rest is unknown.
	Later bool
}

// DeriveWithDirs is DeriveCut, plus Dirs, which this already read while
// deriving the shape. shape.go's own reading of the program search
// (pshaped, perr) is exactly LeadingDirectory's starting point, so a caller
// that wants both does not tokenize the program search a second time just to
// get what this function already held. The hook reads a declaration through
// DeriveDeclared, the form of this whose runner digest is of the words as
// written.
func DeriveWithDirs(toolName string, toolInput json.RawMessage, key []byte) (s Shape, cut bool, d Dirs) {
	return deriveCut(toolName, toolInput, key)
}

// DeriveWritten is Derive, and the runner digest the line had as written: the
// one a record written before VerdictFlagsRulesVersion carries, whose
// runner's words kept the verdict flags (verdictDrop). Where the reading left
// no word out, it is the shape's own RunnerDigest and the line is read once;
// where it left one out, the line is read a second time keeping every word,
// so that the old grouping comes back with the old words: `pytest -q x ||
// pytest x` was two runners. Nothing of the second reading is kept but that
// digest. verify reads a gate's line through it, so that a run recorded
// before 28 is compared with the gate's words as that run's version wrote
// them.
func DeriveWritten(toolName string, toolInput json.RawMessage, key []byte) (Shape, *string) {
	s, _, _, dropped, _ := deriveLine(toolName, toolInput, key, false)
	if !dropped {
		return s, s.RunnerDigest
	}
	w, _, _, _, _ := deriveLine(toolName, toolInput, key, true)
	return s, w.RunnerDigest
}

// DeriveDeclared is DeriveWithDirs as the pre hook writes a declaration, the
// line read once: the whole shape, the cut and the dirs are the current
// reading's, the runner group statusMasked picks with them (StatusMasked,
// RunnerKind, RunnerName, MaskedBy, AfterRun, and whether there is a runner
// digest at all), and only the runner digest's words are as written: the
// first run of that same group with every word kept, the verdict flags among
// them, as every rules version before VerdictFlagsRulesVersion digested it
// (writtenDigest). Where no word was left out, that is the shape's own
// digest, so a line with no verdict flag is DeriveWithDirs. The group is not
// taken from the reading as written, since the two readings group a line's
// runs apart where they differ only by a verdict flag, and the after_run, the
// masking and the pick go with the grouping that the execution's reading
// (Derive) has: `pytest -q x | tail; pytest x | tail; sed -i s/a/b/ f` as
// written hides two runners and has no after_run, so the sed would stand
// before the run its pass is read from; and `pytest -q a | tail; pytest a &&
// make build` as written picks `pytest -q a`, where the reading picks `make
// build`. `(pytest -q x || pytest x) | tail` has the digest of `pytest -q x`
// on its declaration, with the reading's kind, name and masking. verify has
// both: the execution's runner as it ran, and the declaration's words as
// written, which is what a family learned before VerdictFlagsRulesVersion is
// keyed by. The hook's Capture and Locate both read a declaration's shape
// through this one function, so no caller of theirs puts the current digest
// on a declaration.
func DeriveDeclared(toolName string, toolInput json.RawMessage, key []byte) (Shape, bool, Dirs) {
	s, cut, d, _, declared := deriveLine(toolName, toolInput, key, false)
	s.RunnerDigest = declared
	return s, cut, d
}

// deriveCut is DeriveCut and DeriveWithDirs's shared body: deriveLine at the
// current rules.
func deriveCut(toolName string, toolInput json.RawMessage, key []byte) (Shape, bool, Dirs) {
	s, cut, d, _, _ := deriveLine(toolName, toolInput, key, false)
	return s, cut, d
}

// deriveLine derives the shape, the cut and the dirs; dropped, whether a
// runner's words left a verdict flag out (listReading.dropped); and declared,
// the shape's runner digest with the words of its group's first run as
// written (statusMasked's written), nil exactly where the shape's is.
// written keeps every word, as a record before VerdictFlagsRulesVersion did
// (DeriveWritten).
func deriveLine(toolName string, toolInput json.RawMessage, key []byte, written bool) (s Shape, cut bool, d Dirs, dropped bool, declared *string) {
	s = Shape{VerbClass: verbForTool(toolName)}

	// Only a shell tool's input carries a command line. An MCP tool or a
	// custom tool may have a "command" field with any meaning at all, and
	// tokenizing it would both misclassify the call and count tokens of
	// something that is not a shell line.
	var (
		cmd     string
		isShell bool
	)
	if s.VerbClass == VerbExecute {
		cmd, isShell = commandField(toolInput)
	}
	if !isShell {
		s.Digest = canonicalDigest(key, toolName, toolInput)
		return s, false, Dirs{}, false, nil
	}

	// A shell tool digests its command line and nothing else. Claude Code
	// attaches a free-text description to a Bash call, so a digest over the
	// whole input would move whenever the wording did and would group nothing.
	s.Digest = digest(key, toolName, cmd)

	shaped, err := tokenizeShape(cmd)
	toks := make([]string, len(shaped))
	for i, t := range shaped {
		toks[i] = t.text
	}

	// The program is looked for in the line as the shell reads it: with every
	// backslash-newline removed, which the shell does before it splits words
	// -- so `<\<newline><EOF` is a here-document and `$\<newline>{x}` an
	// expansion -- and with a $'...' string read to its first unescaped quote
	// (tokenizeProgram), which does the joining. argc is counted over the
	// tokens above, as it always was.
	pshaped, perr := tokenizeProgram(cmd)

	// A line read only to the token bound is as uncertain as one the lexer
	// stopped in: what follows is unknown, not absent.
	uncertain := perr == errUncertain || perr == errTokenBound
	ctl := controlByte(cmd)
	// The line's list reading, made when the python body, the masked status
	// or the launch rule first asks for it and shared by all of them, and the
	// set the lines a shell's -c runs are read in (listReading): the line is
	// lexed three times, whichever of them read it, and each -c line once.
	reading := &listReading{cmd: cmd, written: written}
	reading.pyDone = true // reading.py stays false unless the kept program names python
	// A line whose program cannot be named, or which the lexer could not
	// read to its end, may write: nobody saw what it runs.
	s.MayWrite = true
	if i, ok := keptProgram(pshaped, uncertain, ctl); ok {
		prog := path.Base(pshaped[i].text)
		reading.py = keptPython(cmd, prog, true)
		s.Program = &prog
		s.MayWrite = perr != nil || mayWrite(pshaped, i)
		if perr == nil {
			if w, ok := pythonBodyWrites(reading, pshaped, i); ok {
				s.MayWrite = w
			}
		}
		s.VerbClass = verbForProgram(prog)
		// A call asked to run in the background is a test run like the one
		// Claude Code moves there itself (row T87). Its launch is told apart
		// by the execution's Backgrounded bit, never by a class of its own.
		if runsTests(pshaped, i, prog, perr == nil) {
			s.VerbClass = VerbTest
		}
	}
	if err == nil {
		n := len(dropLeadingAssignments(toks))
		s.Argc = &n
	}
	// A line holding a control byte names no directory, as LeadingDirectory
	// says: the shell does not split it where the tokenizer does, so `cd
	// /repo\r` never enters /repo, and it has no unread fold either, since
	// the program search does not read it, and no git -C either. Where the
	// line cannot be read, dirs is empty too.
	var dirs []string
	if !ctl {
		dirs, _ = leadingRun(pshaped, perr)
	}
	// leadingRun reads every step of a leading run or none of it, so where it
	// reads none, any step the program search stepped over is unread.
	var unread string
	if !ctl && len(dirs) == 0 {
		unread = unreadFold(pshaped, uncertain)
	}
	d = Dirs{Leading: dirs, Unread: unread}
	if !ctl {
		d.GitC, d.Later = pastLeadingRun(pshaped, len(dirs), perr)
	}
	s.StatusMasked, s.RunnerDigest, s.RunnerKind, s.RunnerName, s.MaskedBy, s.AfterRun, declared = statusMasked(reading, key, pshaped[:leadingFold(pshaped, uncertain)])
	s.Launch = launches(reading)
	s.PyLaunch = pyLaunches(reading)
	s.Probe = probes(cmd)
	cut = err == errTokenBound || perr == errTokenBound || len(dirs) > MaxLeadingCd
	cut = cut || reading.cutWithin() // the lines a shell's -c runs are past their bound together
	return s, cut, d, reading.dropped, declared
}

// controlByte reports a line holding a control byte, in which no word can be
// vouched for whatever the program search found.
//
// A carriage return is a word character to the shell and whitespace to the
// tokenizer, so a line holding one is split where the shell does not split
// it. A NUL ends the C string every consumer of the line receives, argv and
// bash -c alike, so nothing after it is read -- and the tokenizer took
// `\x00#hunter2` for a word rather than a comment, and a NUL for a redirect's
// target so that the real target was named. The other C0 controls and DEL are
// word bytes to the shell that nobody types into a command meaning a word.
// Tab and newline are the shell's own separators and are read as such.
func controlByte(cmd string) bool {
	for i := 0; i < len(cmd); i++ {
		if c := cmd[i]; c < 0x20 && c != '\t' && c != '\n' || c == 0x7f {
			return true
		}
	}
	return false
}

// dropLeadingAssignments removes a `FOO=bar` prefix, which is environment
// setting rather than the program being run. Only the token count changes; no
// assignment value is read.
//
// argc has always been counted without this prefix. Finding the program no
// longer needs it dropped, but the count still does: without it the same
// command counts differently depending on which build recorded it.
func dropLeadingAssignments(toks []string) []string {
	for len(toks) > 0 && isAssignment(toks[0]) {
		toks = toks[1:]
	}
	return toks
}

// commandField reports the `command` string of a tool input, which is the only
// field any tool is read for. A tool input that is not an object, or has no
// string `command`, simply has no command line.
func commandField(raw json.RawMessage) (string, bool) {
	s, ok := inputField(raw, "command")
	if !ok {
		return "", false
	}
	return stringValue(raw, s)
}

// digest is HMAC-SHA256 over the tool name and a body, hex encoded. Its width
// is fixed at 64 characters regardless of how large the body was, which is what
// lets a record's serialized length be independent of the size of what it
// describes.
//
// body is written through a buffer of at most 4 KiB rather than converted
// whole: []byte(body) would copy the whole command line, 8 MiB at the payload
// cap, to hash it once (RES-9's memory test counts that copy). A body that
// fits is copied once, as the conversion did.
//
// A digest is not a secret and authenticates nothing, which is why the report
// compares digests with == rather than hmac.Equal (S1 review, 2026-10-13). The
// key hides a command's text from whoever reads the store; the digest itself
// is an equality key between two records of the same install, both already
// in the reader's hands. No comparison of two digests decides access, and a
// timing difference could tell its observer only whether two records it has
// already read match -- which the comparison's result tells it anyway.
func digest(key []byte, toolName, body string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(toolName))
	m.Write([]byte{0})
	buf := make([]byte, min(len(body), 4<<10))
	for len(body) > 0 {
		n := copy(buf, body)
		m.Write(buf[:n])
		body = body[n:]
	}
	return hex.EncodeToString(m.Sum(nil))
}

// CWDDigest is the keyed digest of the working directory a call was declared
// in: HMAC under the same per-install key as the shape digest, so two calls'
// directories compare equal or not and a store cannot be tested against a
// guessed path. The empty string for an empty cwd, which is "not known" and
// digests to nothing rather than to the digest of nothing.
//
// The domain is a name no tool can have -- it starts with a NUL -- so a
// directory never digests equal to a tool call whose input happens to be the
// same bytes.
func CWDDigest(key []byte, cwd string) string {
	if cwd == "" {
		return ""
	}
	return digest(key, "\x00cwd", cwd)
}

// UnreadCWDDigest is the location of a call whose leading cd steps the
// program search steps over and LeadingDirectory does not read: fold is
// DeriveWithDirs's unread view of them. Where the runner started is then not
// known, so the location is keyed on what is, the payload's cwd and the fold,
// under the same key as CWDDigest, in a domain of its own. The two domains'
// streams differ at their fourth byte -- CWDDigest's name is followed by the
// NUL digest writes, this one's by "-unread" -- so no read directory's digest
// equals an unread one. The same fold from the same cwd is one location;
// another cwd or another fold is another. Never "": where there is no
// payload cwd its caller, hook.Locate, records "" itself and does not call
// it, since keyed on the fold alone one line run in two projects would be
// one location. The body is the cwd, a NUL,
// then the fold: a path holds no NUL, so the cwd decodes one way, and the
// fold's words hold none either, since a line holding a control byte folds
// nothing (controlByte). Only a payload cwd no directory can have, one with a
// NUL in it, could make two bodies alike.
func UnreadCWDDigest(key []byte, cwd, fold string) string {
	return digest(key, "\x00cwd-unread", cwd+"\x00"+fold)
}

// canonical re-encodes JSON so that two inputs differing only in key order or
// insignificant whitespace digest identically: it writes to w the bytes
// json.Marshal gives for raw decoded into any, without building them
// (canonEncoder), and reports false for input that is not valid JSON, which
// is digested as received. The decode into any is the one RES-5 allows,
// kept for digest compatibility until a streaming canonicaliser passes
// RES-48.
func canonical(raw json.RawMessage, w hash.Hash) bool {
	if len(raw) == 0 {
		return false
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	e := canonEncoder{w: w}
	e.value(v)
	e.flush()
	return true
}

// canonicalDigest is the digest of a non-shell tool input: the HMAC of the
// tool name and canonical(toolInput), streamed into the MAC.
func canonicalDigest(key []byte, toolName string, toolInput json.RawMessage) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(toolName))
	m.Write([]byte{0})
	if !canonical(toolInput, m) {
		m.Write(toolInput)
	}
	return hex.EncodeToString(m.Sum(nil))
}
