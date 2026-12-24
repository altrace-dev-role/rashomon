package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/spend"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
)

type replaySource struct {
	session string
	path    string
	mtime   time.Time
	read    func(io.Reader, func(trace.Step)) (int, error)
}

// replayReadAgents reads transcripts of the requested agent (or all agents)
// within the last days days before now, oldest first, in memory only.
func replayReadAgents(now time.Time, days int, agent string) (sessions []learn.ReplaySession, notes string, err error) {
	from := spend.WindowStart(now, days)
	var sources []replaySource
	stale, unread := 0, 0
	var unlisted error
	ownClaude := agent == mineAll && os.Getenv("CLAUDE_CONFIG_DIR") != ""
	if ownClaude {
		files, s, u, merr := mainTranscripts(now, days)
		stale, unread = s, u
		unlisted = merr
		for _, f := range files {
			sources = append(sources, replaySource{session: f.Session, path: f.Path, mtime: f.mtime})
		}
	}
	home, herr := os.UserHomeDir()
	if herr != nil {
		if len(sources) == 0 {
			return nil, "", herr
		}
		unlisted = errors.Join(unlisted, herr)
	} else {
		seen := make(map[string]bool)
		for _, r := range readers.All() {
			if agent != mineAll && r.Agent != agent || ownClaude && r.Agent == mineClaude {
				continue
			}
			paths, rerr := r.Sessions(home)
			unlisted = errors.Join(unlisted, rerr)
			for _, p := range paths {
				key := p
				if resolved, err := filepath.EvalSymlinks(p); err == nil {
					key = resolved
				}
				if seen[key] {
					continue
				}
				seen[key] = true
				info, serr := os.Stat(p)
				switch {
				case serr != nil:
					unread++
				case info.ModTime().Before(from):
					stale++
				default:
					sources = append(sources, replaySource{
						session: pathSession(p),
						path:    p,
						mtime:   info.ModTime(),
						read:    r.Read,
					})
				}
			}
		}
	}
	slices.SortStableFunc(sources, func(a, b replaySource) int { return a.mtime.Compare(b.mtime) })
	base := episode.Baseline{}
	skipped := 0
	for _, src := range sources {
		var steps []trace.Step
		var n int
		var rerr error
		if src.read == nil {
			steps, n, rerr = replaySteps(src.path)
		} else {
			steps, n, rerr = replayAgentSteps(src.path, src.read)
		}
		if rerr != nil {
			unread++
			continue
		}
		skipped += n
		sessionID := src.session
		for i := range steps {
			steps[i].Session = cmp.Or(steps[i].Session, sessionID)
		}
		own, external := episode.Split(steps, episode.Options{Baseline: base, Pushback: episode.DefaultPushback})
		s := learn.ReplaySession{ID: sessionID, Episodes: own, External: external}
		for _, st := range steps {
			if !st.At.IsZero() {
				s.Start = st.At
				break
			}
		}
		base.Learn(steps, "")
		sessions = append(sessions, s)
	}
	if stale > 0 {
		notes += fmt.Sprintf("%d transcripts older than that were not read\n", stale)
	}
	if unread > 0 {
		notes += fmt.Sprintf("%d files or folders could not be read and are not counted\n", unread)
	}
	if skipped > 0 {
		notes += fmt.Sprintf("%d records were too long to read and are not counted\n", skipped)
	}
	if unlisted != nil {
		notes += fmt.Sprintf("some sessions could not be looked for: %v\n", unlisted)
	}
	return sessions, notes, nil
}

func replayAgentSteps(path string, read func(io.Reader, func(trace.Step)) (int, error)) ([]trace.Step, int, error) {
	f, err := regfile.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close() //nolint:errcheck // read-only
	var steps []trace.Step
	skipped, err := read(f, func(s trace.Step) { steps = append(steps, s) })
	return steps, skipped, err
}
