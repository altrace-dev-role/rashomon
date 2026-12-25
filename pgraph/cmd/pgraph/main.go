// Command pgraph writes a Go repository's platform graph where the rashomon
// ledger verb reads it (card PL-WIRE1):
//
//	pgraph sync [-timeout d] [-cha-debounce d] [-timings] <root>
//	pgraph sync -hook [-timeout d] [-cha-debounce d] [-timings]
//
// loads every Go module at or under root (pgraph.ScanRoots) offline
// (pgraph.LoaderEnv), extracts the PROVEN facts and the ALGORITHMIC dispatch
// facts, reconciles them into the log root/.pgraph/pgraph.log holds, or a new
// one, and writes it back with the per-package file digests the load read
// (root/.pgraph/pgraph.digests). Deleting root/.pgraph forgets both. A sync
// that cannot load every module writes nothing: a partial log would read as
// a program with fewer packages.
//
// It is a command of its own, not a rashomon verb: the rashomon binary links
// no package that starts a process (H-17, TRU-40), so it cannot run this one;
// a person runs it, or Claude Code does from a hook entry (-hook, card
// PW1b-ON-230), and `rashomon report --ledger` reads what it wrote. Every
// sync holds a lock on the root while it reads and writes, and writes a walk
// file last, the digest of the tree it read, which lets a hook skip a tree
// that has not changed since.
//
// The two tiers run at two speeds (PF-PL6). PROVEN facts are extracted again
// only for a package whose files, or whose imports' files, changed since the
// last sync (pgraph.ExtractCached). The ALGORITHMIC ones rest on the whole
// program, dependency bodies included, so -cha-debounce d leaves them as they
// are where the log was written less than d ago, and loads without those
// bodies; -timings prints what each tier took.
//
// What it prints a person fits 80 columns and names no absolute path: the
// root reads as ".", the home directory as "~" and the Go root as $GOROOT. The
// summary keeps the tier names PROVEN and ALGORITHMIC, the words the PRD gives
// people for them (PF-PL4).
//
//	pgraph eval [-timeout d] [-labels path] <corpus>
//
// scores the dispatch facts of one Go module against hand-written labels
// (corpus/labels.tsv unless -labels names another file), prints their
// precision and recall, and writes nothing (PF-PL13, eval.go). Its figure is
// one line, longer than 80 columns, so that it can be quoted whole.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// defaultTimeout bounds the loads of one sync. Loading this repository's two
// modules with dependency bodies and building their dispatch took under two
// seconds on four cores (pgraph/cha.go's measurement); a minute leaves a
// repository thirty times its size room and still ends a sync that hangs.
const defaultTimeout = time.Minute

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = "usage: pgraph sync [-timeout d] [-cha-debounce d] [-timings] <root>\n" +
	"writes <root>/.pgraph, its graph and file digests; deleting it forgets them\n" +
	"       pgraph sync -hook [the same flags]: the same, as a Claude Code hook\n" +
	"       pgraph eval [-timeout d] [-labels path] <corpus>: score CHA on a corpus\n" +
	"       pgraph link [-timeout d] [-from REV] [-to REV] [-out-root DIR] <old-dir>\n" +
	"              <new-dir>: keep which symbols of old go by another id in new\n" +
	"       pgraph compact [-timeout d] <root>: drop retracted history from the log\n"

// columns is the width every line pgraph prints is fitted to.
const columns = 80

// hookInput is what -hook reads Claude Code's payload from.
var hookInput io.Reader = os.Stdin

// loads counts the syncs that went on to load the tree; tests read it to
// tell a sync that loaded from one the walk file let go.
var loads int

// errLocked is a sync that could not take the root's lock before its
// timeout: another sync of the same root is running.
var errLocked = errors.New("another sync of this root is still running; nothing was written")

