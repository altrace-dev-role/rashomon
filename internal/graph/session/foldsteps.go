package session

import (
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// FoldSteps is LEARNING.md section 13's fold over the neutral trace: a pure
// function of the steps, its output the Frontier the record fold also
// writes. It fills Session and Intents only. The root, Intents[0], is the
// first Said step whose Origin is OriginPerson, a queued prompt included;
// a hook-written summary (OriginUnknown) is never an intent, so it never
// becomes the root, and a compaction is no step the fold reads, so the root
// is carried across it by being the first. StatedAt is the step's place in
// the input, from 1. Every string is an id or a digest, never the words.
//
// The trace carries no standing instruction, no plan item, no decision, no
// check and no lesson, so the Frontier fields for those stay empty here and
// are not guessed.
func FoldSteps(steps []trace.Step) Frontier {
	f := newFrontier("")
	for i, s := range steps {
		if f.Session == "" {
			f.Session = s.Session
		}
		if !isIntent(s) {
			continue
		}
		n := len(f.Intents)
		f.Intents = append(f.Intents, IntentRef{
			ID:       string(graph.PromptNodeID(f.Session, n+1)),
			Digest:   graph.ContentDigest([]byte(s.Text)),
			StatedAt: int64(i + 1),
			Status:   ReqOpen,
		})
	}
	return canon(f)
}

// isIntent: words the person wrote in the main conversation.
func isIntent(s trace.Step) bool {
	return s.Kind == trace.Said && s.Origin == trace.OriginPerson &&
		s.Signal == trace.SignalNone && !s.Sidechain && s.Text != ""
}
