package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// cmdLearnReport is `rashomon learn report [--apply]`.
func cmdLearnReport(args []string, stdout io.Writer) error {
	switch {
	case len(args) == 0:
		return learnReport(stdout)
	case len(args) == 1 && args[0] == "--apply":
		return applyReport(stdout)
	}
	return errors.New("learn report takes no argument but --apply")
}

// applyReport makes the tier moves the report's decisions name and keeps the
// verdicts in effects.json. The moves are shown on the terminal and made only
// once the code is typed back there, as an approval is, since a move changes
// what the agent is given. With none to make nothing is asked: what is
// written then moves no lesson.
func applyReport(stdout io.Writer) error {
	if s := selfguard.AgentSignal(os.Getenv); s != "" {
		return selfguard.Refusal(s, "applying report moves changes which lessons reach the agent", "learn report --apply", "applied")
	}
	if err := refuseRecent("applying report moves changes which lessons reach the agent", "learn report --apply", "applied"); err != nil {
		return err
	}
	if err := refuseLearnOff(); err != nil {
		return err
	}
	st, err := openStoreForRead()
	if errors.Is(err, store.ErrNoStore) {
		_, err = fmt.Fprintln(stdout, "no lessons: nothing has been recorded here")
		return err
	}
	if err != nil {
		return err
	}
	rec, err := store.ReadInstallRecord(st.Root())
	if err != nil {
		return err
	}
	l, err := openLedgerSaying(stdout)
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, quarantineLine(l.QuarantinedAt()))
	obs, now := learn.Observations(l.EffectRows(), rec.InstallID, l.Project()), time.Now()
	if _, moves := learn.EvaluateEffects(l, obs, now); len(moves) > 0 {
		asked := learn.Lesson{ID: fmt.Sprintf("tier moves (%d)", len(moves)), Text: moveText(moves)}
		if err := typedAtTerminal(asked, "to make them", "applied", "moves"); err != nil {
			return err
		}
	}
	moves, err := learn.ApplyEffects(l, obs, now)
	if err != nil {
		return err
	}
	if len(moves) == 0 {
		_, err = fmt.Fprintln(stdout, "no lesson moves by its effect")
		return err
	}
	_, err = fmt.Fprintf(stdout, "applied:\n    %s\n", moveText(moves))
	return err
}

// moveText is each move on a line: the lesson, its tiers, and why.
func moveText(moves []learn.EffectMove) string {
	out := make([]string, len(moves))
	for i, mv := range moves {
		out[i] = fmt.Sprintf("%s: %s to %s (%s: %s)", mv.ID, mv.From, mv.To, mv.Decision, mv.Reason)
	}
	return strings.Join(out, "\n    ")
}

// learnReport is `rashomon learn report` (LEARNING.md section 8): a reader
// of the label rows that writes nothing, so it is not refused in an agent
// session, as the lesson listing is not. It computes on read; only --apply
// keeps what it computed.
func learnReport(stdout io.Writer) error {
	st, err := openStoreForRead()
	if errors.Is(err, store.ErrNoStore) {
		_, err = fmt.Fprintln(stdout, "no lessons: nothing has been recorded here")
		return err
	}
	if err != nil {
		return err
	}
	rec, err := store.ReadInstallRecord(st.Root())
	if err != nil {
		return err
	}
	l, err := openLedgerReadOnly()
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, learnOffNote()+quarantineLine(l.QuarantinedAt()))
	tiers := map[string]learn.Tier{}
	for _, ls := range l.Lessons() {
		tiers[ls.ID] = ls.Tier
	}
	return printEffects(stdout, learn.Observations(l.EffectRows(), rec.InstallID, l.Project()), tiers)
}

// clip is s cut to n bytes with "..." where it was, so a lesson's name never
// pushes a line past 80 columns.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}

// interval is a report's interval or the reason there is none.
func interval(iv learn.Interval) string {
	if !iv.OK {
		return "too few developers for an interval"
	}
	return fmt.Sprintf("[%+.3f, %+.3f]", iv.Lo, iv.Hi)
}

