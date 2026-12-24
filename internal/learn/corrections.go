package learn

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// A person who stops the agent at the same act again and again has a rule in
// mind that no file states (PF-HD8). The kept corrections of one act become a
// draft of that rule for the person to read and add to the spec. A draft is
// printed and kept nowhere: it is no lesson, so it reaches no agent and no
// team pack, and it holds the act's program or folder and counts, never a
// word the person typed.

// What a draft needs: the same act corrected in this many sessions, on this
// many days (UTC).
const (
	CorrectionSessions = 3
	CorrectionDays     = 2
)

// CorrectionProposal is one act the person corrected and how often. Key is as
// it may print (shown). DraftRule is nil below the counts above, and where
// the act names no command or folder that may print.
type CorrectionProposal struct {
	Key episode.Key `json:"key"`
	// Kind is how the act was corrected: interrupt, reject or pushback.
	Kind      string     `json:"kind"`
	Episodes  int        `json:"episodes"`
	Sessions  int        `json:"sessions"`
	Days      int        `json:"days"`
	DraftRule *spec.Rule `json:"draft_rule,omitempty"`
}

// Corrections is the proposals of l's kept episodes. It reads the episode
// file and writes nothing.
func Corrections(l *Ledger) ([]CorrectionProposal, error) {
	rows, err := readEpisodeRows(filepath.Join(l.root, DirLearn, l.project, FileEpisodes))
	if err != nil {
		return nil, err
	}
	return SummarizeCorrections(rows), nil
}

// SummarizeCorrections groups the corrections among rows by act, most often
// corrected first. A call a rule already refused is left out: its rule is
// written.
func SummarizeCorrections(rows []episodeRow) []CorrectionProposal {
	type tally struct {
		n              int
		sessions, days map[string]struct{}
	}
	groups := map[episode.Key]*tally{}
	for _, r := range rows {
		if r.Key.Kind != episode.Correction || r.Key.Detail == "block" {
			continue
		}
		k := correctedAct(r.Key)
		g := groups[k]
		if g == nil {
			g = &tally{sessions: map[string]struct{}{}, days: map[string]struct{}{}}
			groups[k] = g
		}
		g.n++
		g.sessions[r.Session] = struct{}{}
		if r.AtUnix != 0 {
			g.days[time.Unix(r.AtUnix, 0).UTC().Format(time.DateOnly)] = struct{}{}
		}
	}
	type ranked struct {
		p   CorrectionProposal
		raw string // breaks a tie, and is never printed
	}
	all := make([]ranked, 0, len(groups))
	for k, g := range groups {
		p := CorrectionProposal{Kind: k.Detail, Episodes: g.n, Sessions: len(g.sessions), Days: len(g.days)}
		p.Key, _, _ = shown(k, "", nil)
		p.Key.Act.Program, p.Key.Scope.Dir = hideOdd(p.Key.Act.Program), hideOdd(p.Key.Scope.Dir)
		if p.Sessions >= CorrectionSessions && p.Days >= CorrectionDays {
			p.DraftRule = draftRule(k, p)
		}
		all = append(all, ranked{p, fmt.Sprint(k)})
	}
	slices.SortFunc(all, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(b.p.Episodes, a.p.Episodes), cmp.Compare(a.raw, b.raw))
	})
	out := make([]CorrectionProposal, len(all))
	for i, r := range all {
		out[i] = r.p
	}
	return out
}

// hideOdd is s, or the hidden word where s is shaped like a secret or holds a
// control character, which no spec takes and a terminal would act on.
func hideOdd(s string) string {
	if secretshape.Secretish(s) || strings.ContainsFunc(s, unicode.IsControl) {
		return hiddenWord
	}
	return s
}

// correctedAct is k less what a draft of it would not say: a command's rule
// holds in every folder, and a folder's for every file and either way of
// writing one.
func correctedAct(k episode.Key) episode.Key {
	k.FP, k.FPV, k.Scope.Ext = "", 0, ""
	switch k.Act.Class {
	case trace.ActExec:
		k.Scope = episode.Scope{}
	case trace.ActWrite:
		k.Act.Class = trace.ActEdit
	}
	return k
}

