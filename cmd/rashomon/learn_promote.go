package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
)

// learnPromoteUsage is the usage screen's entries for the two verbs that widen
// who a lesson is for, joined as learnUsage is.
const learnPromoteUsage = `  rashomon learn promote ID --to repository|organisation [--scrub]
                               move an approved lesson one tier wider, once a
                               one-time code is typed back; one whose text
                               came from tool output needs --scrub, which says
                               you have read that text
  rashomon learn share ID --out FILE
                               print one approved lesson as a bundle, with its
                               sha256, and write those same bytes to FILE once
                               a one-time code is typed back
`

// learnIDArgs reads a verb's one ID, the one flag that takes a value, which it
// requires, and, where toggle is not "", a flag that takes none.
func learnIDArgs(verb string, args []string, valued, toggle string) (id, value string, on bool, err error) {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == valued && i+1 >= len(args):
			return "", "", false, fmt.Errorf("%s needs a value", valued)
		case args[i] == valued:
			i++
			value = args[i]
		case toggle != "" && args[i] == toggle:
			on = true
		case id != "" || strings.HasPrefix(args[i], "-"):
			return "", "", false, fmt.Errorf("unknown argument %q", args[i])
		default:
			id = args[i]
		}
	}
	if id == "" || value == "" {
		return "", "", false, fmt.Errorf("learn %s needs a lesson ID and %s", verb, valued)
	}
	return id, value, on, nil
}

// cmdLearnPromote is `rashomon learn promote ID --to TIER [--scrub]`
// (PF-HD12). The lesson as it would be is shown first, and the move is made
// only once the code is typed back at the terminal, as an approval is: an
// agent's shell has none. What --scrub claims is asked there too, since the
// flag alone is a word an agent could have put on the command line.
func cmdLearnPromote(args []string, stdout io.Writer) error {
	if s := selfguard.AgentSignal(os.Getenv); s != "" {
		return selfguard.Refusal(s, "promoting a lesson widens who receives it and can clear its taint", "learn promote", "promoted")
	}
	if err := refuseRecent("promoting a lesson widens who receives it and can clear its taint", "learn promote", "promoted"); err != nil {
		return err
	}
	id, to, scrub, err := learnIDArgs("promote", args, "--to", "--scrub")
	if err != nil {
		return err
	}
	if err := refuseLearnOff(); err != nil {
		return err
	}
	l, err := openLedgerSaying(stdout)
	if err != nil {
		return err
	}
	tier := learn.ScopeTier(to)
	next, err := l.PreviewPromote(id, tier, scrub)
	if errors.Is(err, learn.ErrTaintedLesson) {
		return fmt.Errorf("%w; read it whole in `rashomon learn`, then add --scrub to say so; nothing was promoted", err)
	}
	if err != nil {
		return fmt.Errorf("%w; nothing was promoted", err)
	}
	was, _ := lessonByID(l, id)
	move := fmt.Sprintf("%s to %s", was.EffectiveScope(), next.Scope)
	taint, ask := "not marked as tool output", "to promote it from "+move
	switch {
	case was.IsTainted():
		taint = "from tool output; typing the code clears it"
		ask = "this text came from tool output; to say you have read it and promote it from " + move
	case was.TaintScrubbed || was.Tainted:
		taint = "from tool output, cleared before"
	}
	if _, err := fmt.Fprintf(stdout, "lesson %s: %s\n    %s\n    text: %s\n", id, move, next.Text, taint); err != nil {
		return err
	}
	if err := typedAtTerminal(next, ask, "promoted", "promotes"); err != nil {
		return err
	}
	if _, err := l.Promote(id, tier, scrub, time.Now()); err != nil {
		return err
	}
	if err := l.Save(); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "promoted %s to %s\n", id, next.Scope)
	return err
}

// cmdLearnShare is `rashomon learn share ID --out FILE` (PF-HD12): the bundle
// in full, then one line, the sha256 of those same bytes, as `share build`
// prints them, and nothing else on stdout. The bytes are written once all of
// it has printed and the code is typed back at the terminal. The ledger is
// opened to read, so the verb changes nothing it reads from, and rashomon's
// part ends at the file.
func cmdLearnShare(args []string, stdout io.Writer) error {
	if s := selfguard.AgentSignal(os.Getenv); s != "" {
		return selfguard.Refusal(s, "sharing a lesson exports its text outside this store", "learn share", "written")
	}
	if err := refuseRecent("sharing a lesson exports its text outside this store", "learn share", "written"); err != nil {
		return err
	}
	id, out, _, err := learnIDArgs("share", args, "--out", "")
	if err != nil {
		return err
	}
	l, err := openLedgerReadOnly()
	if err != nil {
		return err
	}
	bundle, b, sum, err := learn.BuildShareBundle(l, id, time.Now())
	if err != nil {
		return fmt.Errorf("%w; nothing was written", err)
	}
	if _, err := fmt.Fprintf(stdout, "%ssha256 %s\n", b, sum); err != nil {
		return err
	}
	ask := fmt.Sprintf("to write its bundle (sha256 %s) to %s", sum, safeText(out))
	if err := typedAtTerminal(learn.Lesson{ID: bundle.LessonID, Text: bundle.Text}, ask, "written", "shares"); err != nil {
		return err
	}
	return writeShareFile(out, b)
}
