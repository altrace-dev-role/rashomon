package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// learnUsage is the usage screen's learn entries, joined as receiptUsage
// is, so usage keeps its size under Law 10.
const learnUsage = `  rashomon learn                 list this project's lessons: each one's tier,
                               its labels and the 95% bound that moves it
  rashomon learn off|on [--user|--project]
                               turn learning off or on for you (--user, the
                               default) or for this project (--project), from
                               your own terminal (never from an agent
                               session); off gives the agent no lesson and
                               adds, labels and rewords none, and what is
                               kept can still be listed, reported and replayed
  rashomon learn approve ID      show lesson ID and a one-time code on the
                               terminal; the lesson may reach the agent only
                               once that code is typed back there
  rashomon learn withdraw ID     the same, to stop an approved lesson: once
                               the code is typed back, it no longer reaches
                               the agent until it is approved again
  rashomon learn import FILE     add a shared lessons file's rows at proposed
  rashomon learn label SESSION   label each lesson or decision the session's
                               graph brief delivered by whether the session
                               then wrote a path its line named, and each
                               lesson given at its trigger by whether the
                               mistake came back after it: that part reads
                               the session's transcript and keeps no word
                               of it
  rashomon learn label --closed  label SESSION for each closed session of
                               this project that a lesson's line is in; a
                               session still open is left for a later run
  rashomon learn replay [--days N] [--agent NAME] [--label FILE]
                               count the mistakes in the last N days of
                               sessions and the lessons they would give: read
                               here, written nowhere, 0 tokens; --agent reads
                               claude-code (the default), codex, cursor,
                               gemini or all; --label writes a blind sample to
                               a new FILE to mark, and learn replay --score
                               FILE reads the marks back
  rashomon learn report [--apply]
                               read-only: each lesson's effect, its interval
                               and what the tier rules make of it; --apply
                               makes the moves, once you type a one-time code
  rashomon learn propose [ID]    write a request to reword each proposed
                               lesson's text (or lesson ID's) for your own
                               agent to answer with /autosteer:propose;
                               no model is called here
  rashomon learn ingest          read the answers, check each text as a lesson
                               is checked, and keep the ones that pass, still
                               at proposed
  rashomon learn mine [--days N] [--budget 2s] [--agent NAME] [--mode MODE]
                               keep the mistakes in this project's last N
                               days of sessions, read from where the last run
                               stopped, and add the lessons they make
                               candidates of at proposed; read only, 0 tokens;
                               --agent reads claude-code (the default), codex,
                               cursor, gemini or all; --mode is preventive
                               (the default) or corrective
` + learnPromoteUsage + learnSourcesUsage + learnBriefUsage + learnRulesUsage + `  rashomon learn fold FILE       print the session transcript FILE's root
                               (read only)

`

// learnTerminal opens the terminal the one-time code is shown and typed on;
// a test replaces it.
var learnTerminal = openTerminal