// run is the command: 0 on a sync written, 1 on a sync that failed and wrote
// nothing, 2 on a usage error. With -hook it is 0 whatever happens (hookEnd).
// An eval's statuses are runEval's.
func run(args []string, stdout, stderr io.Writer) (code int) {
	if hookCall(args) {
		defer hookEnd(&code, stderr)
	}
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "sync": // the rest of this function
	case "eval":
		return runEval(args[1:], stdout, stderr)
	case "link":
		return runLink(args[1:], stdout, stderr)
	case "compact":
		return runCompact(args[1:], stdout, stderr)
	case "help", "-h", "-help", "--help":
		return usageEnd(nil, flag.ErrHelp, hookCall(args), stdout, stderr)
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	fl := newFlags("pgraph sync", stderr)
	timeout := fl.Duration("timeout", defaultTimeout, "the most the loads of one sync may take")
	hook := fl.Bool("hook", false, "run as a Claude Code hook: sync the call's project, silent, exit 0")
	debounce := fl.Duration("cha-debounce", 0, "keep the ALGORITHMIC facts of a log written less than this ago")
	timings := fl.Bool("timings", false, "print the time each tier took and the packages reused, on stderr with -hook")
	roots := 1
	err := fl.Parse(args[1:])
	if *hook {
		roots = 0
	}
	if err != nil || fl.NArg() != roots || *timeout <= 0 || *debounce < 0 {
		return usageEnd(fl, err, hookCall(args), stdout, stderr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	if *hook {
		start := hookStart(hookInput) // read first, so the writer's pipe never breaks
		if !hookAllowed() {
			return 0
		}
		s, err := hookSync(ctx, start, *debounce)
		if err != nil {
			fmt.Fprintln(stderr, hookLine(ctx, err))
		} else if *timings && s.modules > 0 {
			reportTimings(stderr, s)
		}
		return 0
	}
	root, err := filepath.Abs(fl.Arg(0))
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err == nil {
		var s synced
		if s, err = syncRoot(ctx, root, *debounce); err == nil {
			report(stdout, s)
			if *timings {
				reportTimings(stdout, s)
			}
			fmt.Fprint(stderr, sizeWarning(s.sizes))
			return 0
		}
	}
	if isColdModCache(err) {
		fmt.Fprint(stderr, coldCacheHint())
		return 1
	}
	fmt.Fprint(stderr, fitted(sanitize(err.Error(), fl.Arg(0), root)))
	return 1
}

// coldCache is what the go tool says of a module that is not in the module
// cache, under the GOPROXY=off every load runs with (pgraph.LoaderEnv).
const coldCache = "module lookup disabled by GOPROXY=off"

// isColdModCache is whether err is a load that wanted a module the module
// cache does not hold. A LoadError's text shows its first five messages, and
// the packages that import the missing module can fill all five, so every
// message is asked and not the text alone.
func isColdModCache(err error) bool {
	if err == nil {
		return false
	}
	var le *pgraph.LoadError
	if errors.As(err, &le) {
		for _, m := range le.Messages {
			if strings.Contains(m, coldCache) {
				return true
			}
		}
	}
	return strings.Contains(err.Error(), coldCache)
}

// coldCacheHint is what a person reads for a cold module cache, in place of
// the loader's list of imports that did not resolve: fixed words, no path,
// and the two commands on lines of their own so each can be copied whole.
func coldCacheHint() string {
	indent := strings.Repeat(" ", len("pgraph: "))
	return fitted("the Go module cache does not hold every module this code requires, "+
		"and a sync never uses the network, so nothing was written. At the root, run "+
		"these two (the first beside any nested go.mod too):") +
		indent + "go mod download\n" +
		indent + "pgraph sync .\n"
}

// report is a sync's two lines. One that kept the ALGORITHMIC facts says so:
// "+0 -0" would read as a run that found them unchanged.
func report(stdout io.Writer, s synced) {
	fmt.Fprintf(stdout, "pgraph: synced %s in %s into %s\n", count(s.Stats.PkgsTotal, "package"), count(s.modules, "module"),
		filepath.Join(pgraph.StateDir, pgraph.LogFile))
	if s.kept {
		fmt.Fprintf(stdout, "pgraph: facts PROVEN +%d -%d, ALGORITHMIC kept (-cha-debounce)\n", s.Proven.Asserted, s.Proven.Retracted)
		return
	}
	fmt.Fprintf(stdout, "pgraph: facts PROVEN +%d -%d, ALGORITHMIC +%d -%d\n",
		s.Proven.Asserted, s.Proven.Retracted, s.Algorithmic.Asserted, s.Algorithmic.Retracted)
}

// reportTimings is the line -timings adds: the load both tiers read, then
// each tier's own time, and how many packages' PROVEN facts were reused.
func reportTimings(w io.Writer, s synced) {
	cha := "kept"
	if !s.kept {
		cha = s.DispatchTime.Round(time.Millisecond).String()
	}
	fmt.Fprintf(w, "pgraph: timings load %s, proven %s, cha %s, cached %d/%d pkgs\n",
		s.load.Round(time.Millisecond), s.ProvenTime.Round(time.Millisecond), cha, s.Stats.PkgsCached, s.Stats.PkgsTotal)
}

// sanitize is msg with the root, as given and resolved, read as ".", the home
// directory as "~" and the Go root as $GOROOT, and without the "pgraph: " a
// library error leads with, wherever a wrapper put it, which the line adds
// once.
func sanitize(msg, given, root string) string {
	if abs, err := filepath.Abs(given); err == nil {
		msg = strings.ReplaceAll(msg, abs, ".")
	}
	if root != "" {
		msg = strings.ReplaceAll(msg, root, ".")
	}
	if g := runtime.GOROOT(); g != "" {
		msg = strings.ReplaceAll(msg, g, "$GOROOT")
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" && h != "/" {
		msg = strings.ReplaceAll(msg, h, "~")
	}
	return printable(strings.ReplaceAll(msg, "pgraph: ", ""))
}

// printable is s with nothing in it that a terminal obeys. An error names
// files, and a file or a directory may be named with an escape sequence, which
// would clear the screen or rewrite the line above. Each control or format
// rune (a bidirectional override, say) and each byte that is not UTF-8 reads
// as "?". A tab and a newline are left for the line breaking to take, and the
// white space that moves the cursor (a carriage return, a vertical tab, a form
// feed, U+0085) or ends a line (U+2028, U+2029) reads as a space.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n':
			return r
		case unicode.IsControl(r) && unicode.IsSpace(r) || unicode.In(r, unicode.Zl, unicode.Zp):
			return ' '
		case r == utf8.RuneError || unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return '?'
		}
		return r
	}, s)
}

