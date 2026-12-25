package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/spend"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
	"github.com/altrace-dev-role/rashomon/internal/xray"
)

// mineOptions is what `learn mine` was asked for.
type mineOptions struct {
	days   int
	budget time.Duration
	// agent is whose sessions are read: a reader's name (readers.All), or
	// mineAll.
	agent string
	// mode is the delivery mode proposed lessons get: preventive or corrective.
	mode string
}

// cmdLearnMine is `rashomon learn mine [--days N] [--budget DURATION]
// [--agent NAME]` (docs/autosteer/LEARNING.md, section 5.1): the mistakes in
// this project's transcripts of the last N days, Claude Code's unless --agent
// names another agent or all of them, kept in the project's learning state,
// and the lessons they make candidates of, added at proposed. Each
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
	if err := refuseLearnOff(); err != nil {
		return err
	}
	// The sessions are this checkout's (baseline.Key), so a run from a
	// subdirectory reads all of them. The ledger they are kept in is the
	// repository's (learn.ProjectDir): a run in each clone adds to one.
	root, spelled, err := mineRoot()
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
	found, err := findMined(time.Now(), o, root, spelled)
	if err != nil {
		return err
	}
	res, err := learn.Mine(l, found.sources(), learn.MineOptions{Budget: o.budget, Read: claudecode.ReadContent, Mode: o.mode})
	if err != nil {
		return err
	}
	if err := res.Write(stdout); err != nil {
		return err
	}
	found.writeLeftOut(stdout)
	return nil
}

// mineRoot is the project the working directory is in, refused where it is too
// wide to be one (baseline.WideRoot, with the home folder's links resolved and
// as it is spelled): a home folder kept in git for its dotfiles is the checkout
// of every directory below it that has none, and with no git a run there would
// still take in, of the other agents' sessions, those of every project. It is
// returned with its links resolved and as the working directory spells it: an
// agent names its folder for a directory by the spelling it was started with.
func mineRoot() (root, spelled string, err error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	root = baseline.Key(cwd)
	home, _ := os.UserHomeDir() // "" still refuses a filesystem root
	for _, h := range []string{home, baseline.Resolve(home)} {
		if why := baseline.WideRoot(root, h); why != "" {
			return "", "", fmt.Errorf("learn mine: %s %s, so the sessions under it are not one project's; run it in the project's own directory", root, why)
		}
	}
	return root, xray.Spelled(cwd, root), nil
}

// minedFile is one transcript to mine and when it was last written.
type minedFile struct {
	learn.MineSource
	mtime time.Time
}

// minedFiles is the transcripts of a run, and what it passed over: those of
// other projects, those older than the window, the files and folders that
// could not be read, and why an agent's folder could not be looked in.
type minedFiles struct {
	files                 []minedFile
	others, stale, unread int
	unlisted              error
}

// sources is the transcripts oldest first, whichever agent wrote them, so that
// each is read against the passing outputs of the sessions before it.
func (m minedFiles) sources() []learn.MineSource {
	files := slices.Clone(m.files)
	slices.SortStableFunc(files, func(a, b minedFile) int { return a.mtime.Compare(b.mtime) })
	out := make([]learn.MineSource, len(files))
	for i, f := range files {
		out[i] = f.MineSource
	}
	return out
}

func (m minedFiles) writeLeftOut(w io.Writer) {
	if m.others > 0 {
		fmt.Fprintf(w, "%d transcripts of other projects were not read\n", m.others)
	}
	if m.stale > 0 {
		fmt.Fprintf(w, "%d transcripts older than that were not read\n", m.stale)
	}
	if m.unread > 0 {
		fmt.Fprintf(w, "%d files or folders could not be read and are not counted\n", m.unread)
	}
	if m.unlisted != nil {
		fmt.Fprintf(w, "some sessions could not be looked for: %v\n", m.unlisted)
	}
}

// findMined lists the transcripts of root's sessions the run is asked for.
// Claude Code's alone, the default, are looked for in its own config directory
// (settings.ConfigDir). Every other agent's, and Claude Code's beside them, are
// the X-Ray's: under the home folder, tied to root by the directory or the
// files each session records. CLAUDE_CONFIG_DIR says Claude Code's are
// elsewhere, which the X-Ray does not follow, so where it is set they are
// looked for there as the default run does. A run for every agent goes on past
// a directory there it cannot list, and says so (unlisted); a run for Claude
// Code alone has nothing else to read and fails. root is the project with its
// links resolved, and spelled as the person spells it (mineRoot).
func findMined(now time.Time, o mineOptions, root, spelled string) (minedFiles, error) {
	var m minedFiles
	own := o.agent == mineClaude || o.agent == mineAll && os.Getenv("CLAUDE_CONFIG_DIR") != ""
	if own {
		files, stale, unread, err := mainTranscripts(now, o.days)
		if err != nil && o.agent != mineAll {
			return m, err
		}
		m.unlisted = err
		m.stale, m.unread = stale, unread
		for _, f := range files {
			mine, err := claudeSessionOf(root, f.Path)
			if err != nil {
				m.unread++
				continue
			}
			if mine == "" {
				m.others++
				continue
			}
			m.files = append(m.files, minedFile{learn.MineSource{Path: f.Path, Session: f.Session, Root: mine}, f.mtime})
		}
	}
	if o.agent == mineClaude {
		return m, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return m, err
	}
	found, err := xray.Discover(home, spelled, xray.Query{Since: spend.WindowStart(now, o.days), Skip: func(agent string) bool {
		return o.agent != mineAll && agent != o.agent || own && agent == mineClaude
	}})
	m.unlisted = errors.Join(m.unlisted, err)
	m.others, m.stale, m.unread = m.others+found.Others, m.stale+found.Stale, m.unread+found.Unread
	for _, f := range found.Files {
		info, err := os.Stat(f.Path)
		if err != nil {
			m.unread++
			continue
		}
		m.files = append(m.files, minedFile{sourceOf(f), info.ModTime()})
	}
	return m, nil
}