// cmdLearn is `rashomon learn [off | on | approve ID | withdraw ID | import FILE | report]`
// (cards P6 and LEARN-DX1), the verb the consent screen names
// (disclose/paragraphs.go).
func cmdLearn(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return listLessons(stdout)
	}
	verb, rest := args[0], args[1:]
	if verb == "off" || verb == "on" {
		return cmdLearnSwitch(verb == "off", rest, stdout)
	}
	if verb == "replay" {
		return cmdLearnReplay(rest, stdout)
	}
	if verb == "report" {
		return cmdLearnReport(rest, stdout)
	}
	if verb == "corrections" {
		return cmdLearnCorrections(rest, stdout)
	}
	if verb == "efficacy" {
		return cmdLearnEfficacy(rest, stdout)
	}
	if verb == "mine" {
		return cmdLearnMine(rest, stdout)
	}
	if verb == "propose" {
		return cmdLearnPropose(rest, stdout)
	}
	if verb == "ingest" {
		return cmdLearnIngest(rest, stdout)
	}
	if verb == "promote" {
		return cmdLearnPromote(rest, stdout)
	}
	if verb == "share" {
		return cmdLearnShare(rest, stdout)
	}
	if verb == "sources" && len(rest) == 0 {
		return cmdLearnSources(stdout)
	}
	if verb == "fold" && len(rest) == 1 {
		return learnFold(rest[0], foldKey, stdout)
	}
	if verb == "brief-fit" {
		return cmdLearnBriefFit(rest, stdout)
	}
	if verb == "brief-eval" {
		return cmdLearnBriefEval(rest, stdout)
	}
	if verb != "approve" && verb != "withdraw" && verb != "import" && verb != "label" {
		return fmt.Errorf("unknown argument %q", verb)
	}
	if len(rest) != 1 {
		return fmt.Errorf("learn %s needs one argument", verb)
	}
	if verb == "import" || verb == "label" {
		if err := refuseLearnOff(); err != nil {
			return err
		}
	}
	// Agent-session guards run before opening the ledger writable (RT6-4 H2/H3/L1).
	if err := guardLearnVerb(verb); err != nil {
		return err
	}
	l, err := openLedgerSaying(stdout)
	if err != nil {
		return err
	}
	switch verb {
	case "import":
		return importLessons(l, rest[0], stdout)
	case "label":
		st, err := openStoreForRead()
		if err != nil {
			return err
		}
		now := time.Now()
		if rest[0] == "--closed" {
			// The steer lines name the checkout (baseline.Key), not the
			// ledger: a sweep takes the sessions of the clone it runs in.
			project, _, err := bodiesProject()
			if err != nil {
				return err
			}
			return labelClosed(l, st, project, now, stdout)
		}
		if _, err := labelSession(l, st, workingLeaveRows(), rest[0], now, stdout); err != nil {
			return err
		}
		_, err = labelPairs(l, st, rest[0], now, stdout)
		return err
	case "withdraw":
		return withdrawLesson(l, rest[0], stdout)
	}
	return approveLesson(l, rest[0], stdout)
}

// guardLearnVerb refuses agent sessions before cmdLearn opens the ledger
// writable (RT6-4 H2/H3/L1). Each case keeps its own AgentSignal +
// refuseRecent pair for TestAGRF1 and TestSG2.
func guardLearnVerb(verb string) error {
	switch verb {
	case "import":
		if s := selfguard.AgentSignal(os.Getenv); s != "" {
			return selfguard.Refusal(s, "importing a lessons file adds unreviewed rows to your ledger", "learn import", "imported")
		}
		return refuseRecent("importing a lessons file adds unreviewed rows to your ledger", "learn import", "imported")
	case "label":
		if s := selfguard.AgentSignal(os.Getenv); s != "" {
			return selfguard.Refusal(s, "labeling a session changes lesson tallies and tiers", "learn label", "labeled")
		}
		return refuseRecent("labeling a session changes lesson tallies and tiers", "learn label", "labeled")
	case "approve":
		if s := selfguard.AgentSignal(os.Getenv); s != "" {
			return selfguard.Refusal(s, "approving a lesson lets its text reach the agent", "learn approve", "approved")
		}
		return refuseRecent("approving a lesson lets its text reach the agent", "learn approve", "approved")
	case "withdraw":
		if s := selfguard.AgentSignal(os.Getenv); s != "" {
			return selfguard.Refusal(s, "withdrawing a lesson stops it reaching the agent", "learn withdraw", "withdrawn")
		}
		return refuseRecent("withdrawing a lesson stops it reaching the agent", "learn withdraw", "withdrawn")
	}
	return nil
}

// openLedger opens the working directory's project's ledger
// (learn.ProjectDir) in an existing store; it does not make a store to hold
// one.
func openLedger() (*learn.Ledger, error) {
	st, err := openStoreForRead()
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return learn.Open(st.Root(), learn.ProjectDir(st.Root(), cwd), time.Now())
}

// openLedgerSaying is openLedger for a verb that prints. Where the ledger
// was opened with rows at the end of its labels that no save had signed,
// which Open cut (learn.Ledger.Unsigned), it says so, once: a label command
// was stopped before its save, or something else wrote there. The rows
// count for nothing and no lesson was quarantined for them. It also names an
// older ledger of this checkout that is no longer read (bypassedNote).
func openLedgerSaying(stdout io.Writer) (*learn.Ledger, error) {
	l, err := openLedger()
	if err == nil && l.Unsigned > 0 {
		_, err = fmt.Fprintf(stdout, "%d label row(s) at the end of the ledger were signed by no save and were dropped; "+
			"no lesson was quarantined. A label command was stopped before it saved, or something else wrote there.\n", l.Unsigned)
	}
	if err == nil {
		_, err = fmt.Fprint(stdout, bypassedNote())
	}
	return l, err
}

