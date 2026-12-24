package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// learnRulesUsage is the usage screen's entries for corrections and efficacy,
// joined as learnUsage is.
const learnRulesUsage = `  rashomon learn corrections [--draft] [--json]
                               count the acts you stopped, refused or turned
                               back in the sessions learn mine has read, and
                               draft a spec rule for each one that repeats;
                               --draft prints the drafts as a spec file; reads
                               only, and gives the agent nothing
  rashomon learn efficacy [--since DUR] [--json]
                               for each rule a file of instructions states,
                               say whether that file was loaded when a call
                               broke the rule, or that it is unknown; reads
                               only
`

// cmdLearnCorrections is `rashomon learn corrections`: the kept corrections by
// act, and the rules they draft. It writes nothing.
func cmdLearnCorrections(args []string, stdout io.Writer) error {
	var draft, asJSON bool
	for _, a := range args {
		switch a {
		case "--draft":
			draft = true
		case "--json":
			asJSON = true
		default:
			return fmt.Errorf("unknown argument %q", a)
		}
	}
	if draft && asJSON {
		return errors.New("learn corrections takes one of --draft and --json; --draft is a spec file, which is JSON already")
	}
	ps := []learn.CorrectionProposal{}
	l, err := openLedgerReadOnly()
	if err != nil && !errors.Is(err, store.ErrNoStore) {
		return err
	}
	if err == nil {
		if ps, err = learn.Corrections(l); err != nil {
			return err
		}
	}
	if asJSON {
		return writeIndented(stdout, ps)
	}
	return learn.FormatCorrections(stdout, ps, draft)
}

// writeIndented prints v as indented JSON.
func writeIndented(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
