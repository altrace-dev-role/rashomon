package report

import (
	"fmt"
	"slices"
	"strings"
)

// AutosteerRepos is what the last Stop's record does not show verified, by
// repository (commit 2b; rulings 59, 88 to 90 and 193; rows T53 and T90):
// verify.NotVerifiedOf over the stored checkpoint, which cmd/rashomon fills
// since this package imports neither verify nor recap. List is the
// repositories it names, in its order; Cut the field's cut
// (written_omitted); Marker the field's closed word (verify.WrittenUnknown,
// "" for none); Open whether the field holds the stored flag false; AtLeast
// whether the count is a floor because the gates' cut may have taken a row
// that named a repository (verify.NotVerified.GatesCut), which the title says
// ("At least ..."). Not a --json key: Autosteer.Repos is json:"-" (ruling 232
// item 4(d)).
type AutosteerRepos struct {
	List    []AutosteerRepo
	Cut     int
	Marker  string
	Open    bool
	AtLeast bool
}

// AutosteerRepo is one repository the record does not show verified: Name
// the last element of its root, or "" where the root gives no name a person
// can read; Home whether it is the session's own root; Form one of the Repo*
// words; WriteSeq and RunSeq the calls its form was read at, 0 for none.
type AutosteerRepo struct {
	Name     string
	Home     bool
	Form     string
	WriteSeq int64
	RunSeq   int64
}

// The words of AutosteerRepo.Form, verify.RepoForm's (report does not
// import verify; cmd/rashomon's test holds the two lists equal).
const (
	RepoOpen           = "open"
	RepoRed            = "red"
	RepoUnknown        = "unknown"
	RepoMayHaveChanged = "may_change"
	RepoNotEveryPassed = "not_every"
)

// ovIncompleteLine is ruling 107's Stop part for a last Stop whose stored
// recording was incomplete (row T80).
const ovIncompleteLine = "The recording was incomplete when this turn ended: its checks were not read, and where it wrote is not known."

// ovReposShown reports whether the box prints the repositories item (S6):
// the record names a repository or cuts its list, and either the field is
// open or a named repository is not the session's own. A red session at home
// alone keeps the gate item alone; the turn's own row not run beside an
// earlier turn's open row in another repository prints both (T90).
func ovReposShown(a *Autosteer) bool {
	r := a.Repos
	if r == nil || len(r.List) == 0 && r.Cut == 0 {
		return false
	}
	return r.Open || slices.ContainsFunc(r.List, func(x AutosteerRepo) bool { return !x.Home })
}

// ovReposItem is S6: each repository in its form's words, then the cut. Its
// "Why it matters" and "Next step" rows are ruling 193's (item (ii)).
func ovReposItem(a *Autosteer) (ovItem, bool) {
	if !ovReposShown(a) {
		return ovItem{}, false
	}
	r := a.Repos
	n := len(r.List) + r.Cut
	says := make([]string, 0, len(r.List)+1)
	for _, x := range r.List {
		says = append(says, ovRepoSays(x))
	}
	if r.Cut > 0 {
		verb, them := "repositories are", "them"
		if r.Cut == 1 {
			verb, them = "repository is", "it"
		}
		says = append(says, fmt.Sprintf("%d more %s not verified; the record's list is cut and does not name %s.", r.Cut, verb, them))
	}
	which, word := "this repository", "repository"
	if n > 1 {
		which, word = "these repositories", "repositories"
	}
	title := fmt.Sprintf("%s %s not verified at the last Stop", ovCap(ovWord(n)), word)
	if r.AtLeast {
		title = fmt.Sprintf("At least %s %s not verified at the last Stop", ovWord(n), word)
	}
	return ovItem{
		title: title,
		body:  strings.Join(says, " "),
		why:   "The record does not show that the work in " + which + " passes its checks.",
		next:  "Run each named repository's tests or build on the current code yourself.",
	}, true
}

// ovRepoSays is one repository's sentence. Where W is held the sentence
// starts from that edit; where only R is, from that run (ruling 89).
func ovRepoSays(x AutosteerRepo) string {
	name := printable(x.Name)
	switch {
	case name != "":
	case x.Home:
		name = "The project"
	default:
		name = "A repository"
	}
	switch {
	case x.Form == RepoOpen:
		return fmt.Sprintf("%s: edited at call %d; no check ran there after it.", name, x.WriteSeq)
	case x.Form == RepoRed && x.WriteSeq > 0:
		return fmt.Sprintf("%s: edited at call %d; the last check there after it failed.", name, x.WriteSeq)
	case x.Form == RepoRed:
		return fmt.Sprintf("%s: the last check there failed (call %d).", name, x.RunSeq)
	case x.Form == RepoUnknown && x.WriteSeq > 0:
		return fmt.Sprintf("%s: edited at call %d; it is not known whether a check passed there after it.", name, x.WriteSeq)
	case x.Form == RepoUnknown:
		return fmt.Sprintf("%s: it is not known whether the last check there passed (call %d).", name, x.RunSeq)
	case x.Form == RepoMayHaveChanged:
		return fmt.Sprintf("%s: call %d may have changed files; no check ran there after it.", name, x.WriteSeq)
	}
	// The fallback, for not_every and for any form this reader has no words
	// for: where the record holds the edit, the sentence starts from it as
	// every other form's does (ruling 232 item 3(b)); with only a run, as
	// built.
	if x.WriteSeq > 0 {
		return fmt.Sprintf("%s: edited at call %d; not every check there passed after it.", name, x.WriteSeq)
	}
	return name + ": not every check there passed after the last change."
}

// ovMarkerSays is the marker's sentence for a Stop part headed NOT VERIFIED
// (ruling 90), with its leading space, or "": no_consent and incomplete say
// nothing here (ruling 107's line speaks for an incomplete recording).
func ovMarkerSays(a *Autosteer) string {
	if a.Repos == nil {
		return ""
	}
	switch a.Repos.Marker {
	case "no_project":
		return " A write of this session is in no repository the record names; no check covers it."
	case "oversize":
		return " A repository this session wrote in is not named: its path is over the record's size limit."
	}
	return ""
}
