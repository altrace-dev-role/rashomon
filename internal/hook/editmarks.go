package hook

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/editmarks"
	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

const (
	// maxMarksBeforeBytes is the largest file a Write's pre-read counts.
	maxMarksBeforeBytes = 1 << 20
	// generatedHeadBytes is how much of a written file is read for a
	// generator's header.
	generatedHeadBytes = 1024
)

// The reasons edit_marks_before_withheld gives, beside switched_off, for a
// file a Write replaces that was not counted.
const (
	beforeOversize   = "oversize"
	beforeUnreadable = "unreadable"
)

// fillEditMarks sets rec's edit marks (W-M3.7; issue 207; PF-PG12): for an
// Edit, a MultiEdit or a Write that ended ok, landedMarks', where the person
// has turned them on. A failure event lands nothing, so it has none, and nor
// has a call that moves no id, which is most calls.
//
// Marks are scope-independent: they hold ids from a closed table and counts
// and never text of the edit, so no record scope withholds them. The user's
// switch does, and it ships off: config.json's edit_marks keeps them only when
// it is exactly "on", and no file is read for them otherwise. Absent, the
// execution carries none and says nothing, so a person who has not asked for
// them has nothing new kept. A non-empty value the person wrote that is not
// "on" is a switch they set: the execution then carries none and
// edit_marks_withheld says switched_off, where the call's own text has marks.
// A config that does not read says nothing either: no switch was read, so
// neither on nor switched off can be told, and the marks stay off (as the
// steer notes do).
//
// A Bash call's marks are gateMarks', written whatever the switch says: they
// come from the command line alone, and no content of a file is read.
func fillEditMarks(rec *store.Execution, st *store.Store, event, tool, cwd string, input []byte) {
	if event == FailureEvent || len(input) == 0 {
		return
	}
	if tool == "Bash" {
		rec.EditMarks = gateMarks(tool, input)
		return
	}
	if tool != "Edit" && tool != "MultiEdit" && tool != "Write" {
		return
	}
	cfg, err := store.ReadConfig(st.Root())
	if err != nil {
		return
	}
	switch {
	case cfg.EditMarksOn():
		rec.EditMarks = landedMarks(rec, st, tool, cwd, input)
	case cfg.EditMarksSwitchedOff():
		if editmarks.Of(tool, input) != nil || tool == "Write" && editmarks.OfWrite(input, nil) != nil {
			reason := store.WithheldSwitchedOff
			rec.EditMarksWithheld = &reason
		}
	}
}

// landedMarks is the marks of a file tool's call that ended ok: an Edit's or a
// MultiEdit's old text against its new (editmarks.Of), a Write's content
// against the counts its declaration holds (editmarks.OfWrite), and, on any of
// them, editmarks.GeneratedHeader where the file the call left has a
// generator's header. That id is the file's and no delta, so a call that moves
// nothing else carries it alone.
func landedMarks(rec *store.Execution, st *store.Store, tool, cwd string, input []byte) *store.EditMarks {
	var marks *store.EditMarks
	basis := editmarks.Basis
	if tool == "Write" {
		basis = editmarks.BasisWrite
		marks = editmarks.OfWrite(input, declaredBefore(st, rec.SessionID, store.CapID(rec.ToolUseID)))
	} else {
		marks = editmarks.Of(tool, input)
	}
	path := shape.DeclaredPath(tool, input)
	if path == nil || !generatedFile(namedFile(cwd, *path)) {
		return marks
	}
	if marks == nil {
		marks = &store.EditMarks{Added: map[string]int{}, Removed: map[string]int{}, Basis: basis, Version: editmarks.Version}
	}
	marks.Added[editmarks.GeneratedHeader] = 1
	return marks
}

// marksBefore is a declaration's edit_marks_before and its withheld reason:
// for a Write of a file in a language of the table, with the switch on, the
// counts of the file it is about to replace, empty where there is none yet.
// The file is read before the call, since nothing says afterwards what it
// held. Both are nil for any other call, and with the switch absent or not
// read; a switch the person set to another word says switched_off.
func marksBefore(st *store.Store, tool, cwd string, path *string) (map[string]int, *string) {
	if tool != "Write" || path == nil || !editmarks.Reads(*path) {
		return nil, nil
	}
	cfg, err := store.ReadConfig(st.Root())
	if err != nil {
		return nil, nil
	}
	if !cfg.EditMarksOn() {
		if cfg.EditMarksSwitchedOff() {
			reason := store.WithheldSwitchedOff
			return nil, &reason
		}
		return nil, nil
	}
	reason := beforeUnreadable
	file := namedFile(cwd, *path)
	if file == "" {
		return nil, &reason
	}
	content, err := regfile.ReadCapped(file, maxMarksBeforeBytes)
	switch {
	case err == nil:
		return editmarks.Count(*path, content), nil
	case errors.Is(err, fs.ErrNotExist):
		return map[string]int{}, nil
	case errors.Is(err, regfile.ErrOverCap):
		reason = beforeOversize
	}
	return nil, &reason
}

