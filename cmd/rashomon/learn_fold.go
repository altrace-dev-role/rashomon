package main

import (
	"fmt"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/graph/session"
	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
)

// foldRead reads a transcript into steps; a test replaces it.
var foldRead = claudecode.ReadContent

// foldKey is the install key a root's digest is keyed under, and whether
// this machine has one: the key of the store that is there, never of one
// made to have a key.
func foldKey() ([]byte, bool) {
	st, err := openStoreForRead()
	if err != nil {
		return nil, false
	}
	return st.Key(), true
}

// learnFold is `rashomon learn fold SESSION_FILE`: it folds the transcript
// (session.FoldSteps) and prints the frontier's root by reference: its id
// and the digest of its words keyed under the install key
// (intent.SaidDigest), the digest a briefing's steer line holds for a quote,
// never a plain hash of them (D160). On a machine with no store there is no
// key, and it prints the id alone and says why. It writes nothing and
// delivers nothing. The key's source is an argument (foldKey is the verb's),
// not a package variable a test replaces: a variable holding a function
// that opens the store puts everything the store reaches in the process's
// initialisers as RES-2 reads them.
func learnFold(path string, key func() ([]byte, bool), stdout io.Writer) error {
	f, err := regfile.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var steps []trace.Step
	if _, err := foldRead(f, func(s trace.Step) { steps = append(steps, s) }); err != nil {
		return err
	}
	var digest func(string) string
	if k, ok := key(); ok {
		digest = func(w string) string { return intent.SaidDigest(k, w) }
	}
	fr := session.FoldSteps(steps, digest)
	switch {
	case len(fr.Intents) == 0:
		fmt.Fprintln(stdout, "root: none (no line the person wrote)")
	case fr.Intents[0].Digest == "":
		fmt.Fprintf(stdout, "root: %s (no digest: no store on this machine to key it)\n", fr.Intents[0].ID)
	default:
		fmt.Fprintf(stdout, "root: %s %s\n", fr.Intents[0].ID, fr.Intents[0].Digest)
	}
	fmt.Fprintf(stdout, "person lines: %d\n", len(fr.Intents))
	fmt.Fprintln(stdout, "open tasks: not read (the trace has no plan items)")
	fmt.Fprintln(stdout, "standing instructions: not read (the trace has none)")
	return nil
}
