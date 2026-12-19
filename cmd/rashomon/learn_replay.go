package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/settings"
	"github.com/altrace-dev-role/rashomon/internal/spend"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
)

// The most rows a label file holds of each type: enough to read a precision
// off, few enough to mark in a sitting.
const (
	replayLabelEpisodes   = 50
	replayLabelCandidates = 20
)

// replayOptions is what `learn replay` was asked for.
type replayOptions struct {
	days                  int
	label, score, propose string
}

// cmdLearnReplay is `rashomon learn replay [--days N] [--label FILE] [--propose FILE] | --score FILE`
// (docs/autosteer/LEARNING.md, section 9): the episodes the detectors find in
// Claude Code's transcripts under settings.ConfigDir, the files spend.Discover
// finds, and what the candidate gate makes of them, read as audit reads them:
// here, in memory, with no store opened, nothing kept, no model and no
// connection. A transcript that cannot be opened is counted as unread, not an
// error. --label writes a blind sample to a file the person names, which only
// they run: the file holds text drawn from their sessions. --propose writes the
// candidates as lessons at proposed to a file the person names, the same way,
// for them to read and add with `rashomon learn import`: replay itself adds
// nothing to the ledger. --score reads the marks back and reads no transcript.
func cmdLearnReplay(args []string, stdout io.Writer) error {
	o, err := replayArgs(args)
	if err != nil {
		return err
	}
	if o.score != "" {
		return replayScore(o.score, stdout)
	}
	if o.label != "" || o.propose != "" {
		if s := selfguard.AgentSignal(os.Getenv); s != "" {
			what, cmd := "the label file holds", "learn replay --label FILE"
			switch {
			case o.label != "" && o.propose != "":
				what, cmd = "the label and proposal files hold", "learn replay --label FILE --propose FILE"
			case o.propose != "":
				what, cmd = "the proposal file holds", "learn replay --propose FILE"
			}
			return selfguard.Refusal(s, what+" text drawn from your sessions", cmd, "written")
		}
		for _, path := range []string{o.label, o.propose} {
			if path == "" {
				continue
			}
			if _, err := os.Lstat(path); err == nil {
				return fmt.Errorf("%s exists already; name a file that does not, and nothing was written", path)
			}
		}
		if o.label != "" && o.label == o.propose {
			return errors.New("--label and --propose need two different files; nothing was written")
		}
	}
	sessions, notes, err := replayRead(time.Now(), o.days)
	if err != nil {
		return err
	}
	rep := learn.Replay(sessions)
	if err := rep.Write(stdout); err != nil {
		return err
	}
	if _, err := io.WriteString(stdout, notes); err != nil {
		return err
	}
	if o.label != "" {
		rows := rep.Sample(replayLabelEpisodes, replayLabelCandidates)
		if err := writeNewFile(o.label, func(w io.Writer) error { return learn.WriteLabels(w, rows) }); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(stdout, "wrote %d rows to %s\nfill in each \"mark\" with yes or no, then run\n  rashomon learn replay --score %s\n", len(rows), o.label, o.label); err != nil {
			return err
		}
	}
	if o.propose == "" {
		return nil
	}
	lessons, left := rep.Proposals()
	if err := writeNewFile(o.propose, func(w io.Writer) error { return learn.WriteProposals(w, lessons) }); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %d proposed lessons to %s\n", len(lessons), o.propose)
	if left > 0 {
		fmt.Fprintf(stdout, "%d candidates could not be worded as a lesson the renderer accepts and were left out\n", left)
	}
	if len(lessons) == 0 {
		return nil
	}
	_, err = fmt.Fprintf(stdout, "read it, remove any lesson you do not want, then run\n  rashomon learn import %s\nimported lessons stay proposed and reach the agent only after rashomon learn approve ID\n", o.propose)
	return err
}