// runeCut is where to cut s, which is longer than most bytes, so that the
// first part is at most most bytes and ends between two runes: a cut inside
// one would print two halves that are each no character.
func runeCut(s string, most int) int {
	cut := most
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	if cut == 0 {
		return most // no rune starts in reach: s is not UTF-8
	}
	return cut
}

// fitted is msg as "pgraph: " lines of at most columns bytes, broken at
// spaces and, where one word is longer than a line, inside it and between
// two runes (runeCut); continuation lines are indented under the first's
// text. What it returns is printable.
func fitted(msg string) string {
	const lead = "pgraph: "
	width := columns - len(lead)
	var b strings.Builder
	line := ""
	flush := func() {
		if b.Len() == 0 {
			b.WriteString(lead)
		} else {
			b.WriteString(strings.Repeat(" ", len(lead)))
		}
		b.WriteString(line + "\n")
		line = ""
	}
	for _, w := range strings.Fields(printable(msg)) {
		for len(w) > width {
			if line != "" {
				flush()
			}
			cut := runeCut(w, width)
			line = w[:cut]
			flush()
			w = w[cut:]
		}
		switch {
		case line == "":
			line = w
		case len(line)+1+len(w) <= width:
			line += " " + w
		default:
			flush()
			line = w
		}
	}
	if line != "" || b.Len() == 0 {
		flush()
	}
	return b.String()
}

// count is n and noun, plural but for one.
func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

// synced is what one sync did, for its lines of output: modules is 0 where
// there was nothing to sync, kept is whether -cha-debounce left the
// ALGORITHMIC facts as they were, and sizes is the bytes of the files it wrote
// that a reader caps.
type synced struct {
	pgraph.SyncReport
	modules int
	kept    bool
	load    time.Duration
	sizes   fileSizes
}

// syncRoot is a person's sync of abs, a root made absolute and
// symlink-resolved: under the root's lock, the walk, then the sync.
func syncRoot(ctx context.Context, abs string, debounce time.Duration) (synced, error) {
	unlock, locked, err := lockRoot(ctx, abs)
	if err != nil {
		return synced{}, err
	}
	defer unlock()
	tree, err := pgraph.WalkTree(ctx, abs)
	if err != nil {
		return synced{}, err
	}
	return syncLocked(ctx, abs, tree, debounce, locked)
}

