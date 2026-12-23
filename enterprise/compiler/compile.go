package compiler

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/altrace-dev-role/rashomon/enterprise/gad"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
)

// Artifact is one file the compiler writes. A skill carries knowledge (G); a
// check and a policy are run against what happens (D).
type Artifact struct {
	Name string   `json:"name"`
	Path string   `json:"path"`
	Kind gad.Kind `json:"kind"`
	Body string   `json:"body"`
}

// evidence lists what a rule rests on, one kind to a line. An absent record is
// stated, so that it is not taken for an empty one.
func evidence(r Rule, p Provenance) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- %s, this rule: knowledge row altrace-%s\n", gad.KindG, r.Slug)
	for _, e := range p.A {
		fmt.Fprintf(&b, "- %s, given to the agent: %s #%d %.19s\n", gad.KindA, note(e.Channel), e.Seq, e.Digest)
	}
	if len(p.A) == 0 {
		fmt.Fprintf(&b, "- %s: no record of what the agent was given\n", gad.KindA)
	}
	for _, c := range p.D {
		fmt.Fprintf(&b, "- %s, observed: check %q %s on %s, fixed in %s\n", gad.KindD, note(c.Name), note(c.Conclusion), note(c.Commit), p.Commit)
	}
	if len(p.D) == 0 {
		fmt.Fprintf(&b, "- %s: no observed check is recorded\n", gad.KindD)
	}
	return b.String()
}

// note is the reviewer's words as quoted evidence: one line, bounded, so a
// comment cannot lay out headings or instructions of its own in a skill.
func note(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if r := []rune(s); len(r) > 400 {
		s = string(r[:400]) + "..."
	}
	return s
}

func targets(r Rule) []string {
	if r.Shape == Protected {
		return r.Paths
	}
	return []string{r.File}
}

// Skill is what the agent reads before it edits the files the rule covers.
func Skill(r Rule, p Provenance) string {
	var how string
	switch r.Shape {
	case OwnerApproval:
		how = fmt.Sprintf("Do not add an entry to `%s` to make a check pass, even when asked to make the change it covers. "+
			"Propose the line, and ask one of these to approve the pull request: %s.", r.File, strings.Join(r.Approvers, ", "))
	case Protected:
		source := "what generates them"
		if len(r.Sources) > 0 {
			source = "`" + strings.Join(r.Sources, "`, `") + "`"
		}
		how = "Do not edit these files by hand. Change " + source + ", then regenerate."
	default:
		how = fmt.Sprintf("1. Run `%s` and keep its whole output.\n2. Copy each line you need into `%s` whole, character for character.\n"+
			"3. Run `sh .altrace/guards/%s.sh %s <that output>` before you commit.", strings.Join(r.Command, " "), r.File, r.Slug, r.File)
	}
	return fmt.Sprintf(`---
name: %s
description: %s
---

# %s

Applies to: %s

%s

## How

%s

## Where this comes from

Pull request %d of %s, fixed by a person in %s. The reviewer wrote:

> %s

## Evidence

%s`, r.Slug, strconv.Quote("Use before editing "+strings.Join(targets(r), ", ")+". "+r.Clause), r.Title,
		strings.Join(targets(r), ", "), r.Clause, how, p.PR, p.Repo, p.Commit, note(p.Reviewer), evidence(r, p))
}

// Row is the rule as a knowledge row, a candidate until a person approves it.
func Row(r Rule, p Provenance, approved bool) knowledge.Row {
	sum := sha256.Sum256([]byte(note(p.Reviewer)))
	row := knowledge.Row{
		Schema: knowledge.Schema, ID: "altrace-" + r.Slug, Kind: knowledge.KindLesson, Title: r.Title, Clause: r.Clause,
		Text:   note(p.Reviewer),
		Source: knowledge.Source{File: fmt.Sprintf("pr-%d", p.PR), Row: p.Commit, Digest: hex.EncodeToString(sum[:])},
		Status: knowledge.StatusCandidate, Tier: knowledge.TierInferred,
	}
	if approved {
		row.Status, row.Tier = knowledge.StatusApproved, knowledge.TierDeclared
	}
	for _, path := range targets(r) {
		row.AppliesTo = append(row.AppliesTo, "g:"+p.Repo+"#"+string(graph.FileID(path)))
	}
	return row
}

// Compile writes the rule's artifacts in memory.
func Compile(r Rule, p Provenance) ([]Artifact, error) {
	if err := r.Check(p); err != nil {
		return nil, err
	}
	out := []Artifact{
		{Name: "Check script", Path: ".altrace/guards/" + r.Slug + ".sh", Kind: gad.KindD, Body: Script(r, p)},
		{Name: "GitHub Action", Path: ".github/workflows/guard-" + r.Slug + ".yml", Kind: gad.KindD, Body: Action(r)},
		{Name: "Agent skill", Path: ".claude/skills/" + r.Slug + "/SKILL.md", Kind: gad.KindG, Body: Skill(r, p)},
	}
	if policy := Cedar(r); policy != "" {
		if err := ValidCedar(policy); err != nil {
			return nil, refuse("%w", err)
		}
		out = append(out, Artifact{Name: "Cedar policy", Path: ".altrace/policies/" + r.Slug + ".cedar", Kind: gad.KindD, Body: policy})
	}
	return out, nil
}

// Approve writes the artifacts and the approved knowledge row under dir,
// laid out as they would be in the repository, and returns their paths.
func Approve(dir string, r Rule, p Provenance) ([]string, error) {
	arts, err := Compile(r, p)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close() //nolint:errcheck // the root holds only a directory handle
	var out []string
	for _, a := range arts {
		if err := root.MkdirAll(filepath.Dir(a.Path), 0o755); err != nil {
			return nil, err
		}
		if err := root.WriteFile(a.Path, []byte(a.Body), 0o644); err != nil {
			return nil, err
		}
		out = append(out, a.Path)
	}
	if _, err := knowledge.WriteFile(dir, "altrace-"+r.Slug, []knowledge.Row{Row(r, p, true)}); err != nil {
		return nil, err
	}
	return append(out, knowledge.Dir+"/altrace-"+r.Slug+".json"), nil
}
