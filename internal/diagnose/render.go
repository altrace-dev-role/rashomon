package diagnose

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// shown bounds the clusters printed of one bucket; the JSON holds every one.
const shown = 5

// headings say what each bucket is a change to.
func heading(bucket string) string {
	switch bucket {
	case GateSpec:
		return "Require a check (gate_spec)"
	case BoundaryPolicy:
		return "Draw a line (boundary_policy)"
	case GraphIndex:
		return "Show what depends on what (graph_index)"
	case DevexEnv:
		return "Fix the environment, not the prompt (devex_env)"
	case ContinuityDelivery:
		return "Deliver what is already known (continuity_delivery)"
	}
	return "Teach it, against a holdout (behavioral_lesson)"
}

// Text prints the report for a person.
func Text(w io.Writer, r Report) error {
	b := bufio.NewWriter(w)
	fmt.Fprintf(b, "%s, the last %s: %s read, %d clean\n", line(r.Repo, 300), plural(r.WindowDays, "day"), plural(r.SessionsScanned, "session"), r.CleanSessions)
	for _, s := range r.Warnings {
		fmt.Fprintf(b, "Warning: %s\n", line(s, 300))
	}
	if r.SessionsScanned == 0 {
		fmt.Fprintln(b, "No agent session of this project was found in the window.")
		return b.Flush()
	}
	fmt.Fprintf(b, "Spend: %s estimated at API list prices; at least %s of it on repeated failures, in %s\n",
		dollars(r.TotalSpendNanos), dollars(r.WastedSpendNanos), plural(r.WastedTurns, "turn"))
	if r.SessionsUnpriced > 0 {
		fmt.Fprintf(b, "  the cost of %s is not known and is not in these figures\n", plural(r.SessionsUnpriced, "session"))
	}
	if r.SessionsUnread > 0 {
		fmt.Fprintf(b, "  %s could not be read\n", plural(r.SessionsUnread, "session"))
	}
	fmt.Fprintf(b, "Held: graph %s, workspace %s, spec %s\n", graphWord(r), held(r.WorkspacePresent), held(r.SpecPresent))
	fmt.Fprintf(b, "Left out: %s, %s of outside tools, %s, %s\n", plural(r.Outages, "outage"), plural(r.External, "failure"),
		plural(r.Routine, "routine nonzero exit"), plural(r.OneOff, "mistake")+" made once")
	if c := r.Corrections; c != (Corrections{}) {
		fmt.Fprintf(b, "Corrections: %s, %s, %s, %s; a call refused more than once can draft a boundary_policy rule, which --out-pack DIR writes\n",
			plural(c.Interrupted, "interrupt"), plural(c.Rejected, "refusal"), plural(c.Blocked, "rule block"), plural(c.PushedBack, "pushback"))
	}
	if r.CorrectionDrafts > 0 {
		fmt.Fprintf(b, "  %s below from what you corrected\n", plural(r.CorrectionDrafts, "rule draft"))
	}
	if len(r.Clusters) == 0 {
		fmt.Fprintln(b, "\nNo mistake was made twice.")
		return b.Flush()
	}
	for _, bucket := range Buckets {
		n := r.BucketCounts[bucket]
		if n == 0 {
			continue
		}
		fmt.Fprintf(b, "\n%s: %d\n", heading(bucket), n)
		printed := 0
		for i := range r.Clusters {
			if c := &r.Clusters[i]; c.Bucket == bucket && printed < shown {
				printed++
				writeCluster(b, c)
			}
		}
		if n > printed {
			fmt.Fprintf(b, "  and %d more; --json lists them\n", n-printed)
		}
	}
	return b.Flush()
}

func writeCluster(b *bufio.Writer, c *Cluster) {
	fmt.Fprintf(b, "\n  %s", c.Title)
	if c.Where != "" {
		fmt.Fprintf(b, " (%s)", line(c.Where, 300))
	}
	fmt.Fprintf(b, "\n    %s in %s (%s); %s, %s wasted\n", plural(c.Episodes, "time"), plural(c.Sessions, "session"),
		strings.Join(c.Agents, ", "), dollars(c.WastedNanos), plural(c.WastedTurns, "turn"))
	if c.Evidence != "" {
		fmt.Fprintf(b, "    saw: %s\n", line(c.Evidence, 120))
	}
	fmt.Fprintf(b, "    why: %s\n", c.Reason)
	fmt.Fprintf(b, "    basis: G=%d %s, A=%d %s told, D=%d\n", bit(c.Basis.G), c.Basis.Holds, bit(c.Basis.A),
		plural(c.Basis.Exposed, "session"), c.Basis.D)
	fmt.Fprintf(b, "    do: %s\n", c.Action)
	switch {
	case c.Gate != nil:
		fmt.Fprintf(b, "    draft: %s gate `%s`\n", c.Gate.Kind, line(join(c.Gate.Argv), 300))
	case c.Rule != nil && c.Rule.Command != nil:
		fmt.Fprintf(b, "    draft: %s `%s`\n", c.Rule.Kind, line(join(c.Rule.Command.Argv), 300))
	case c.Rule != nil:
		fmt.Fprintf(b, "    draft: %s %s\n", c.Rule.Kind, line(strings.Join(c.Rule.Paths, ", "), 300))
	case c.Lesson != "":
		fmt.Fprintf(b, "    draft: %s\n", c.Lesson)
	}
	if p := c.Preview; p != nil {
		fmt.Fprintf(b, "    preview: catches %s, %s across %s\n", plural(p.MatchedFailures, "past failure"),
			plural(p.FalseBlocks, "false block"), plural(p.CleanSessions, "clean session"))
	}
}

func graphWord(r Report) string {
	if r.GraphPresent && r.GraphStale {
		return "of another commit"
	}
	return held(r.GraphPresent)
}

func held(ok bool) string {
	if ok {
		return "yes"
	}
	return "no"
}

func bit(ok bool) int {
	if ok {
		return 1
	}
	return 0
}

// dollars is nanodollars to the cent, and an amount under one said to be.
func dollars(nano int64) string {
	if nano > 0 && nano < 5_000_000 {
		return "<$0.01"
	}
	cents := (nano + 5_000_000) / 10_000_000
	return fmt.Sprintf("$%d.%02d", cents/100, cents%100)
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func join(words []string) string { return strings.Join(words, " ") }
