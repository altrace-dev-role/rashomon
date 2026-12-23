package payload

import "errors"

// Reply is what a hook asks of the agent, before an adapter puts it in the
// agent's words. The zero Reply asks for nothing.
type Reply struct {
	// Continue asks an agent that is stopping to keep working, and is the
	// reason it is given.
	Continue string
	// Deny refuses the act the event declares, and is the reason given.
	Deny string
	// Context is words added to what the model reads.
	Context string
}

// ErrNoChannel reports a reply the event has no way to carry. A caller that
// gets it has not delivered anything, and must not record that it did.
var ErrNoChannel = errors.New("payload: the event has no channel for this reply")

// ErrMixed reports a reply that asks for more than one thing.
var ErrMixed = errors.New("payload: a reply asks for one thing")

// Ask is the one thing a reply asks for.
type Ask uint8

const (
	AskNothing Ask = iota
	AskContinue
	AskDeny
	AskContext
)

// Ask is what r asks for. A reply that asks for two things is ErrMixed: an
// agent honours one of them, and the caller would record both as delivered.
func (r Reply) Ask() (Ask, error) {
	ask, n := AskNothing, 0
	for _, w := range []struct {
		words string
		ask   Ask
	}{{r.Continue, AskContinue}, {r.Deny, AskDeny}, {r.Context, AskContext}} {
		if w.words != "" {
			ask = w.ask
			n++
		}
	}
	if n > 1 {
		return AskNothing, ErrMixed
	}
	return ask, nil
}
