package main

import (
	"fmt"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/graph/session"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
)

// foldRead reads a transcript into steps; a test replaces it.
var foldRead = claudecode.ReadContent

// learnFold is `rashomon learn fold SESSION_FILE`: it folds the transcript
// (session.FoldSteps) and prints the frontier's root by reference. It
// writes nothing and delivers nothing.
func learnFold(path string, stdout io.Writer) error {
	f, err := regfile.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var steps []trace.Step
	if _, err := foldRead(f, func(s trace.Step) { steps = append(steps, s) }); err != nil {
		return err
	}
	fr := session.FoldSteps(steps)
	if len(fr.Intents) == 0 {
		fmt.Fprintln(stdout, "root: none (no line the person wrote)")
	} else {
		fmt.Fprintf(stdout, "root: %s %s\n", fr.Intents[0].ID, fr.Intents[0].Digest)
	}
	fmt.Fprintf(stdout, "person lines: %d\n", len(fr.Intents))
	fmt.Fprintln(stdout, "open tasks: not read (the trace has no plan items)")
	fmt.Fprintln(stdout, "standing instructions: not read (the trace has none)")
	return nil
}
