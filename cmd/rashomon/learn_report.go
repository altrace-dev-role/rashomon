package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// learnReport is `rashomon learn report` (LEARNING.md section 8): a reader
// of the label rows that writes nothing, so it is not refused in an agent
// session, as the lesson listing is not. It computes on read; no effects
// file is kept.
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
	_, project, err := bodiesProject()
	if err != nil {
		return err
	}
	return printEffects(stdout, learn.Observations(l.LabelRows(), rec.InstallID, project), tiers)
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
		fmt.Fprintf(w, "effect %+.3f\n    %s\n", s.Effect, interval(iv))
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
			d, why := learn.Decide(tier, s, iv)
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