// syncLocked loads the modules of abs, whose lock the caller holds and which
// walked to tree before the load, reconciles the log and writes the log, then
// the digests, then the walk file. In that order: between the first two
// writes the digests are the last sync's, so a file changed since reads stale
// and its package's facts unknown; the other order would let new digests
// vouch for old facts. The walk file is last, since it vouches for both.
//
// locked is whether the caller does hold the lock (lockRoot's held): where
// there is none to take, the sync runs all the same and leaves the temp files
// it finds, since one may be a sync's that is running now (removeCut).
//
// Where the log was written less than debounce ago and holds dispatch facts,
// the modules are loaded without dependency bodies and those facts are kept.
// They may then be behind the tree, so the walk file is written as chaBehind
// says, and the next hook past the debounce syncs a tree that has not
// changed since. A kept sync that changes no fact leaves the log file alone,
// since its time is the debounce's clock.
//
// A .pgraph the sync could not write in, a link out of the tree say, is
// refused first (stateDir): found at the write, it would cost every hook call
// a read of the log behind it and a load of the whole tree. One that is not
// there is made at the write, so a sync that fails leaves none.
func syncLocked(ctx context.Context, abs string, tree pgraph.Tree, debounce time.Duration, locked bool) (synced, error) {
	if sd, err := stateDir(abs, false); err == nil {
		sd.Close()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return synced{}, err
	}
	loads++
	mods, err := pgraph.ScanRoots(abs)
	if err != nil {
		return synced{}, err
	}
	dir := filepath.Join(abs, pgraph.StateDir)
	logPath := filepath.Join(dir, pgraph.LogFile)
	l, err := readLog(logPath, filepath.Join(pgraph.StateDir, pgraph.LogFile))
	if err != nil {
		return synced{}, err
	}
	s := synced{modules: len(mods), kept: writtenWithin(logPath, debounce) && l.HoldsDispatch(pgraph.Config{})}
	load := pgraph.Load
	if s.kept {
		load = pgraph.LoadScanRoot
	}
	start := time.Now()
	progs := make([]*pgraph.Program, 0, len(mods))
	for _, m := range mods {
		p, err := load(ctx, m, pgraph.Config{})
		if err != nil {
			rel, _ := filepath.Rel(abs, m)
			return synced{}, fmt.Errorf("module %s: %w", filepath.ToSlash(rel), err)
		}
		progs = append(progs, p)
	}
	s.load = time.Since(start)
	digests, err := pgraph.EncodeDigests(abs, progs)
	if err != nil {
		return synced{}, err
	}
	last := readWalk(dir)
	opt := pgraph.SyncOptions{Prev: reusable(dir, last, tree, digests), KeepDispatch: s.kept}
	if s.SyncReport, err = pgraph.SyncIncremental(l, progs, snapshot(abs, mods, progs), opt); err != nil {
		return synced{}, err
	}
	enc := l.Encode()
	if len(enc) > pgraph.MaxLogBytes {
		return synced{}, fmt.Errorf("the log would be %w; nothing was written", &overCapError{Size: int64(len(enc)), Max: pgraph.MaxLogBytes})
	}
	if n := l.Len(); n > pgraph.MaxLogRecords {
		return synced{}, fmt.Errorf("the log would hold %d records, over the cap of %d; nothing was written", n, pgraph.MaxLogRecords)
	}
	s.sizes = fileSizes{log: len(enc), digests: len(digests)}
	walk := vouched(tree.Digest())
	switch {
	case !tree.Covers(abs, progs):
		walk = unwalked(walk)
	case s.kept && !(last.synced && last.walk == walk):
		walk = chaBehind(walk)
	}
	symbols, err := pgraph.EncodeSymbols(abs, progs, digests)
	if err != nil {
		return synced{}, err
	}
	sd, err := stateDir(abs, true)
	if err != nil {
		return synced{}, err
	}
	defer sd.Close()
	if err := ignoreAll(sd); err != nil {
		return synced{}, err
	}
	if locked {
		removeCut(sd)
	}
	if !s.kept || s.Proven != (pgraph.Delta{}) {
		if err := writeAtomic(sd, pgraph.LogFile, enc); err != nil {
			return synced{}, err
		}
	}
	if err := writeAtomic(sd, pgraph.DigestsFile, digests); err != nil {
		return synced{}, err
	}
	if err := writeAtomic(sd, pgraph.SymbolsFile, symbols); err != nil {
		return synced{}, err
	}
	return s, writeAtomic(sd, walkFile, encodeWalk(walk, enc, digests, symbols))
}