// errNoHead is a transcript whose first record is longer than mineHead, so the
// directory it records was not read.
var errNoHead = errors.New("the first record is too long to say whose session it is")

// claudeSessionOf is root as the session of the Claude Code transcript at path
// spells it, "" where the session is not of root. Its folder is named for the
// directory the session began in, a dash for each character that is no letter
// or digit, so the name says only that it may be root's: my_app, my-app and
// my/app are one name, and one that goes on after root's with a dash is a
// folder below root or a sibling (app and app-2). The directory the session records says which, and it is root's where
// root is that directory's own checkout (baseline.KeyOf): a repository inside
// root, a submodule or a vendored clone, is a project of its own. A session that
// records none is root's where the folder has root's very name. The error is of
// a file that could not be read to tell.
func claudeSessionOf(root, path string) (string, error) {
	folder, own := filepath.Base(filepath.Dir(path)), claudeProjectDir(root)
	if folder != own && !strings.HasPrefix(folder, own+"-") {
		return "", nil
	}
	f, err := regfile.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // read only
	cwd, steps := "", 0
	named := func() bool { return cwd != "" }
	if _, err := claudecode.ReadContent(untilReader{io.LimitReader(f, mineHead), named}, func(s trace.Step) { cwd, steps = cmp.Or(cwd, s.Cwd), steps+1 }); err != nil {
		return "", err
	}
	if cwd != "" {
		if baseline.KeyOf(baseline.Resolve(cwd)) != root {
			return "", nil
		}
		return xray.Spelled(cwd, root), nil
	}
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if steps == 0 && info.Size() > mineHead {
		return "", errNoHead
	}
	if folder != own {
		return "", nil
	}
	return root, nil
}

// untilReader is r up to the read after done is true, so a reader with no way to
// stop early stops there.
type untilReader struct {
	r    io.Reader
	done func() bool
}

func (u untilReader) Read(p []byte) (int, error) {
	if u.done() {
		return 0, io.EOF
	}
	return u.r.Read(p)
}

// mineHead is how much of a file is read for the session and the directory it
// names: a Codex file names both on its first line, which holds the agent's
// instructions too.
const mineHead = 256 << 10

// sourceOf is f to mine, by its agent's reader. The miner reads a file in
// parts, from its mark on, and a part need not hold the line that names the
// session and the directory; Cursor's and Antigravity's files name neither. A
// step that lacks one is given the file's own, so that an episode has the same
// id and the same key whichever part it is read from.
func sourceOf(f xray.File) learn.MineSource {
	named := sync.OnceValues(func() (session, cwd string) {
		session, cwd = pathSession(f.Path), f.Root
		file, err := regfile.Open(f.Path)
		if err != nil {
			return session, cwd
		}
		defer file.Close() //nolint:errcheck // read only
		first := true
		f.Reader.Read(io.LimitReader(file, mineHead), func(s trace.Step) { //nolint:errcheck // a head that does not read names nothing
			if first {
				first, session, cwd = false, cmp.Or(s.Session, session), cmp.Or(s.Cwd, cwd)
			}
		})
		return session, cwd
	})
	return learn.MineSource{Path: f.Path, Session: pathSession(f.Path), Root: f.Root, Read: func(r io.Reader, fn func(trace.Step)) (int, error) {
		session, cwd := named()
		return f.Reader.Read(r, func(s trace.Step) {
			s.Session, s.Cwd = cmp.Or(s.Session, session), cmp.Or(s.Cwd, cwd)
			fn(s)
		})
	}}
}

// pathSession is the session a transcript's path names: the file's own name,
// or, for a client that keeps each conversation in a folder of its own and
// calls every transcript the same, that folder's.
func pathSession(path string) string {
	if dir, _, ok := strings.Cut(filepath.ToSlash(path), "/.system_generated/"); ok {
		return filepath.Base(dir)
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// The agents --agent takes beside those there is a reader for: every one, and
// the default.
const (
	mineAll    = "all"
	mineClaude = "claude-code"
)

// mineAgent is v if --agent takes it. The names are the reader table's, so an
// agent added there is one a run can be asked for.
func mineAgent(v string) (string, error) {
	var names []string
	for _, r := range readers.All() {
		names = append(names, r.Agent)
	}
	if v == mineAll || slices.Contains(names, v) {
		return v, nil
	}
	return "", fmt.Errorf("--agent takes %s or %s, got %q", strings.Join(names, ", "), mineAll, v)
}

// mineArgs reads --days N (replay's rule), --budget DURATION, --agent NAME and --mode MODE.
func mineArgs(args []string) (mineOptions, error) {
	o := mineOptions{days: auditDays, agent: mineClaude, mode: learn.ModePreventive}
	for i := 0; i < len(args); i += 2 {
		if args[i] != "--days" && args[i] != "--budget" && args[i] != "--agent" && args[i] != "--mode" {
			return o, fmt.Errorf("unknown argument %q", args[i])
		}
		if i+1 >= len(args) {
			return o, fmt.Errorf("%s needs a value", args[i])
		}
		v := args[i+1]
		if args[i] == "--mode" {
			if v != learn.ModePreventive && v != learn.ModeCorrective {
				return o, fmt.Errorf("--mode takes %s or %s, got %q", learn.ModePreventive, learn.ModeCorrective, v)
			}
			o.mode = v
			continue
		}
		if args[i] == "--agent" {
			var err error
			if o.agent, err = mineAgent(v); err != nil {
				return o, err
			}
			continue
		}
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
