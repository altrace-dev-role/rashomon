// Package studio is the review screen: a person's correction, what the agent
// was given against what it did, the guard compiled from it, and a replay of
// that guard.
package studio

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/altrace-dev-role/rashomon/enterprise/compiler"
	"github.com/altrace-dev-role/rashomon/enterprise/exporters"
)

//go:embed sample/episodes.json
var sampleEpisodes []byte

// Attempt is one recorded change the guard is replayed over.
type Attempt struct {
	Label string   `json:"label"`
	Lines []string `json:"lines"` // the list's lines, or the changed paths
	// Accepted is what the repository's own check said of this change. It is
	// recorded, never worked out from the rule: a rule that graded itself
	// would always be right.
	Accepted bool `json:"accepted"`
}

// input is one episode as stored.
type input struct {
	ID       string           `json:"id"`
	Given    []string         `json:"given"`
	Rule     compiler.Rule    `json:"rule"`
	Findings []string         `json:"findings"`
	Verdicts string           `json:"verdicts"` // where Accepted came from
	Attempts []Attempt        `json:"attempts"`
	Bundle   exporters.Bundle `json:"bundle"`
}

// Episode is one inbox entry with everything the screen shows.
type Episode struct {
	ID         string               `json:"id"`
	Given      []string             `json:"given"` // A: what the agent was given
	Correction exporters.Correction `json:"correction"`
	Rule       compiler.Rule        `json:"rule"`
	Provenance compiler.Provenance  `json:"provenance"`
	Findings   []string             `json:"findings"`
	Artifacts  []compiler.Artifact  `json:"artifacts"`
	Replay     Replay               `json:"replay"`
	Verdicts   string               `json:"verdicts"`
	Skipped    []exporters.Skipped  `json:"skipped"`
}

func build(in input) (Episode, error) {
	cs, skipped := exporters.Corrections(in.Bundle)
	if len(cs) != 1 {
		return Episode{}, fmt.Errorf("studio: %s: %d corrections, want 1", in.ID, len(cs))
	}
	c := cs[0]
	p := compiler.Provenance{Repo: c.Repo, PR: c.PR, Commit: c.Fix.SHA}
	if len(c.Reviews) > 0 {
		p.Reviewer = c.Reviews[0].Body
	}
	arts, err := compiler.Compile(in.Rule, p)
	if err != nil {
		return Episode{}, err
	}
	attempts := in.Attempts
	if fix := fixAttempt(in.Rule, c.Fix); len(fix.Lines) > 0 {
		attempts = append(attempts, fix)
	}
	rp, err := Run(in.Rule, p, in.Findings, attempts)
	if err != nil {
		return Episode{}, err
	}
	_, untrusted := exporters.Records(in.Bundle)
	for _, s := range untrusted {
		if strings.HasPrefix(s.What, "comment ") {
			skipped = append(skipped, s)
		}
	}
	return Episode{ID: in.ID, Given: in.Given, Correction: c, Rule: in.Rule, Provenance: p, Findings: in.Findings,
		Artifacts: arts, Replay: rp, Verdicts: in.Verdicts, Skipped: skipped}, nil
}

// Sample is the made-up episodes the studio opens with.
func Sample() ([]Episode, error) {
	var ins []input
	if err := json.Unmarshal(sampleEpisodes, &ins); err != nil {
		return nil, err
	}
	var out []Episode
	for _, in := range ins {
		e, err := build(in)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}