// writtenWithin is whether the file at path was last written less than d ago.
// A time in the future, a clock set back since, is not.
func writtenWithin(path string, d time.Duration) bool {
	if d <= 0 {
		return false
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return false
	}
	age := time.Since(fi.ModTime())
	return age >= 0 && age < d
}

// reusable is the last sync's digests, where they can say which PROVEN facts
// of the log still hold (pgraph.ExtractCached), or nil, and then every
// package is extracted. last must vouch for the log and the digests as one
// sync's: a sync cut off between the two leaves a newer log beside older
// digests. And the tree it walked must be this one but for the Go files the
// two digests name (Tree.Before): a go.mod or go.sum changed since can change
// the facts of a package whose files did not. And it must have been this
// pgraph's, under this build configuration and toolchain (vouched): the facts
// another extractor version or another GOOS wrote are not the ones this sync
// would. A digests file that does not decode is nil too, since this sync
// replaces it.
func reusable(dir string, last lastWalk, tree pgraph.Tree, digests []byte) map[string]map[string]string {
	if !last.synced {
		return nil
	}
	b, err := readCapped(filepath.Join(dir, pgraph.DigestsFile), pgraph.MaxLogBytes)
	if err != nil {
		return nil
	}
	prev, err := pgraph.DecodeDigests(b)
	if err != nil {
		return nil
	}
	now, err := pgraph.DecodeDigests(digests)
	if err != nil {
		return nil
	}
	if was := vouched(tree.Before(now, prev)); last.walk != was && last.walk != chaBehind(was) {
		return nil
	}
	return prev
}

// stateDir is abs's .pgraph held as a root, made first when create is set
// and it is not there. Every write of a sync goes through it: an os.Root
// resolves each name under the directory it holds, a step at a time with
// O_NOFOLLOW, and follows a link only while it stays inside, so a .pgraph
// committed as a link out of the tree is refused, not written through, and
// no name is checked first and opened after. A link that stays inside abs
// is followed. Mkdir never follows its last name, so a link there is left
// for OpenRoot to refuse. WRITE-SAFE1 gives the root module's writes under
// a clone root the same form; a change to one is a change to both.
//
// OpenRoot opens whatever holds the name before it asks for a directory, and
// would wait for good on a named pipe, so what is no directory is refused by
// a stat first. The stat keeps no write in the tree: OpenRoot still does.
func stateDir(abs string, create bool) (*os.Root, error) {
	r, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if create {
		if err := r.Mkdir(pgraph.StateDir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	fi, err := r.Stat(pgraph.StateDir)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", pgraph.StateDir)
	}
	return r.OpenRoot(pgraph.StateDir)
}

// removeCut removes from sd the temp files of a sync cut off inside
// writeAtomic, which Claude Code does to a background hook still running
// when the session exits: regular files named ".<name>.tmp-*" for each file
// writeAtomic writes. The caller holds the root lock, so no live sync has
// one open; a caller that could take none (lockRoot's held) must not call
// this, or it removes the file another sync is between closing and renaming.
// A file it cannot remove stays for the next sync.
func removeCut(sd *os.Root) {
	d, err := sd.Open(".")
	if err != nil {
		return
	}
	ents, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return
	}
	for _, e := range ents {
		for _, name := range []string{pgraph.LogFile, pgraph.DigestsFile, pgraph.SymbolsFile, pgraph.LinksFile, walkFile} {
			if e.Type().IsRegular() && strings.HasPrefix(e.Name(), "."+name+".tmp-") {
				_ = sd.Remove(e.Name())
			}
		}
	}
}

