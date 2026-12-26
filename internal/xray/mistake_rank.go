package xray

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/altrace-ai/rashomon/internal/episode"
	"github.com/altrace-ai/rashomon/internal/shape"
	"github.com/altrace-ai/rashomon/internal/trace"
)

// The signals of a repeated mistake, as the page names them.
const (
	signalCheck  = "check"
	signalGate   = "gate"
	signalRule   = "rule"
	signalYou    = "you"
	signalRevert = "revert"
	signalRetry  = "retry"
	signalTool   = "command"
)

// signalTier ranks a signal by what it tells the person, the most first: a
// check that broke or a gate the agent got round bears on whether the work is
// right, a stop is a judgement already made on it, an undone edit is work
// thrown away, and any other command that failed cost time alone.
func signalTier(signal string) int {
	order := [...]string{signalCheck, signalGate, signalRule, signalYou, signalRevert}
	if i := slices.Index(order[:], signal); i >= 0 {
		return i
	}
	return len(order)
}

// signalOf is what the group of mistakes under k says.
func signalOf(k episode.Key, g *group) string {
	switch k.Kind {
	case episode.CheckRegression:
		return signalCheck
	case episode.SelfRevert:
		return signalRevert
	}
	if slices.ContainsFunc(g.eps, func(e episode.Episode) bool { return weakens(e.Words) }) {
		return signalGate
	}
	switch {
	case k.Kind == episode.Correction && k.Detail == "block":
		return signalRule
	case k.Kind == episode.Correction:
		return signalYou
	case checks(k.Act):
		return signalCheck
	case k.Kind == episode.RetryLoop:
		return signalRetry
	}
	return signalTool
}

// line is words as the payload of a shell call, for internal/shape to read.
func line(words string) json.RawMessage {
	b, err := json.Marshal(map[string]string{"command": words})
	if err != nil {
		return nil
	}
	return b
}

// checks reports an act that tests, builds, lints or type-checks the code, by
// the runners the recorder knows.
func checks(a episode.ActSig) bool {
	if a.Class != trace.ActExec || a.Program == "" {
		return false
	}
	s := shape.Derive("Bash", line(strings.TrimSpace(a.Program+" "+a.Verb)), nil)
	return s.RunnerKind != nil || s.VerbClass == shape.VerbTest
}

// weakens reports a command that skips a check or hides its result.
func weakens(words []string) bool {
	return len(words) > 0 && shape.WeakenedGate("Bash", line(strings.Join(words, " "))) != ""
}

// argumentErrors are what a read, an edit or a search answers when its
// arguments are wrong: the words an agent's own tool prints, in lower case, and
// the names internal/episode gives the errors an adapter knows.
var argumentErrors = [...]string{"file does not exist", "no such file or directory", "no-such-file", "is greater than endline",
	"startline", "target content not found", "string to replace not found", "edit-not-found", "edit-ambiguous", "edit-no-change", "stale-write", "unread-write", "too-large", "bad-input"}

// routineRetry reports a group that is a tool called with wrong arguments and
// no more: a file that is not there, a range that ends before it begins, text
// to replace that the file does not hold, a file to be read first. A command's
// failure is none of these, whatever it prints.
func routineRetry(k episode.Key, g *group) bool {
	if k.Kind != episode.ActFailure && k.Kind != episode.RetryLoop {
		return false
	}
	switch k.Act.Class {
	case trace.ActRead, trace.ActEdit, trace.ActWrite, trace.ActSearch:
	default:
		return false
	}
	return !slices.ContainsFunc(g.eps, func(e episode.Episode) bool {
		said := strings.ToLower(e.Template)
		return !slices.ContainsFunc(argumentErrors[:], func(p string) bool { return strings.Contains(said, p) })
	})
}

// ranked is ms by what each says, then by the sessions and the times it came
// back in, and no more of them than the page lists.
func ranked(ms []Mistake) []Mistake {
	sort.SliceStable(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		if s, t := signalTier(a.Signal), signalTier(b.Signal); s != t {
			return s < t
		}
		if a.Sessions != b.Sessions {
			return a.Sessions > b.Sessions
		}
		return a.Times > b.Times
	})
	return ms[:min(len(ms), shown)]
}
