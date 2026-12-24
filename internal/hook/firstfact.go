package hook

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
)

// firstFacts is found without the declared_fact rules this session was already
// told: a rule states one fact, and the agent that read it still has it. The
// steer log is read only where such a rule was met.
func (p *Post) firstFacts(found []steer.Finding) []steer.Finding {
	isFact := func(f steer.Finding) bool { return f.Kind == steer.KindFactRule && f.Pattern == pattern.DeclaredFact }
	if !slices.ContainsFunc(found, isFact) {
		return found
	}
	lines, _, _ := p.st.ReadSteer(p.sessionID)
	return slices.DeleteFunc(found, func(f steer.Finding) bool {
		given := false
		if isFact(f) {
			Given(lines, pattern.DeclaredFact, f.Key, false, func(rest string) { given = given || strings.TrimSpace(rest) == "" })
		}
		return given
	})
}
