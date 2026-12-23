package exporters

import (
	"slices"
	"strings"
)

// marked is the lines of path that c's diff marks with "+" or "-".
func marked(c Commit, path, mark string) []string {
	var out []string
	for _, f := range c.Files {
		if f.Path != path {
			continue
		}
		for _, l := range strings.Split(f.Patch, "\n") {
			if rest, ok := strings.CutPrefix(l, mark); ok {
				out = append(out, rest)
			}
		}
	}
	return out
}

// tookOut says whether fix removed, and did not put back, a line agent added.
func tookOut(agent, fix Commit, path string) bool {
	removed, kept := marked(fix, path, "-"), marked(fix, path, "+")
	return slices.ContainsFunc(marked(agent, path, "+"), func(l string) bool {
		return slices.Contains(removed, l) && !slices.Contains(kept, l)
	})
}

// objected finds the agent's last commit to the file before the comment, and
// the first commit by a person after it that takes out what that one added.
func objected(commits []Commit, r Comment) (agent, fix *Commit) {
	for _, m := range commits {
		if m.Agent && m.At.Before(r.At) && slices.Contains(paths(m), r.Path) && (agent == nil || m.At.After(agent.At)) {
			agent = &m
		}
	}
	if agent == nil {
		return nil, nil
	}
	for _, m := range commits {
		if !m.Agent && m.At.After(r.At) && tookOut(*agent, m, r.Path) && (fix == nil || m.At.Before(fix.At)) {
			fix = &m
		}
	}
	return agent, fix
}

// ReviewCorrections finds what no check caught: a reviewer of the repository
// commented on a file, and a person then took out a line the agent had added to
// it. The comment alone is not read as an objection; the removal is what shows
// one.
func ReviewCorrections(b Bundle) []Correction {
	var out []Correction
	seen := map[[2]string]int{}
	for _, r := range b.Comments {
		if !trusted(r) {
			continue
		}
		agent, fix := objected(b.Commits, r)
		if fix == nil {
			continue
		}
		pair := [2]string{agent.SHA, fix.SHA}
		i, ok := seen[pair]
		if !ok {
			i = len(out)
			seen[pair] = i
			out = append(out, Correction{Repo: b.Repo, PR: b.PR, Title: b.Title, Failed: agent, Fix: *fix})
		}
		out[i].Reviews = append(out[i].Reviews, r)
	}
	return out
}