// replayArgs reads --days N (audit's rule: a whole number of days from 1 to
// spend.MaxDays), --label FILE, --propose FILE and --score FILE, the last alone.
func replayArgs(args []string) (replayOptions, error) {
	o := replayOptions{days: auditDays}
	for i := 0; i < len(args); i++ {
		if i+1 >= len(args) {
			if args[i] == "--days" || args[i] == "--label" || args[i] == "--propose" || args[i] == "--score" {
				return o, fmt.Errorf("%s needs a value", args[i])
			}
			return o, fmt.Errorf("unknown argument %q", args[i])
		}
		v := args[i+1]
		switch args[i] {
		case "--days":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > spend.MaxDays {
				return o, fmt.Errorf("--days needs a whole number of days from 1 to %d, got %q", spend.MaxDays, v)
			}
			o.days = n
		case "--label":
			o.label = v
		case "--propose":
			o.propose = v
		case "--score":
			o.score = v
		default:
			return o, fmt.Errorf("unknown argument %q", args[i])
		}
		i++
	}
	if o.score != "" && (o.label != "" || o.days != auditDays || len(args) != 2) {
		return o, errors.New("--score reads a marked label file and takes nothing else")
	}
	return o, nil
}

// replayRead reads the transcripts of the days days before now, main
// transcripts only (a subagent's steps belong to its parent's session), oldest
// first so each session's fingerprints are taken against the passing outputs
// of the sessions before it, one session in memory at a time. notes is what
// was not read, in the lines audit's card uses.
func replayRead(now time.Time, days int) (sessions []learn.ReplaySession, notes string, err error) {
	configDir, err := settings.ConfigDir()
	if err != nil {
		return nil, "", err
	}
	found, err := spend.Discover(configDir, spend.WindowStart(now, days))
	if err != nil {
		return nil, "", err
	}
	type file struct {
		spend.TranscriptFile
		mtime time.Time
	}
	var files []file
	unread := found.UnreadableDirs
	for _, f := range found.Files {
		if f.Subagent {
			continue
		}
		fi, err := os.Stat(f.Path)
		if err != nil {
			unread++
			continue
		}
		files = append(files, file{f, fi.ModTime()})
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].mtime.Before(files[j].mtime) })
	base := episode.Baseline{}
	skipped := 0
	for _, f := range files {
		steps, n, err := replaySteps(f.Path)
		if err != nil {
			unread++
			continue
		}
		skipped += n
		s := learn.ReplaySession{ID: f.Session, Episodes: episode.Detect(steps, episode.Options{Baseline: base})}
		for _, st := range steps {
			if !st.At.IsZero() {
				s.Start = st.At
				break
			}
		}
		base.Learn(steps, "")
		sessions = append(sessions, s)
	}
	if found.Stale > 0 {
		notes += fmt.Sprintf("%d transcripts older than that were not read\n", found.Stale)
	}
	if unread > 0 {
		notes += fmt.Sprintf("%d files or folders could not be read and are not counted\n", unread)
	}
	if skipped > 0 {
		notes += fmt.Sprintf("%d records were too long to read and are not counted\n", skipped)
	}
	return sessions, notes, nil
}

// replaySteps reads one transcript's steps, with their content, and how many
// records were too long to read.
func replaySteps(path string) ([]trace.Step, int, error) {
	r, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer r.Close() //nolint:errcheck // read-only
	var steps []trace.Step
	skipped, err := claudecode.ReadContent(r, func(s trace.Step) { steps = append(steps, s) })
	return steps, skipped, err
}

// writeNewFile writes a new file only the person can read, the label file or
// the proposal file: it never replaces one.
func writeNewFile(path string, write func(io.Writer) error) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := write(f); err != nil {
		f.Close() //nolint:errcheck // the write error is the one to report
		return err
	}
	return f.Close()
}

// replayScore is `learn replay --score FILE`.
func replayScore(path string, stdout io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read-only
	s, err := learn.ReadScore(f)
	if err != nil {
		return err
	}
	return s.Write(stdout)
}
