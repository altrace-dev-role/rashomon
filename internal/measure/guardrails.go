package measure

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// SessionRow is one line of the input of `rashomon measure guardrails`: one
// session of one group (a lesson, or a note pattern) with the arm it ran
// under and what it measured (LEARNING.md section 11). Tokens is null when
// the transcript's usage was not read; the other numbers are the session's.
// Good is the pair going the way the group aims: the note's named target
// touched in the next five acts, or the lesson not recurring.
type SessionRow struct {
	Group       string `json:"group"`
	Arm         string `json:"arm"`
	Developer   string `json:"developer"`
	Repo        string `json:"repo"`
	Completed   bool   `json:"completed"`
	Good        bool   `json:"good"`
	Interrupted bool   `json:"interrupted"`
	Turns       int    `json:"turns"`
	Calls       int    `json:"calls"`
	WallMS      int64  `json:"wall_ms"`
	Tokens      *int64 `json:"tokens"`
	Corrections int    `json:"corrections"`
}

// ReadSessions reads the rows, one JSON object per line, blank lines left
// out. A row with no group, an arm that is not holdout or treated, or a
// negative count is refused with its line number.
func ReadSessions(r io.Reader) ([]learn.Session, error) {
	var out []learn.Session
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var row SessionRow
		if err := json.Unmarshal(line, &row); err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		if row.Group == "" || (row.Arm != learn.ArmHoldout && row.Arm != learn.ArmTreated) ||
			row.Turns < 0 || row.Calls < 0 || row.WallMS < 0 || row.Corrections < 0 {
			return nil, fmt.Errorf("line %d: a row needs a group, an arm of holdout or treated, and no negative count", n)
		}
		tokens := int64(-1)
		if row.Tokens != nil && *row.Tokens >= 0 {
			tokens = *row.Tokens
		}
		out = append(out, learn.Session{Group: row.Group, Arm: row.Arm, Developer: row.Developer, Repo: row.Repo,
			Completed: row.Completed, Good: row.Good, Interrupted: row.Interrupted, Turns: row.Turns,
			Calls: row.Calls, WallMS: row.WallMS, Tokens: tokens, Corrections: row.Corrections})
	}
	return out, sc.Err()
}

// Guardrails writes the report: for each group, in the order its first row
// appears, the effect with its interval, the interruption rates per arm and
// the five guardrails, then the groups flagged. It reads only the rows it is
// given. Lines are at most 80 columns.
func Guardrails(w io.Writer, rows []learn.Session) error {
	var order []string
	by := map[string][]learn.Session{}
	for _, r := range rows {
		if _, ok := by[r.Group]; !ok {
			order = append(order, r.Group)
		}
		by[r.Group] = append(by[r.Group], r)
	}
	if len(order) == 0 {
		_, err := fmt.Fprintln(w, "no sessions: nothing to measure")
		return err
	}
	var flagged []learn.Pattern
	fmt.Fprintf(w, "treated against holdout, per session; guardrail interval %.0f%%,\n"+
		"cluster bootstrap over developers\n", 100*(1-learn.GuardAlpha))
	for _, g := range order {
		p := learn.PatternOf(g, by[g])
		writePattern(w, p)
		if p.Flag {
			flagged = append(flagged, p)
		}
	}
	for _, p := range flagged {
		fmt.Fprintf(w, "FLAGGED %s: effect %+.3f but it breaks %d guardrail(s);\n"+
			"    kept as it is for a person to decide, never promoted or hidden\n", clipTo(p.Group, 40), p.Effect, len(p.Broken))
	}
	return nil
}

func writePattern(w io.Writer, p learn.Pattern) {
	fmt.Fprintf(w, "%s: holdout %d sessions, treated %d\n", clipTo(p.Group, 50), p.Holdout, p.Treated)
	if p.Defined {
		iv := "too few developers for an interval"
		if p.Interval.OK {
			iv = fmt.Sprintf("[%+.3f, %+.3f]", p.Interval.Lo, p.Interval.Hi)
		}
		fmt.Fprintf(w, "    effect %+.3f (good %.0f%% / %.0f%%) %s\n", p.Effect,
			100*p.HoldoutGood, 100*p.TreatedGood, iv)
		fmt.Fprintf(w, "    interrupted %.0f%% / %.0f%%\n", 100*p.HoldoutInterrupted, 100*p.TreatedInterrupted)
	}
	for _, g := range p.Guards {
		if g.Status == learn.GuardNone {
			fmt.Fprintf(w, "    %-20s %s\n", g.Name, g.Status)
			continue
		}
		bound := "no bound"
		if g.Interval.OK {
			bound = fmt.Sprintf("upper %+.3f", g.Interval.Hi)
		}
		fmt.Fprintf(w, "    %-20s %-9s harm %+.3f, margin %+.2f, %s\n", g.Name, g.Status, g.Harm, g.Margin, bound)
	}
}

// clipTo is s cut to n bytes with "..." where it was.
func clipTo(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}
