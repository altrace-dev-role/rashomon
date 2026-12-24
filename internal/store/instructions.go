package store

import "slices"

// The load reasons Claude Code gives a file of instructions that every
// session, or every compaction, loads; any other reason is a load on demand.
const (
	LoadSessionStart = "session_start"
	LoadCompact      = "compact"
)

// instructionWordUnknown stands for a memory type or a load reason outside
// the lists below: a payload's own word is not kept.
const instructionWordUnknown = "unknown"

// NewInstructions is a load of instructions in session, stamped at its kind's
// version. It is not critical: a reader that passes it over loses no call.
func NewInstructions(sessionID string, recordedAtMS int64) *Instructions {
	return &Instructions{EventHeader: EventHeader{Type: TypeInstructions, SchemaVersion: EventSchemaVersion,
		RecordedAtMS: recordedAtMS, SessionID: sessionID}}
}

// GateInstructions holds e to the record scope and the field caps, in the
// order GateDeclaration and CapDeclaration run. At any scope but v5 the two
// paths are null with their *_withheld keys saying no_consent, and the file's
// digest is null with no key, as an execution's content_sha256 is. A memory
// type or a load reason this build does not know is kept as "unknown".
func GateInstructions(e *Instructions, scope string) {
	if scope != RecordScopeV5 {
		e.FilePath = unconsented(e.FilePath, &e.FilePathWithheld)
		e.TriggerFilePath = unconsented(e.TriggerFilePath, &e.TriggerFilePathWithheld)
		e.FileSHA256 = nil
	}
	var w withholder
	e.PromptID = w.ptr(e.PromptID, MaxIDBytes, &e.PromptIDWithheld)
	e.AgentID = w.ptr(e.AgentID, MaxIDBytes, &e.AgentIDWithheld)
	e.FilePath = w.ptr(e.FilePath, MaxPathBytes, &e.FilePathWithheld)
	e.TriggerFilePath = w.ptr(e.TriggerFilePath, MaxPathBytes, &e.TriggerFilePathWithheld)
	e.MemoryType = instructionWord(e.MemoryType, "User", "Project", "Local", "Managed")
	e.LoadReason = instructionWord(e.LoadReason, LoadSessionStart, LoadCompact, "nested_traversal", "path_glob_match", "include")
}

func instructionWord(s string, known ...string) string {
	if slices.Contains(known, s) {
		return s
	}
	return instructionWordUnknown
}

// readInstructions files an instructions line in run.
func readInstructions(run *Run, line []byte, kind string, version int) error {
	var rec Instructions
	if err := decodeAs(line, &rec, kind, version); err != nil {
		return err
	}
	run.Instructions = append(run.Instructions, rec)
	return nil
}