// declaredBefore is the edit_marks_before of the last declaration session
// holds under toolUseID, nil where there is none or it holds none. The post is
// another process than the hook that counted, so the record is what carries
// the counts; the call's own declaration is asked for by its id, since a call
// made beside it may have declared later. One pass over the session's records,
// for a Write with the switch on alone.
var declaredBeforeOnce struct {
	sync.Once
	keys *jsonscan.KeySet
}

func declaredBeforeKeys() *jsonscan.KeySet {
	declaredBeforeOnce.Do(func() {
		declaredBeforeOnce.keys = jsonscan.NewKeySet("tool_use_id", "edit_marks_before")
	})
	return declaredBeforeOnce.keys
}

type declaredMarks struct {
	ToolUseID       string
	EditMarksBefore map[string]int
}

func decodeDeclaredBefore(line []byte) (d declaredMarks, ok bool) {
	var spans [2]jsonscan.Span
	if jsonscan.Top(line, declaredBeforeKeys(), spans[:]) != nil || spans[0].Kind != jsonscan.String {
		return declaredMarks{}, false
	}
	id, err := jsonscan.DecodeString(line, spans[0])
	if err != nil {
		return declaredMarks{}, false
	}
	d.ToolUseID = id
	switch spans[1].Kind {
	case jsonscan.Absent, jsonscan.Null:
		return d, true
	case jsonscan.Object:
		m, ok := decodeIntMap(spans[1].Raw(line))
		if !ok {
			return declaredMarks{}, false
		}
		d.EditMarksBefore = m
		return d, true
	default:
		return declaredMarks{}, false
	}
}

// decodeIntMap reads a JSON object of string keys and int values from buf,
// which jsonscan.Top has already validated with json.Valid.
func decodeIntMap(buf []byte) (map[string]int, bool) {
	skip := func(i int) int {
		for i < len(buf) && (buf[i] == ' ' || buf[i] == '\t' || buf[i] == '\n' || buf[i] == '\r') {
			i++
		}
		return i
	}
	i := skip(0)
	if i >= len(buf) || buf[i] != '{' {
		return nil, false
	}
	m := map[string]int{}
	i = skip(i + 1)
	if i < len(buf) && buf[i] == '}' {
		return m, true
	}
	for i < len(buf) {
		if buf[i] != '"' {
			return nil, false
		}
		j := i + 1
		for j < len(buf) {
			if buf[j] == '\\' {
				j += 2
				continue
			}
			if buf[j] == '"' {
				break
			}
			j++
		}
		if j >= len(buf) {
			return nil, false
		}
		k, err := jsonscan.DecodeString(buf, jsonscan.Span{Off: int32(i), Len: int32(j + 1 - i), Kind: jsonscan.String})
		if err != nil {
			return nil, false
		}
		i = skip(j + 1)
		if i >= len(buf) || buf[i] != ':' {
			return nil, false
		}
		i = skip(i + 1)
		vs := i
		for i < len(buf) && buf[i] != ',' && buf[i] != '}' && buf[i] != ' ' && buf[i] != '\t' && buf[i] != '\n' && buf[i] != '\r' {
			i++
		}
		n, err := strconv.Atoi(string(buf[vs:i]))
		if err != nil {
			return nil, false
		}
		m[k] = n
		i = skip(i)
		if i >= len(buf) {
			return nil, false
		}
		if buf[i] == '}' {
			return m, true
		}
		if buf[i] != ',' {
			return nil, false
		}
		i = skip(i + 1)
	}
	return nil, false
}

func declaredBefore(st *store.Store, session, toolUseID string) map[string]int {
	if toolUseID == "" {
		return nil
	}
	var before map[string]int
	_, err := st.EachRecordOfKind(session, store.TypeDeclaration, func(line []byte) bool {
		if !bytes.Contains(line, []byte(toolUseID)) {
			return true
		}
		if d, ok := decodeDeclaredBefore(line); ok && d.ToolUseID == toolUseID {
			before = d.EditMarksBefore
		}
		return true
	})
	if err != nil {
		return nil
	}
	return before
}

// namedFile is the file a tool input's path names: as it is where it is
// absolute, else under cwd, and "" with no cwd to put it under.
func namedFile(cwd, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if cwd == "" {
		return ""
	}
	return filepath.Join(cwd, path)
}

// generatedFile reports whether the first generatedHeadBytes of file hold a
// generator's header. A file that is gone, not regular or not readable is
// none. Nothing of what was read is kept.
func generatedFile(file string) bool {
	if file == "" {
		return false
	}
	f, err := regfile.Open(file)
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck // read-only
	head, err := io.ReadAll(io.LimitReader(f, generatedHeadBytes))
	return err == nil && editmarks.Generated(head)
}

// gateMarks is the mark of a Bash call whose line weakens a gate: the one id
// shape.WeakenedGate names, counted once, on the gate_weakened basis; nil for
// any other line. It holds a constant and never a byte of the line.
func gateMarks(tool string, input []byte) *store.EditMarks {
	id := shape.WeakenedGate(tool, input)
	if id == "" {
		return nil
	}
	return &store.EditMarks{Added: map[string]int{id: 1}, Removed: map[string]int{}, Basis: shape.GateWeakenedBasis, Version: editmarks.Version}
}
