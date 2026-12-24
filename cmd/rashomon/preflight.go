package main

import (
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// pendingPayload is recapPayload plus what only the UserPromptSubmit
// catch-up reads: the new prompt, in a buffer clearPrompt zeroes.
type pendingPayload struct {
	recapPayload
	Prompt    []byte
	PromptCut bool
	PromptID  string
	// specNoted is set by preflightNote when its discovery made the turn's
	// no-spec note (hook.NoteSpecFound), so noteTurnSpec makes no second one.
	specNoted bool
	// unverified is the previous Stop's done verdict, taken from recap.json by
	// promptNotes before the preflight (recap.TakeUnverified): true once per
	// flagged Stop of this session, so a prompt that routes nothing still
	// consumes it, and the note is not read for at every prompt (card c4).
	unverified bool
	// doneText is the done note as preflightNote routed it for the model, ""
	// where it routed none: a prompt whose note is this text delivered the
	// done note (promptNotes).
	doneText string
	// framed is whether the host framed the prompt, nothing typed in it
	// (harness.Framed), set by promptNotes: a peer's or a job's text is not
	// the user's request, so such a prompt names no path and is told no
	// done verdict, though it takes one.
	framed bool
	// owed is what the session's last turn end owes this prompt
	// (recap.Turn), which preflightNote routes beside its note.
	owed recap.Owed
	// manifests is the read of the project's test command preflightNote made
	// for its note (inferredName), which recapTurn hands the Stop view of the
	// same call (manifestRead); the zero value where the note read none.
	manifests manifestRead
	// indexOverCap is set by preflightNote when the graph brief found the
	// repository index over its size cap (graphBriefWith), for the turn's
	// once-per-session notice (promptTurnNotes).
	indexOverCap bool
	// knowHeld, knowChanged, knowRepo and knowWrote are the knowledge rows
	// the graph brief held (indexBrief's Held, Changed, KnowRepo and
	// Unbound), for the turn's prompt line in its three forms (rulings 60,
	// 61 and 117).
	knowHeld, knowChanged []string
	knowRepo              string
	knowWrote             bool
	// projectKey is the prompt's project key as promptNotes read it
	// (readPromptProject's, baseline.Key of CWD), "" where it read none:
	// noteTurnSpec discovers under it, with no second walk from the cwd.
	projectKey string
}

// readPendingPayload is readRecapPayload for `recap pending`.
func readPendingPayload(in io.Reader, timeout time.Duration) pendingPayload {
	return readPayload(in, timeout, true)
}

// clearPrompt zeroes the prompt's bytes and drops the slice. The streamer's
// own window and head buffer held the bytes too and are not reachable here
// (the limit GATEOUT-WIRE1 accepted).
func clearPrompt(p *pendingPayload) {
	clear(p.Prompt)
	p.Prompt = nil
}

// promptProject is the payload's project as the prompt path reads it, once a
// prompt (D204): key, baseline.Key's walk from the cwd, names both the
// project index the preflight reads and the lesson ledger, and lessons is
// that ledger's approved lessons (readPromptProject).
type promptProject struct {
	key     string
	lessons learn.Active
	cfg     store.Config
	cfgErr  error
	cfgRead bool
}

// preflightNote is the new prompt's notes, routed and logged under the
// session in one Route call, and the client its Output is marshalled for:
// the request's task-preflight note and a lesson from proj (promptFindings),
// and what the last turn end owes this prompt (owedFinding, card
// GATE-INFER1, W5), which ranks above both (claim-vs-record). The zero
// Output when there is no run to log it under (no session_id, H-107), no cwd
// to resolve against, or nothing new to say. The repository graph's brief
// (graphBrief, GRAPH-SLOT1) is read first, so a request whose words select
// code has a note whatever else it names; it routes as a task-preflight
// finding of its own (graphFinding). A request that names no path and no
// identifier, with no lesson to give, nothing owed and no graph under its
// cwd, stops after that one index lookup (none for a fire that holds only
// host frames), before any other read and before the steer environment is
// built, unless it is the typed first request of its session, before any
// recorded call, and the project has a check or a rule for every request to
// give (standsFirst): that request goes on and is told those and no path. With
// nothing of that to give it stops as before.
// proj is the caller's read (readPromptProject). A session's first prompt
// finds its run empty, so the note decides at after_seq 0, which CheckOn
// admits at UserPromptSubmit and SessionStart only. The first prompt after
// a resume its start armed also routes the continuity briefing
// (resumeBriefing, D-c), which takes the call's note on its own channel.
func preflightNote(st *store.Store, run *store.Run, p *pendingPayload, proj promptProject, id harness.Identity, now time.Time) (steer.Output, steer.Client) {
	if run == nil || p.CWD == "" {
		return steer.Output{}, steer.Client{}
	}
	named := !p.framed && intent.Names(p.Prompt, p.PromptCut)
	done := p.unverified
	brief, briefed := resumeBriefing(st, run, id, p.SessionID, p.Harness.TranscriptPath)
	storeRoot := ""
	if st != nil {
		storeRoot = st.Root()
	}
	specOf := onceSpec(st, run, p.CWD)
	scoped := promptScope{st: st}
	// A fire that holds only host frames (p.framed) reads no graph: it loads
	// no index and writes no evidence file, unit brief or conflict base over
	// what the turn's typed fire wrote. Build's notice refuses the same
	// fires under the idf and tf scorers, so no brief they would send is lost.
	gb, graphed := indexBrief{}, false
	if !p.framed {
		// The knowledge bindings are read as the spec's are (preflightSpec):
		// under the store root only while the session has not written there
		// by the run's last seq (hook.TrustRoot, D203); else none, and every
		// row is held in the second form (ruling 61).
		trust := func() (*hook.KnowBindings, bool) {
			if st == nil {
				return nil, true
			}
			return hook.KnowBindingsAt(hook.TrustRoot(run, st.Root(), run.LastSeq()))
		}
		gb, graphed = graphBriefWith(storeRoot, p.CWD, p.SessionID, p.PromptID, p.Prompt, p.PromptCut, specOf, scoped.get, trust)
		p.indexOverCap = gb.OverCap
		p.knowHeld, p.knowChanged, p.knowRepo, p.knowWrote = gb.Held, gb.Changed, gb.KnowRepo, gb.Unbound
	}
	standing := false
	if !named && !proj.lessons.Any() && !done && p.owed.Seq <= 0 && !briefed && !graphed {
		if !standsFirst(st, run, p, proj, specOf) {
			return steer.Output{}, steer.Client{}
		}
		standing = true
	}
	env := steerEnvFrom(id, now, st.Root(), proj)
	sp := specOf()
	hook.NoteSpecFound(st, p.SessionID, p.PromptID, p.CWD, env.ProjectDir, env.ManagedDir, sp)
	p.specNoted = true
	lines, _, _ := st.ReadSteer(p.SessionID)
	var in *intent.Intent
	var digest func(string) string
	scope := scoped.get()
	// At record scope v4 the steer line holds each named path as a keyed
	// digest and the delivered set compares digests; the note that prints
	// is the same at either scope. The graph brief's record form follows
	// the same rule, and at v4 the brief wrote no evidence file
	// (writeGraphEvidence).
	if scope != store.RecordScopeV5 && (named || graphed) {
		key := st.Key()
		digest = func(path string) string { return intent.PathDigest(key, path) }
	}
	graphFound, graphNote := graphFinding(gb, keyGraph, run.LastSeq(), digest)
	graphNote = graphNote && graphed
	if named || standing {
		var idx *verify.ProjectIndex
		if proj.key != "" {
			idx, _ = verify.ReadIndex(verify.IndexPath(st.Root(), proj.key))
		}
		root := promptRoot(sp, p.CWD, proj.key)
		cwd := p.CWD
		if cwd != root {
			cwd = resolvedDir(cwd)
		}
		// The inferred test command is listed on a prompt the repository
		// graph has no brief for. A note that lists a gate is the prompt's
		// one note to the agent (intent's noteLevel), so beside a brief it
		// would take the brief's place (card RV1, item 4) for a command the
		// done note names anyway; the gate stays not given, and the first
		// note with no brief beside it lists it.
		inferred := ""
		if !graphNote {
			inferred = inferredName(proj.key, sp, st.Key(), &p.manifests)
		}
		resolved := intent.Resolve(p.Prompt, p.PromptCut, intent.Project{Root: root, Cwd: cwd, Spec: sp, Index: idx, NowMS: env.Now.UnixMilli(),
			Symbols: promptSymbols(root), Inferred: inferred, Opening: standing})
		in = &resolved
	}
	found := promptFindings(in, proj.lessons, lines, run.LastSeq(), digest)
	if graphNote {
		found = append(found, graphFound)
	}
	if f, ok := owedFinding(p.owed, run.LastSeq(), lines); ok {
		found = append(found, f)
	}
	if briefed {
		found = append(found, brief)
	}
	if len(found) == 0 && !done {
		return steer.Output{}, steer.Client{}
	}
	// The line's project follows the record scope as a post's does: the
	// project's key where the scope keeps it (v5), "" at v4.
	project := ""
	if scope == store.RecordScopeV5 {
		project = proj.key
		if project == "" {
			project = baseline.Key(p.CWD)
		}
	}
	ctx := hook.PromptContextAt(st, sp, p.SessionID, p.PromptID, p.CWD, project, p.PermissionMode, env)
	if done && !withheld(&ctx) {
		// The done note names the project's gates before done, as a request's
		// note lists them, the inferred test command among them.
		gates := intent.DoneGates(intent.Project{Spec: sp, Inferred: inferredName(proj.key, sp, st.Key(), &p.manifests)})
		if f, ok := doneNaming(run.LastSeq(), gates); ok {
			found = append(found, f)
			p.doneText = f.Message.Text()
		}
	}
	if len(found) == 0 {
		return steer.Output{}, steer.Client{}
	}
	return steer.Route(&ctx, found), ctx.Client
}

// standsFirst reports whether a request that names nothing, with nothing else
// for the model to be told, still has a note: it is typed, the session has
// recorded no call yet, and the project has something that applies to every
// request, a trusted rule that covers all of them or a check (a spec's, else
// the one read from the project's files). It decides before the steer
// environment, the steer log and the record scope are read, and a later
// request is turned away by the run's last seq with no read at all. Its one
// spec discovery serves the note that follows; where there is nothing to give
// it files the turn's no-spec note itself (hook.NoteSpecFound), so the
// catch-up's noteTurnSpec makes no second discovery. A prompt with no run, no
// session or no cwd is turned away first, as noteTurnSpec turns it away: it has
// no project to read and files nothing.
func standsFirst(st *store.Store, run *store.Run, p *pendingPayload, proj promptProject, specOf func() *spec.Compiled) bool {
	// The scan of the run's records is the one guard that costs more than a
	// compare, so it is the last.
	if p.framed || run == nil || st == nil || p.SessionID == "" || p.CWD == "" || run.LastSeq() != 0 {
		return false
	}
	sp := specOf()
	in := intent.Resolve(p.Prompt, p.PromptCut, intent.Project{Spec: sp, Opening: true,
		Inferred: inferredName(proj.key, sp, st.Key(), &p.manifests)})
	if len(in.Rules) > 0 || len(in.Gates) > 0 {
		return true
	}
	projectDir, managedDir := specDirs()
	hook.NoteSpecFound(st, p.SessionID, p.PromptID, p.CWD, projectDir, managedDir, sp)
	p.specNoted = true
	return false
}

// printTurn prints the catch-up's one stdout object: the preflight note's
// Output with the catch-up line, when there is one, and then the turn's
// once-per-session notices (tn), each joined to its systemMessage in that
// order. st, when not nil, is flushed first, so the note's steer line is
// durable before the note prints (REC-34); a caller that already flushed
// passes nil. A failed flush prints nothing. A notice's marker is taken
// before the print and given back when nothing prints, on a failed flush or
// a refused Output, so the next prompt says it. The line that the session's
// start was not seen is the exception to the joining: it prints only on a
// call that prints nothing else (the rule of internal/steer/notice.go), so
// it never joins another line and waits for the next prompt.
func printTurn(st *store.Store, stdout io.Writer, note steer.Output, c steer.Client, line string, tn turnNotes) error {
	notices, taken := tn.take()
	if notices == "" && line == "" && note == (steer.Output{}) && tn.takeNoStart() {
		notices, taken = noStartNotice, append(taken, store.FileNoticeNoStart)
	}
	if note == (steer.Output{}) && line == "" && notices == "" {
		return nil
	}
	if st != nil {
		if err := st.Flush(); err != nil {
			tn.giveBack(taken)
			return err
		}
	}
	for _, l := range [...]string{line, notices} {
		switch {
		case l == "":
		case note.SystemMessage == "":
			note.SystemMessage = l
		default:
			note.SystemMessage += "\n" + l
		}
	}
	// Route withheld any channel the client cannot carry, so an error here
	// is a contract break: print nothing.
	b, err := note.MarshalFor(string(steer.EventUserPromptSubmit), c)
	if err != nil || b == nil {
		tn.giveBack(taken)
		return nil
	}
	_, _ = stdout.Write(b)
	return nil
}

// The turn's once-per-session notice (READ-SAFE1a c5): a user-only line of
// fixed words, with no path and no text of an error. A configuration an
// edit could not read is said by that edit's post (internal/hook,
// takeUnreadLine), not here.
const (
	indexCapNotice = "rashomon: this repository's index is over its size cap, so prompts get no brief from it; " +
		"run rashomon graph index to write it again. Shown once per session."
)

// turnNotes is the turn's once-per-session notices, which printTurn joins
// after the catch-up line: the repository index over its size cap, as the
// prompt's graph brief found it (pendingPayload.indexOverCap), and the
// knowledge rows it held, each id once per session in its form (held,
// changed) and the second form once (wrote). The zero value has none.
// noStart is the one notice that is not joined (noStartDue): it prints only
// on a prompt that prints nothing else, so due leaves it out and wants adds it.
type turnNotes struct {
	st            *store.Store
	session       string
	indexCap      bool
	held, changed []string
	knowRepo      string
	wrote         bool
	noStart       bool
}

// promptTurnNotes is the notices p's prompt may print: the index cap as the
// preflight found it, and the line that the session's start was not seen
// (noStartDue, which reads args for the invocation's origin). The off arm
// withholds every hook print (armOff), these lines too, and takes no marker.
func promptTurnNotes(st *store.Store, p *pendingPayload, root string, args []string) turnNotes {
	if st == nil || p.SessionID == "" {
		return turnNotes{}
	}
	t := turnNotes{st: st, session: p.SessionID, indexCap: p.indexOverCap,
		held: p.knowHeld, changed: p.knowChanged, knowRepo: p.knowRepo, wrote: p.knowWrote}
	if t.due() && armOff(root) {
		return turnNotes{}
	}
	t.noStart = noStartDue(st, root, p.SessionID, args) && !armOff(root)
	return t
}

// due reports whether t has a notice to try that may join another line.
func (t turnNotes) due() bool {
	return t.indexCap || len(t.held) > 0 || len(t.changed) > 0 || t.wrote
}

// wants reports whether t asks for a print on a call whose catch-up line is
// line: a joined notice (due), or the no-start line when no catch-up line
// speaks. A call whose catch-up line speaks leaves the no-start line, and its
// marker, for the next prompt.
func (t turnNotes) wants(line string) bool {
	return t.due() || (t.noStart && line == "")
}

// takeNoStart takes the no-start line's marker, once per session, and reports
// whether this call took it; the caller prints the line and gives the marker
// back (giveBack) when nothing prints.
func (t turnNotes) takeNoStart() bool {
	return t.noStart && t.st.TakeNotice(t.session, store.FileNoticeNoStart)
}

// take takes the printed marker of each notice t has that the session has
// not had (store.TakeNotice), and returns their lines, one per line, and the
// markers it took. A knowledge form prints for the ids whose markers it took
// now, so an id is named once per session in each form, and a row held later
// in the session is named when it is.
func (t turnNotes) take() (string, []string) {
	var lines, taken []string
	if t.indexCap && t.st.TakeNotice(t.session, store.FileNoticeIndexCap) {
		lines, taken = append(lines, indexCapNotice), append(taken, store.FileNoticeIndexCap)
	}
	word := ""
	for _, f := range [...]struct {
		form string
		ids  []string
	}{{knowFormHeld, t.held}, {knowFormChanged, t.changed}} {
		var named []string
		for _, id := range f.ids {
			if m := store.HeldNoticeName(f.form, t.knowRepo, id); t.st.TakeNotice(t.session, m) {
				named, taken = append(named, id), append(taken, m)
			}
		}
		if len(named) > 0 {
			if word == "" {
				word = trustCommandWord()
			}
			lines = append(lines, knowPromptLine(f.form, named, word))
		}
	}
	if t.wrote && t.st.TakeNotice(t.session, store.FileNoticeKnowWrote) {
		lines, taken = append(lines, knowWroteLine), append(taken, store.FileNoticeKnowWrote)
	}
	return strings.Join(lines, "\n"), taken
}

// giveBack returns the markers take took, for a print that did not happen.
func (t turnNotes) giveBack(taken []string) {
	for _, m := range taken {
		t.st.ReturnNotice(t.session, m)
	}
}

// noteTurnSpec is the one spec discovery every prompt makes for the turn's
// no-spec note (card SPEC-RULES1, D210), when preflightNote's did not: a
// prompt that names no path or identifier, which the note itself never
// discovers for. A project with no spec costs the lean discovery, and the
// turn's rules-only posts then skip theirs (hook.NoteSpecFound). A prompt
// with no run, no session or no cwd writes nothing, so its posts discover.
// The discovery is made under the project key the prompt already read
// (pendingPayload.projectKey), so the walk from the cwd is made once a
// prompt; a payload that carries none walks here, as before.
func noteTurnSpec(st *store.Store, run *store.Run, p *pendingPayload) {
	if st == nil || run == nil || p.SessionID == "" || p.CWD == "" || p.specNoted {
		return
	}
	projectDir, managedDir := specDirs()
	key := p.projectKey
	if key == "" {
		key = baseline.Key(p.CWD)
	}
	hook.NoteSpecFound(st, p.SessionID, p.PromptID, p.CWD, projectDir, managedDir,
		preflightSpecAt(st, run, p.CWD, key, projectDir, managedDir))
	p.specNoted = true
}

// preflightSpec is the spec the prompt's note reads, discovered as the steer
// step and the Stop discover it: the trust bindings are read under the store
// root only while the session has not written there by the run's last seq
// (hook.TrustRoot, D203), so a session that could have forged its own
// binding gets no trusted repository spec on the prompt path either.
func preflightSpec(st *store.Store, run *store.Run, cwd, projectDir, managedDir string) *spec.Compiled {
	return preflightSpecAt(st, run, cwd, baseline.Key(cwd), projectDir, managedDir)
}

// preflightSpecAt is preflightSpec given key, cwd's project key
// (baseline.Key(cwd)) as the caller read it: one reading of the trust, so
// both discover alike.
func preflightSpecAt(st *store.Store, run *store.Run, cwd, key, projectDir, managedDir string) *spec.Compiled {
	return hook.DiscoverSpecAt(cwd, key, projectDir, managedDir, hook.TrustRoot(run, st.Root(), run.LastSeq()))
}

// onceSpec is preflightSpec under specDirs (steerEnv's ProjectDir and
// ManagedDir), read on first use and kept, so the conflict base and the
// prompt's note read one discovery.
func onceSpec(st *store.Store, run *store.Run, cwd string) func() *spec.Compiled {
	var sp *spec.Compiled
	read := false
	return func() *spec.Compiled {
		if !read {
			projectDir, managedDir := specDirs()
			sp, read = preflightSpec(st, run, cwd, projectDir, managedDir), true
		}
		return sp
	}
}

// readPromptScope is promptScope's one read of the store's record scope, a
// variable so a test counts the reads a prompt makes (TestPromptScope_*).
var readPromptScope = hook.PromptRecordScope

// promptScope is the store's record scope as the prompt path reads it,
// hook.PromptRecordScope read on first use and kept (get), so the evidence
// file's gate (writeGraphEvidence) and the note's record form read one
// marker, and a prompt that finds no index reads it only if the note goes
// on. preflightNote holds it as a value and hands its get down.
type promptScope struct {
	st    *store.Store
	scope string
	read  bool
}

// get is the record scope, read on the first call; "" with no store, which
// is not v5.
func (s *promptScope) get() string {
	if !s.read {
		if s.st != nil {
			s.scope = readPromptScope(s.st)
		}
		s.read = true
	}
	return s.scope
}

// repoSpecSuffix ends the path of a repository spec source: the file sits at
// <project>/.claude/rashomon/spec.json.
const repoSpecSuffix = "/.claude/rashomon/spec.json"

// promptRoot is the project a request's named paths and a spec's rule paths
// resolve against: the project of the repository spec that matched
// (hook.SpecProject), else key, baseline.Key(cwd) as the caller read it.
// Resolving against the cwd
// instead fails from a subdirectory: a path named from the project root
// does not exist there, and an anchored rule never covers what is named.
func promptRoot(sp *spec.Compiled, cwd, key string) string {
	if sp != nil {
		for i := len(sp.Sources) - 1; i >= 0; i-- {
			if path := sp.Sources[i].Path; strings.HasSuffix(filepath.ToSlash(path), repoSpecSuffix) {
				return hook.SpecProject(path)
			}
		}
	}
	// Not cmp.Or(key, baseline.Key(cwd)): that would run the walk and its
	// symlink evaluation on every call, key set or not.
	if key != "" {
		return key
	}
	return baseline.Key(cwd)
}

// resolvedDir is dir with its symlinks evaluated, as baseline.Key resolves a
// cwd, else dir as given, so the cwd and the project root compare in one form.
func resolvedDir(dir string) string {
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		return r
	}
	return dir
}
