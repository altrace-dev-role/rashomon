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
	"github.com/altrace-dev-role/rashomon/internal/install"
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
	days         int
	label, score string
	agent        string
}

// cmdLearnReplay is `rashomon learn replay [--days N] [--agent NAME] [--label FILE | --score FILE]`
// (docs/autosteer/LEARNING.md, section 9): the episodes the detectors find in
// Claude Code's transcripts under settings.ConfigDir (or another agent's with
// --agent, via xray.Discover), the files spend.Discover
// finds, and what the candidate gate makes of them, read as audit reads them:
// here, in memory, with no store opened, nothing kept, no model and no
// connection. A transcript that cannot be opened is counted as unread, not an
// error. --label writes a blind sample to a file the person names, which only
// they run: the file holds text drawn from their sessions. --score reads the
// marks back and reads no transcript.
func cmdLearnReplay(args []string, stdout io.Writer) error {
	o, err := replayArgs(args)
	if err != nil {
		return err
	}
	if o.score != "" {
		return replayScore(o.score, stdout)
	}
	if o.label != "" {
		if s := selfguard.AgentSignal(os.Getenv); s != "" {
			return selfguard.Refusal(s, "the label file holds text drawn from your sessions", "learn replay --label", "written")
		}
		if err := refuseRecent("the label file holds text drawn from your sessions", "learn replay --label", "written"); err != nil {
			return err
		}
		if _, err := os.Lstat(o.label); err == nil {
			return fmt.Errorf("%s exists already; name a file that does not, and nothing was written", o.label)
		}
	}
	var (
		sessions []learn.ReplaySession
		notes    string
	)
	if o.agent == mineClaude {
		sessions, notes, err = replayRead(time.Now(), o.days)
	} else {
		sessions, notes, err = replayReadAgents(time.Now(), o.days, o.agent)
	}
	if err != nil {
		return err
	}
	if _, err := io.WriteString(stdout, learnOffNote()); err != nil {
		return err
	}
	rep := learn.Replay(sessions)
	if err := rep.Write(stdout); err != nil {
		return err
	}
	if _, err := io.WriteString(stdout, notes); err != nil {
		return err
	}
	if o.label == "" {
		return nil
	}
	rows := rep.Sample(replayLabelEpisodes, replayLabelCandidates)
	if err := writeLabelFile(o.label, rows); err != nil {
		return err
	}
	// The second line is a command the person pastes into a shell, so the
	// name is quoted as a shell reads it; the first is only a report of what
	// was written and names the file as given.
	_, err = fmt.Fprintf(stdout, "wrote %d rows to %s\nfill in each \"mark\" with yes or no, then run\n  rashomon learn replay --score %s\n", len(rows), o.label, install.ShellQuote(o.label))
	return err
}

// replayArgs reads --days N (audit's rule: a whole number of days from 1 to
// spend.MaxDays), --agent NAME, --label FILE and --score FILE, the last alone.
func replayArgs(args []string) (replayOptions, error) {
	o := replayOptions{days: auditDays, agent: mineClaude}
	for i := 0; i < len(args); i++ {
		if i+1 >= len(args) {
			if args[i] == "--days" || args[i] == "--label" || args[i] == "--score" || args[i] == "--agent" {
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
		case "--agent":
			a, err := mineAgent(v)
			if err != nil {
				return o, err
			}
			o.agent = a
		case "--label":
			o.label = v
		case "--score":
			o.score = v
		default:
			return o, fmt.Errorf("unknown argument %q", args[i])
		}
		i++
	}
	if o.score != "" && (o.label != "" || o.days != auditDays || o.agent != mineClaude || len(args) != 2) {
		return o, errors.New("--score reads a marked label file and takes nothing else")
	}
	return o, nil
}

// transcript is a main transcript on the disk with its modification time.
type transcript struct {
	spend.TranscriptFile
	mtime time.Time
}

// mainTranscripts lists the main transcripts of the days days before now
// (a subagent's steps belong to its parent's session), oldest first. stale
// counts those older than the window; unread the files and folders that
// could not be read.
func mainTranscripts(now time.Time, days int) (files []transcript, stale, unread int, err error) {
	configDir, err := settings.ConfigDir()
	if err != nil {
		return nil, 0, 0, err
	}
	found, err := spend.Discover(configDir, spend.WindowStart(now, days))
	if err != nil {
		return nil, 0, 0, err
	}
	unread = found.UnreadableDirs
	for _, f := range found.Files {
		if f.Subagent {
			continue
		}
		fi, err := os.Stat(f.Path)
		if err != nil {
			unread++
			continue
		}
		files = append(files, transcript{f, fi.ModTime()})
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].mtime.Before(files[j].mtime) })
	return files, found.Stale, unread, nil
}

// replayRead reads the transcripts of the days days before now, main
// transcripts only, oldest first so each session's fingerprints are taken
// against the passing outputs of the sessions before it, one session in
// memory at a time. notes is what was not read, in the lines audit's card
// uses.
func replayRead(now time.Time, days int) (sessions []learn.ReplaySession, notes string, err error) {
	files, stale, unread, err := mainTranscripts(now, days)
	if err != nil {
		return nil, "", err
	}
	base := episode.Baseline{}
	skipped := 0
	for _, f := range files {
		steps, n, err := replaySteps(f.Path)
		if err != nil {
			unread++
			continue
		}
		skipped += n
		own, external := episode.Split(steps, episode.Options{Baseline: base, Pushback: episode.DefaultPushback})
		s := learn.ReplaySession{ID: f.Session, Episodes: own, External: external}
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

// writeLabelFile writes rows to a new file only the person can read: it never
// replaces one.
func writeLabelFile(path string, rows []learn.LabelRow) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := learn.WriteLabels(f, rows); err != nil {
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
