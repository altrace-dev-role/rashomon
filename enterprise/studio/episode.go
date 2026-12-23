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
	"github.com/altrace-dev-role/rashomon/enterprise/gad"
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
	// Approvers are whose approval stood on the change, for a rule that asks
	// for one. Such a file is judged by its owners and not by CI, so there
	// Accepted is what they decided.
	Approvers []string `json:"approvers,omitempty"`
}

// input is one episode as stored.
type input struct {
	ID       string           `json:"id"`
	Given    []gad.Exposure   `json:"given"`
	Rule     compiler.Rule    `json:"rule"`
	Findings []string         `json:"findings"`
	Verdicts string           `json:"verdicts"` // where Accepted came from
	Note     string           `json:"note"`     // what was measured elsewhere
	Attempts []Attempt        `json:"attempts"`
	Bundle   exporters.Bundle `json:"bundle"`
}

// Held is the rule as the project's knowledge of itself.
type Held struct {
	GAD gad.Kind `json:"gad"`
	compiler.Rule
}

// Observed is what GitHub and CI recorded happening: the commit, the check
// that failed on it and the person's fix.
type Observed struct {
	GAD gad.Kind `json:"gad"`
	exporters.Correction
}

// Episode is one inbox entry with everything the screen shows.
type Episode struct {
	ID         string              `json:"id"`
	Given      []gad.Exposure      `json:"given"`
	Correction Observed            `json:"correction"`
	Rule       Held                `json:"rule"`
	Provenance compiler.Provenance `json:"provenance"`
	Findings   []string            `json:"findings"`
	Artifacts  []compiler.Artifact `json:"artifacts"`
	Replay     Replay              `json:"replay"`
	Verdicts   string              `json:"verdicts"`
	Note       string              `json:"note,omitempty"`
	Skipped    []exporters.Skipped `json:"skipped"`
}

// sealed is the episode's exposures with their digests, each checked.
func sealed(given []gad.Exposure) ([]gad.Exposure, error) {
	out := make([]gad.Exposure, len(given))
	for i, g := range given {
		var err error
		if out[i], err = g.Sealed(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// observed is what happened to the agent's commit: a check that failed on it,
// or, where every check passed, a review that had its line taken out.
func observed(c exporters.Correction) compiler.Check {
	if c.Check.Name == "" {
		return compiler.Check{Name: "review", Conclusion: "rejected", Commit: c.Failed.SHA}
	}
	return compiler.Check{Name: c.Check.Name, Conclusion: c.Check.Conclusion, Commit: c.Failed.SHA}
}

func build(in input) (Episode, error) {
	cs, skipped := exporters.Corrections(in.Bundle)
	if in.Rule.Shape == compiler.OwnerApproval {
		cs = exporters.ReviewCorrections(in.Bundle)
	}
	if len(cs) != 1 {
		return Episode{}, fmt.Errorf("studio: %s: %d corrections, want 1", in.ID, len(cs))
	}
	c := cs[0]
	given, err := sealed(in.Given)
	if err != nil {
		return Episode{}, fmt.Errorf("studio: %s: %w", in.ID, err)
	}
	p := compiler.Provenance{Repo: c.Repo, PR: c.PR, Commit: c.Fix.SHA, A: given, D: []compiler.Check{observed(c)}}
	if len(c.Reviews) > 0 {
		p.Reviewer = c.Reviews[0].Body
	}
	arts, err := compiler.Compile(in.Rule, p)
	if err != nil {
		return Episode{}, err
	}
	attempts := in.Attempts
	// Under an approval rule the person's fix may add nothing at all, and the
	// guard has to pass that too.
	if fix := fixAttempt(in.Rule, c.Fix); len(fix.Lines) > 0 || in.Rule.Shape == compiler.OwnerApproval {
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
	return Episode{ID: in.ID, Given: given, Correction: Observed{GAD: gad.KindD, Correction: c}, Rule: Held{GAD: gad.KindG, Rule: in.Rule}, Provenance: p, Findings: in.Findings,
		Artifacts: arts, Replay: rp, Verdicts: in.Verdicts, Note: in.Note, Skipped: skipped}, nil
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
