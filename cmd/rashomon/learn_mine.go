package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/spend"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
)

// mineOptions is what `learn mine` was asked for.
type mineOptions struct {
	days   int
	budget time.Duration
}

// cmdLearnMine is `rashomon learn mine [--days N] [--budget DURATION]`
// (docs/autosteer/LEARNING.md, section 5.1): the mistakes in this project's
// Claude Code transcripts of the last N days, kept in the project's learning
// state, and the lessons they make candidates of, added at proposed. Each
// transcript is read from where the last run stopped, and only read: no model
// and no connection. It keeps text drawn from the person's sessions, so an
// agent session is refused; the lessons it adds reach an agent only once a
// person approves them at a terminal, as any lesson does. --budget stops the
// reading after that long (a Go duration, "2s"); none is no limit.
func cmdLearnMine(args []string, stdout io.Writer) error {
	if s := selfguard.AgentSignal(os.Getenv); s != "" {
		return selfguard.Refusal(s, "the miner keeps text drawn from your sessions", "learn mine", "written")
	}
	if err := refuseRecent("the miner keeps text drawn from your sessions", "learn mine", "written"); err != nil {
		return err
	}
	o, err := mineArgs(args)
	if err != nil {
		return err
	}
	l, err := openLedgerSaying(stdout)
	if errors.Is(err, store.ErrNoStore) {
		_, err = fmt.Fprintln(stdout, "nothing has been recorded here, so there is nothing to mine into")
		return err
	}
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	files, stale, unread, err := mainTranscripts(time.Now(), o.days)
	if err != nil {
		return err
	}
	// The learning state is the repository's (baseline.Key, as the ledger's
	// is), so a run from a subdirectory reads the repository's sessions.
	root := baseline.Key(cwd)
	var sources []learn.MineSource
	for _, f := range files {
		if filepath.Base(filepath.Dir(f.Path)) == claudeProjectDir(root) {
			sources = append(sources, learn.MineSource{Path: f.Path, Session: f.Session})
		}
	}
	res, err := learn.Mine(l, sources, learn.MineOptions{Budget: o.budget, Read: claudecode.ReadContent})
	if err != nil {
		return err
	}
	if err := res.Write(stdout); err != nil {
		return err
	}
	if n := len(files) - len(sources); n > 0 {
		fmt.Fprintf(stdout, "%d transcripts of other projects were not read\n", n)
	}
	if stale > 0 {
		fmt.Fprintf(stdout, "%d transcripts older than that were not read\n", stale)
	}
	if unread > 0 {
		fmt.Fprintf(stdout, "%d files or folders could not be read and are not counted\n", unread)
	}
	return nil
}

// mineArgs reads --days N (replay's rule) and --budget DURATION.
func mineArgs(args []string) (mineOptions, error) {
	o := mineOptions{days: auditDays}
	for i := 0; i < len(args); i += 2 {
		if args[i] != "--days" && args[i] != "--budget" {
			return o, fmt.Errorf("unknown argument %q", args[i])
		}
		if i+1 >= len(args) {
			return o, fmt.Errorf("%s needs a value", args[i])
		}
		v := args[i+1]
		if args[i] == "--budget" {
			d, err := time.ParseDuration(v)
			if err != nil || d < 0 {
				return o, fmt.Errorf("--budget needs a duration such as 2s, got %q", v)
			}
			o.budget = d
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > spend.MaxDays {
			return o, fmt.Errorf("--days needs a whole number of days from 1 to %d, got %q", spend.MaxDays, v)
		}
		o.days = n
	}
	return o, nil
}

// claudeProjectDir is the name of the folder under projects/ Claude Code keeps
// the sessions of a working directory in: the path with every character that
// is not a letter or a digit made a dash.
func claudeProjectDir(cwd string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, cwd)
}