// lessonInterval is one lesson's interval in the report: iv, the one over
// developers that moves a tier, where there is one. Too few developers give
// none, and the line then says how many there are of how many, and gives the
// interval over these pairs' own sessions, which moves no tier.
func lessonInterval(in []learn.Obs, iv learn.Interval) string {
	if iv.OK {
		return interval(iv)
	}
	siv := learn.SessionBootstrap(in, learn.LookAlpha)
	if !siv.OK {
		return interval(iv)
	}
	devs := map[string]bool{}
	for _, o := range in {
		devs[o.Developer] = true
	}
	word := "devs"
	if len(devs) == 1 {
		word = "dev"
	}
	if siv.Lo == siv.Hi {
		return fmt.Sprintf("%d %s (%d for org); session %+.3f (no spread)", len(devs), word, learn.MinDevelopers, siv.Lo)
	}
	return fmt.Sprintf("%d %s (%d for org); session %s", len(devs), word, learn.MinDevelopers, interval(siv))
}

// printEffects is the report: per lesson the effect, the arms beside it, the
// tier rule's reading and the early rule of the fit, then the pooled effect
// of each mode that has pairs. Lines are at most 80 columns.
func printEffects(w io.Writer, obs []learn.Obs, tiers map[string]learn.Tier) error {
	var order []string
	byLesson := map[string][]learn.Obs{}
	for _, o := range obs {
		if _, ok := byLesson[o.Lesson]; !ok {
			order = append(order, o.Lesson)
		}
		byLesson[o.Lesson] = append(byLesson[o.Lesson], o)
	}
	fits := map[string]learn.Fitted{}
	for _, f := range learn.FitEffects(obs) {
		fits[f.Lesson] = f
	}
	if len(order) == 0 {
		_, err := fmt.Fprintln(w, "no closed pairs yet: nothing to estimate")
		return err
	}
	fmt.Fprintf(w, "effect = holdout minus treated recurrence; interval %.1f%%,\n"+
		"cluster bootstrap over developers (fit %s)\n", 100*(1-learn.LookAlpha), learn.FitRule)
	for _, id := range order {
		in := byLesson[id]
		s := learn.EffectOf(in)
		iv := learn.Bootstrap(in, false, learn.LookAlpha)
		fmt.Fprintf(w, "%s %s: ", clip(id, 30), in[0].Mode)
		if !s.Defined() {
			fmt.Fprintf(w, "no effect yet: holdout %d pairs, treated %d\n", s.Holdout.N, s.Treated.N)
			continue
		}
		fmt.Fprintf(w, "effect %+.3f\n    %s\n", s.Effect, lessonInterval(in, iv))
		fmt.Fprintf(w, "    holdout %d/%d recurred, treated %d/%d; opportunity %.0f%% / %.0f%%\n",
			s.Holdout.Recurred, s.Holdout.N, s.Treated.Recurred, s.Treated.N,
			100*s.Holdout.OppRate(), 100*s.Treated.OppRate())
		if s.CheckKnown {
			flag := ""
			if s.Avoidance {
				flag = ": avoidance harm"
			}
			fmt.Fprintf(w, "    check rate %.0f%% / %.0f%%%s\n", 100*s.Holdout.CheckRate(), 100*s.Treated.CheckRate(), flag)
		}
		if tier, ok := tiers[id]; ok {
			d, why := learn.DecideFor(tier, s, iv, learn.ArmDevelopers(in))
			if d == learn.DecisionNone {
				d = "no move"
			}
			fmt.Fprintf(w, "    %s: %s (%s)\n", tier, d, why)
		}
		if f, ok := fits[id]; ok {
			early := f.Early
			if early == learn.DecisionNone {
				early = "no early move"
			}
			fmt.Fprintf(w, "    fit: effect %+.3f, P(>0) %.3f, P(|e|<%.2f) %.3f; %s\n",
				f.Effect, f.PPositive, learn.ParkBand, f.PPark, early)
		}
	}
	for _, mode := range []string{learn.ModePreventive, learn.ModeCorrective} {
		in := learn.InMode(obs, mode)
		if len(in) == 0 {
			continue
		}
		p := learn.PooledEffect(obs, mode)
		if !p.Defined() {
			fmt.Fprintf(w, "pooled %s: no repository has both arms yet\n", mode)
			continue
		}
		fmt.Fprintf(w, "pooled %s: effect %+.3f\n    %s\n", mode, p.Effect,
			interval(learn.Bootstrap(in, true, learn.LookAlpha)))
	}
	return nil
}