// bypassedNote is the line that names this checkout's older ledger where the
// one its clones share is read in its place (learn.BypassedLegacyDir), or "".
func bypassedNote() string {
	st, err := openStoreForRead()
	if err != nil {
		return ""
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	dir := learn.BypassedLegacyDir(st.Root(), cwd)
	if dir == "" {
		return ""
	}
	return fmt.Sprintf("this checkout's older lessons are not read, since every clone now shares one ledger: "+
		"`rashomon learn import %q` adds them at proposed, and deleting that file ends this notice\n", filepath.Join(dir, learn.FileLessons))
}

// openLedgerReadOnly is openLedger through learn.OpenReadOnly: a listing
// must not rewrite the ledger a mismatch would quarantine.
func openLedgerReadOnly() (*learn.Ledger, error) {
	st, err := openStoreForRead()
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return learn.OpenReadOnly(st.Root(), learn.ProjectDir(st.Root(), cwd))
}

func listLessons(stdout io.Writer) error {
	l, err := openLedgerSaying(stdout)
	if errors.Is(err, store.ErrNoStore) {
		_, err = fmt.Fprintln(stdout, "no lessons: nothing has been recorded here")
		return err
	}
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, learnOffNote()+quarantineLine(l.QuarantinedAt()))
	printLessons(stdout, l.Lessons(), l.Tally, l.Last)
	return nil
}

// printLessons is the listing's rows, each lesson with its tally, its last
// label where it has one (the session and the basis the writer judged on),
// and under it why an approved one is not sent (notSentLine).
func printLessons(w io.Writer, lessons []learn.Lesson, tally func(id string) learn.Tally, last func(id string) (learn.Label, bool)) {
	for _, ls := range lessons {
		t := tally(ls.ID)
		bound := "no bound"
		if lo, hi, ok := t.Bound(); ok {
			bound = fmt.Sprintf("bound [%.3f, %.3f]", lo, hi)
		}
		tag := ""
		if ls.Tainted && !ls.TaintScrubbed {
			tag = " [unreviewed]"
		}
		fmt.Fprintf(w, "%s %s: %d fires, %d confirmed, %d refuted, %d unresolved; %s%s\n    %s\n",
			ls.ID, ls.Tier, t.Fires, t.Confirmed, t.Refuted, t.Unresolved, bound, tag, safeText(ls.Text))
		if lb, ok := last(ls.ID); ok && lb.Basis != "" {
			fmt.Fprintf(w, "    last label %s in session %s: %s\n", lb.Label, lb.SessionID, lb.Basis)
		}
		fmt.Fprint(w, notSentLine(ls))
	}
}

// notSentLine is the line under a lesson past proposed that is not sent, ""
// for any other: text the check refuses, or else an approval a build before
// the stamp made, which Pick never sends (#156 D2). A refused text is not
// offered approval again: approveLesson runs the same check first and would
// refuse it too (LEARN-DX1 F1). learn's listing and lessons both print it
// (LEARN-DX1 F2).
func notSentLine(ls learn.Lesson) string {
	if ls.Tier == learn.TierProposed {
		return ""
	}
	if _, refused := learn.Message(ls); refused != nil {
		return fmt.Sprintf("    cannot reach the agent: %v\n", refused)
	}
	if ls.AwaitsApproval() {
		return fmt.Sprintf("    approved before this build; approve again to send it: `rashomon learn approve %s`\n", ls.ID)
	}
	return ""
}

