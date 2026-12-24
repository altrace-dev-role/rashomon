package hookio

import "github.com/altrace-dev-role/rashomon/internal/jsonscan"

// Instructions is what an InstructionsLoaded payload says of the file loaded.
// AgentID is "" for a load that names no agent, and GlobsCount nil for one
// that names no globs; the globs themselves are not kept.
type Instructions struct {
	FilePath, MemoryType, LoadReason, TriggerFilePath string
	PromptID, AgentID                                 string
	GlobsCount                                        *int
}

// The keys only this event carries, by slot in the key set ParseInstructions
// builds. They are not Payload's: every hook would pay to look for them.
const (
	insFilePath = iota
	insMemoryType
	insLoadReason
	insTriggerFilePath
	insGlobs
	numInsKeys
)

// ParseInstructions reads the event's own keys out of p by a second walk of
// its bytes, located and never decoded into Go values (RES-5). A key of the
// wrong type is ErrType, and nothing of the payload is returned.
func ParseInstructions(p *Payload) (Instructions, error) {
	keys := jsonscan.NewFoldKeySet("file_path", "memory_type", "load_reason", "trigger_file_path", "globs")
	own := Payload{Raw: p.Raw}
	if err := jsonscan.Top(p.Raw, keys, own.Spans[:numInsKeys]); err != nil {
		return Instructions{}, err
	}
	var in Instructions
	err := own.Strs(Into(insFilePath, &in.FilePath), Into(insMemoryType, &in.MemoryType),
		Into(insLoadReason, &in.LoadReason), Into(insTriggerFilePath, &in.TriggerFilePath))
	if err == nil {
		err = p.Strs(Into(PromptID, &in.PromptID), Into(AgentID, &in.AgentID))
	}
	if err != nil {
		return Instructions{}, err
	}
	switch globs := own.Spans[insGlobs]; globs.Kind {
	case jsonscan.Absent, jsonscan.Null:
	case jsonscan.Array:
		n := 0
		if err := jsonscan.Elements(p.Raw, globs, func(jsonscan.Span) bool { n++; return true }); err != nil {
			return Instructions{}, err
		}
		in.GlobsCount = &n
	default:
		return Instructions{}, ErrType
	}
	return in, nil
}
