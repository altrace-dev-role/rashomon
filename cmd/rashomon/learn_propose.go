package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// cmdLearnPropose is `rashomon learn propose [LESSON-ID]` (docs/autosteer/
// LEARNING.md, section 5.3): a request file for each proposed lesson, or the
// one named, holding its episodes and its template text, for the person's own
// agent to answer (the /autosteer:propose skill). This binary makes no
// connection and calls no model. The requests hold text drawn from the
// person's sessions, so an agent session is refused. Nothing runs unless a
// person types it.
func cmdLearnPropose(args []string, stdout io.Writer) error {
	if s := selfguard.AgentSignal(os.Getenv); s != "" {
		return selfguard.Refusal(s, "a request holds text drawn from your sessions", "learn propose", "written")
	}
	if err := refuseRecent("a request holds text drawn from your sessions", "learn propose", "written"); err != nil {
		return err
	}
	if len(args) > 1 {
		return errors.New("learn propose takes at most one lesson id")
	}
	id := ""
	if len(args) == 1 {
		id = args[0]
	}
	if err := refuseLearnOff(); err != nil {
		return err
	}
	l, err := openLedgerSaying(stdout)
	if errors.Is(err, store.ErrNoStore) {
		_, err = fmt.Fprintln(stdout, "nothing has been recorded here, so there is nothing to propose")
		return err
	}
	if err != nil {
		return err
	}
	res, err := learn.Propose(l, id)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%d requests written under learn/requests/\n", len(res.Written))
	for _, w := range res.Written {
		fmt.Fprintf(stdout, "    %s\n", w)
	}
	if res.NoEpisodes > 0 {
		fmt.Fprintf(stdout, "%d proposed lessons have no episodes kept and were skipped\n", res.NoEpisodes)
	}
	for _, b := range res.Barred {
		fmt.Fprintf(stdout, "lesson %s: its request is secret-shaped and was not written\n", b)
	}
	if len(res.Written) > 0 {
		fmt.Fprintf(stdout, "requests are in:\n%s\nanswers go to:\n%s\n", res.Requests, res.Responses)
		fmt.Fprintln(stdout, "/autosteer:propose has your agent answer them; then\n`rashomon learn ingest` reads the answers")
	}
	return nil
}

// cmdLearnIngest is `rashomon learn ingest`: each response the person's agent
// wrote under learn/responses/ is put through the checks a lesson's text
// passes to reach an agent, and where it passes replaces the lesson's text.
// The lesson stays at proposed, so a person still approves it at a terminal.
// A response that fails is refused by its lesson, never by quoting its text.
func cmdLearnIngest(args []string, stdout io.Writer) error {
	if s := selfguard.AgentSignal(os.Getenv); s != "" {
		return selfguard.Refusal(s, "an answer becomes the text of a lesson", "learn ingest", "changed")
	}
	if err := refuseRecent("an answer becomes the text of a lesson", "learn ingest", "changed"); err != nil {
		return err
	}
	if len(args) != 0 {
		return errors.New("learn ingest takes no argument")
	}
	if err := refuseLearnOff(); err != nil {
		return err
	}
	l, err := openLedgerSaying(stdout)
	if errors.Is(err, store.ErrNoStore) {
		_, err = fmt.Fprintln(stdout, "nothing has been recorded here, so there is nothing to ingest")
		return err
	}
	if err != nil {
		return err
	}
	res, err := learn.Ingest(l)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%d lessons reworded, %d already so, %d answers refused\n",
		len(res.Applied), len(res.Unchanged), len(res.Refused))
	for _, r := range res.Refused {
		fmt.Fprintf(stdout, "refused %s:\n", r.ID)
		for _, line := range wrapAt(r.Reason, 76) {
			fmt.Fprintf(stdout, "    %s\n", line)
		}
	}
	if len(res.Applied) > 0 {
		fmt.Fprintln(stdout, "they are still at proposed: `rashomon learn approve ID`\napproves one at a terminal")
	}
	return nil
}

// wrapAt breaks s into lines of at most width bytes at spaces; a word longer
// than the width stands alone.
func wrapAt(s string, width int) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(s) {
		if cur != "" && len(cur)+1+len(w) > width {
			lines = append(lines, cur)
			cur = ""
		}
		if cur != "" {
			cur += " "
		}
		cur += w
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}