// importLessons is `rashomon learn import FILE`. The file is one a person
// names and someone else wrote: it is read through regfile, so a named pipe
// at the path is refused and not waited on, and a file over
// learn.ImportMaxBytes is refused by its size, where a read cut at the cap
// said it was no lessons file (HD6-8). A team pack is held to the repository of
// the working directory, as `rashomon graph knowledge import` holds one.
func importLessons(l *learn.Ledger, path string, stdout io.Writer) error {
	b, err := regfile.ReadCapped(path, learn.ImportMaxBytes)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	rid, _, err := baseline.RepoIDErr(cwd)
	if err != nil {
		return err
	}
	had := map[string]bool{}
	for _, ls := range l.Lessons() {
		had[ls.ID] = true
	}
	added, skipped, err := l.Import(bytes.NewReader(b), time.Now(), rid)
	if err != nil {
		return err
	}
	for _, ls := range l.Lessons() {
		if !had[ls.ID] && strings.HasPrefix(ls.ID, "mined-") {
			return fmt.Errorf("learn import: refusing row id %q (mined- prefix is reserved for local mining); nothing was imported", ls.ID)
		}
	}
	// The file's text was written somewhere else, and nothing here says by
	// whom: each row it added is tainted, whatever it says of itself, so it
	// is promoted or shared only once a person has read it whole (--scrub).
	l.TaintImported(had)
	if err := l.Save(); err != nil {
		return err
	}
	if _, err = fmt.Fprintf(stdout, "imported %d lessons at proposed, skipped %d; "+
		"an approved lesson is sent with a prompt, at most one per prompt and each lesson once a session: "+
		"as the last line of that prompt's preflight note when the prompt names a path the lesson names, "+
		"and otherwise with the next prompt that carries no preflight note; `rashomon learn approve ID` approves one\n", added, skipped); err != nil {
		return err
	}
	// Import admits text approval refuses (2,048 bytes in any charset), so
	// each row that can never be approved is named now, not at approval.
	for _, ls := range l.Lessons() {
		if _, merr := learn.Message(ls); merr != nil && !had[ls.ID] {
			if _, err := fmt.Fprintf(stdout, "lesson %s cannot reach the agent: %v\n", ls.ID, merr); err != nil {
				return err
			}
		}
	}
	return nil
}

// approveLesson shows the lesson and a one-time code on the terminal, never
// stdout or stdin, and approves only when the code is typed back there: an
// agent's shell has no terminal, so it can neither read the code nor answer.
// A lesson whose text cannot reach the agent (learn.Message: the renderer's
// slot checks and the host screen) is refused before the code is shown, so
// a person approves only text that arrives (L8).
func approveLesson(l *learn.Ledger, id string, stdout io.Writer) error {
	ls, ok := lessonByID(l, id)
	if !ok || !ls.AwaitsApproval() {
		return l.Approve(id, time.Now()) // its refusal names the reason
	}
	if _, err := learn.Message(ls); err != nil {
		return fmt.Errorf("lesson %s cannot reach the agent: %w; nothing was approved", id, err)
	}
	if err := typedAtTerminal(ls, "to let it reach the agent", "approved", "approves"); err != nil {
		return err
	}
	if err := l.Approve(id, time.Now()); err != nil {
		return err
	}
	if err := l.Save(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(stdout, "approved %s\n", id)
	return err
}

// withdrawLesson stops one approved lesson (#156 D3), asked as approval is:
// the lesson and a one-time code on the terminal, the code typed back
// there. The lesson goes back to proposed and leaves active.json; approval
// takes it again.
func withdrawLesson(l *learn.Ledger, id string, stdout io.Writer) error {
	ls, ok := lessonByID(l, id)
	if !ok || ls.Tier == learn.TierProposed {
		return l.Withdraw(id) // its refusal names the reason
	}
	if err := typedAtTerminal(ls, "to stop it reaching the agent", "withdrawn", "withdraws"); err != nil {
		return err
	}
	if err := l.Withdraw(id); err != nil {
		return err
	}
	if err := l.Save(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(stdout, "withdrew %s: it no longer reaches the agent; `rashomon learn approve %s` sends it again\n", id, id)
	return err
}

func lessonByID(l *learn.Ledger, id string) (learn.Lesson, bool) {
	for _, ls := range l.Lessons() {
		if ls.ID == id {
			return ls, true
		}
	}
	return learn.Lesson{}, false
}

// typedAtTerminal shows the lesson and a one-time code on the terminal,
// never stdout or stdin, and returns nil only when the code is typed back
// there: an agent's shell has no terminal, so it can neither read the code
// nor answer. to leads the prompt's "type CODE"; done and does fill the
// refusals: "nothing was approved; a person approves a lesson at a terminal".
func typedAtTerminal(ls learn.Lesson, to, done, does string) error {
	in, out, closeTTY, err := learnTerminal()
	if err != nil {
		return fmt.Errorf("there is no terminal to ask on, so nothing was %s; a person %s a lesson at a terminal", done, does)
	}
	defer closeTTY()
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	fmt.Fprintf(out, "lesson %s:\n    %s\n%s, type %s: ", ls.ID, ls.Text, to, code)
	line, _ := bufio.NewReader(in).ReadString('\n')
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(line)), []byte(code)) != 1 {
		return fmt.Errorf("the code did not match, so nothing was %s", done)
	}
	return nil
}
