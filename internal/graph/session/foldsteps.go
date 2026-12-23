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
// the input, from 1: a place among steps, where the record fold's StatedAt
// is a record seq, so a frontier of this fold is never one Catch continues.
// Every string is an id or a digest, never the words.
//
// digest is the keyed digest of the person's words (intent.SaidDigest under
// the install key), as directive.Briefing takes it. The fold hashes no words
// itself: a typed line is short and low in entropy, and a plain hash of one
// is reversed by guessing the line (D160). With no digest an intent has its
// id and its place and no Digest.
//
// The trace carries no standing instruction, no plan item, no decision, no
// check and no lesson, so the Frontier fields for those stay empty here and
// are not guessed.
func FoldSteps(steps []trace.Step, digest func(string) string) Frontier {
	f := newFrontier("")
	for i, s := range steps {
		if f.Session == "" {
			f.Session = s.Session
		}
		if !isIntent(s) {
			continue
		}
		in := IntentRef{ID: string(graph.PromptNodeID(f.Session, len(f.Intents)+1)), StatedAt: int64(i + 1), Status: ReqOpen}
		if digest != nil {
			in.Digest = digest(s.Text)
		}
		f.Intents = append(f.Intents, in)
	}
	return canon(f)
}

// isIntent: words the person wrote in the main conversation.
func isIntent(s trace.Step) bool {
	return s.Kind == trace.Said && s.Origin == trace.OriginPerson &&
		s.Signal == trace.SignalNone && !s.Sidechain && s.Text != ""
}