// draftRule is the rule that forbids the act k, nil where k names no command
// or folder, or p's masking hid a part of it: a rule on a masked word would
// match nothing.
func draftRule(k episode.Key, p CorrectionProposal) *spec.Rule {
	r := &spec.Rule{
		Why:         fmt.Sprintf("Corrected %d times in %d sessions on %d days.", p.Episodes, p.Sessions, p.Days),
		HardControl: "Ask the person before doing this, and wait for the answer.",
	}
	var words []string
	switch {
	case p.Key != k:
		return nil
	case k.Act.Class == trace.ActExec && k.Act.Program != "":
		words = append([]string{k.Act.Program}, strings.Fields(k.Act.Verb)...)
		r.Kind, r.Command = string(spec.ForbidCommand), &spec.CommandMatch{Argv: words}
	case k.Act.Class == trace.ActEdit && plainDir(k.Scope.Dir):
		words = strings.Split(k.Scope.Dir, "/")
		r.Kind, r.Paths = string(spec.ProtectPath), []string{k.Scope.Dir + "/**"}
	default:
		return nil
	}
	r.ID = draftID(words, k)
	return r
}

// plainDir is a folder below the project root whose name a path pattern
// reads as itself.
func plainDir(dir string) bool {
	return dir != "." && fs.ValidPath(dir) && !strings.ContainsAny(dir, `*?[]{}\`)
}

// draftID is an id in the spec's form: the act's words, cut to fit, and eight
// digits of the key's digest, so that no two drafts share one.
func draftID(words []string, k episode.Key) string {
	sum := sha256.Sum256([]byte(fmt.Sprint(k)))
	tail := "-" + hex.EncodeToString(sum[:4])
	head := []byte("no")
	for _, c := range []byte(strings.ToLower("-" + strings.Join(words, "-"))) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			head = append(head, c)
		} else if head[len(head)-1] != '-' {
			head = append(head, '-')
		}
	}
	head = head[:min(len(head), spec.MaxIDBytes-len(tail))]
	return strings.TrimRight(string(head), "-") + tail
}

// errDraft is FormatCorrections' refusal of drafts that make no spec file.
var errDraft = errors.New("learn: the drafted rules do not read as a spec file")

// FormatCorrections prints ps for a person or, with draft, the drafted rules
// alone as a spec file, checked by the reader that will read it.
func FormatCorrections(w io.Writer, ps []CorrectionProposal, draft bool) error {
	file := spec.File{RashomonSpec: 1}
	for _, p := range ps {
		if p.DraftRule != nil && len(file.Rules) < spec.MaxRules {
			file.Rules = append(file.Rules, *p.DraftRule)
		}
	}
	b, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	if _, _, err := spec.Parse(b); err != nil {
		return fmt.Errorf("%w: %w", errDraft, err)
	}
	if draft {
		_, err := fmt.Fprintf(w, "%s\n", b)
		return err
	}
	bw := bufio.NewWriter(w)
	if len(ps) == 0 {
		fmt.Fprintln(bw, "no correction is kept for this project; `rashomon learn mine` reads its sessions")
		return bw.Flush()
	}
	for _, p := range ps {
		fmt.Fprintf(bw, "%s (%s): %d times in %d sessions on %d days\n", correctedName(p.Key), p.Kind, p.Episodes, p.Sessions, p.Days)
		if r := p.DraftRule; r != nil {
			what := strings.Join(r.Paths, ", ")
			if r.Command != nil {
				what = strings.Join(r.Command.Argv, " ")
			}
			fmt.Fprintf(bw, "    draft %s: %s `%s`\n", r.ID, r.Kind, what)
		}
	}
	fmt.Fprintf(bw, "a rule is drafted from %d sessions on %d days; no draft is kept or given to an agent\n", CorrectionSessions, CorrectionDays)
	if len(file.Rules) > 0 {
		fmt.Fprintln(bw, "`rashomon learn corrections --draft` prints the drafts as a spec file; read each before you add it")
	}
	return bw.Flush()
}

// correctedName is what a proposal calls its act; k is already masked.
func correctedName(k episode.Key) string {
	name := cmp.Or(strings.TrimSpace(k.Act.Program+" "+k.Act.Verb), classWord(k.Act.Class), "an act")
	if k.Scope.Dir != "" {
		name += " in " + k.Scope.Dir
	}
	return screened(name)
}