// readLog is the log at path, named name in an error, or an empty one where
// there is none. A log that does not decode is an error and is left as it
// is: its history is the record of what was retracted, and a sync does not
// start one over silently.
func readLog(path, name string) (*pgraph.Log, error) {
	l, _, err := readLogBytes(path, name)
	if errors.Is(err, fs.ErrNotExist) {
		return &pgraph.Log{}, nil
	}
	return l, err
}

// readLogBytes is the log at path and the bytes it was decoded from; no log
// there is an error that matches fs.ErrNotExist. The log is read by
// readCapped, so a named pipe or a link at the name is refused and never
// opened (a pipe would hold the sync in its open, a link to a device could
// read without end), and a log over the cap is refused on its size before any
// read.
func readLogBytes(path, name string) (*pgraph.Log, []byte, error) {
	b, err := readCapped(path, pgraph.MaxLogBytes)
	var oc *overCapError
	switch {
	case errors.As(err, &oc):
		return nil, nil, fmt.Errorf("%s is %w", name, oc)
	case errors.Is(err, errNotRegular), errors.Is(err, errReplaced):
		return nil, nil, fmt.Errorf("%s is %w; move it aside to start a new log", name, errNotRegular)
	case err != nil:
		return nil, nil, err
	}
	l, err := pgraph.DecodeLog(b)
	if err != nil {
		return nil, nil, fmt.Errorf("%s does not decode (%w); move it aside to start a new log", name, err)
	}
	return l, b, nil
}

// snapshot is the commit field the facts of this sync carry: the working
// tree it read, which may be uncommitted, named by a digest of each module's
// place under root and its inputs (Program.Digest), rather than a git commit
// the tree may not be at.
func snapshot(root string, mods []string, progs []*pgraph.Program) string {
	h := sha256.New()
	for i, p := range progs {
		rel, _ := filepath.Rel(root, mods[i])
		io.WriteString(h, filepath.ToSlash(rel)+"\x00"+p.Digest()+"\n")
	}
	return "tree:" + hex.EncodeToString(h.Sum(nil))[:16]
}

// ignoreAll writes sd's .gitignore as "*" when there is none, so git leaves
// the directory out of a commit; one already there is the person's and is
// left alone.
func ignoreAll(sd *os.Root) error {
	f, err := sd.OpenFile(".gitignore", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString("*\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// writeAtomic replaces name in sd with b through a temporary file beside it
// and a rename, so a reader sees the old file or the new one, never a torn
// one. The rename replaces a link at name, never what it names.
func writeAtomic(sd *os.Root, name string, b []byte) error {
	return writeAtomicAt(sd, name, b, time.Time{})
}

// writeAtomicAt is writeAtomic, and where written is not the zero time the
// new file is given it as the time it was last written: a compaction's log
// holds the facts of the log it replaces, so it keeps that log's time, which
// is -cha-debounce's clock (writtenWithin). The time is set on the open
// file, as the mode is (setWritten), and a time that cannot be set leaves
// the file as new as its write and is no error: the log is whole either way.
func writeAtomicAt(sd *os.Root, name string, b []byte, written time.Time) error {
	f, tmp, err := createTemp(sd, name)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	// The mode is set on the open file, never by its name: a change by name
	// after the Close would change whatever file holds the name by then.
	// createTemp makes the file 0600; pgraph's files are read as 0644.
	if err == nil {
		err = f.Chmod(0o644)
	}
	if err == nil {
		err = f.Sync()
	}
	// After the last write and the Sync, so neither moves the time again.
	if err == nil && !written.IsZero() {
		_ = setWritten(f, written)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = renamed(runtime.GOOS, func() error { return sd.Rename(tmp, name) })
	}
	if err != nil {
		sd.Remove(tmp)
	}
	return err
}

// createTemp is os.CreateTemp in sd, which an os.Root does not offer: a new
// file ".<name>.tmp-" and a random number, made 0600 by an exclusive create
// and made again under another number if one holds that name. removeCut
// matches the same form.
func createTemp(sd *os.Root, name string) (*os.File, string, error) {
	for try := 0; ; try++ {
		tmp := "." + name + ".tmp-" + strconv.FormatUint(uint64(rand.Uint32()), 10)
		f, err := sd.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) && try < 10000 {
			continue
		}
		return f, tmp, err
	}
}
