package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// The walk file: pgraph's own, beside the log, the digests and the symbols,
// which this command reads to skip an unchanged tree and the rashomon
// platform reader reads to take the three files as one sync's. Its lines are
// walkHeader, "walk\t" and what vouches for the tree (vouched: its WalkDigest
// with the build configuration, the extractors' versions and the toolchain),
// then either "log\t", "digests\t" and "symbols\t" with the SHA-256 of each
// file as the sync wrote it, or "refused" for a tree a hook's sync refused.
const (
	walkFile   = "pgraph.walk"
	walkHeader = "pgraph-walk v0"
	// maxWalkBytes is the most of a walk file that is read: its five lines
	// are under four hundred bytes.
	maxWalkBytes = 4096
)

// maxPayload is the most of a hook's payload that is read: a Stop's carries
// the reply it follows.
const maxPayload = 8 << 20

// The two files under rashomon's store root the hook asks before it writes:
// the consent on file, and the mark `rashomon pause` leaves. Their names are
// store.FileConsent and store.FileRecordingPaused, spelled again here since
// pgraph imports nothing of rashomon's.
const (
	consentFile = "consent.json"
	pauseFile   = "pause"
)

// hookAllowed is whether the person has agreed to rashomon here and has not
// paused it: consent.json is in the store and the pause mark is not, as
// `rashomon graph sync -hook` asks before it writes the other graph. A mark
// that cannot be looked for reads as there. With the plugin, consent.json is
// written by the recorder's own first hook call, so an install syncs from
// its first reply on with nothing for the person to do. A person's own
// pgraph sync asks neither: the command is the consent.
func hookAllowed() bool {
	root := storeRoot()
	if root == "" {
		return false
	}
	if _, err := os.Lstat(filepath.Join(root, pauseFile)); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	_, err := os.Lstat(filepath.Join(root, consentFile))
	return err == nil
}

// storeRoot is rashomon's store root (store.DefaultRoot's rule), "" where
// there is no home directory to find it under.
func storeRoot() string {
	if v := os.Getenv("RASHOMON_HOME"); v != "" {
		return v
	}
	if v := os.Getenv("XDG_STATE_HOME"); v != "" {
		return filepath.Join(v, "rashomon")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "state", "rashomon")
}

// hookCall is whether args ask for the hook, read before they are parsed:
// arguments that do not parse must not end a hook with a usage error's 2. The
// flag is read in each form the flag package takes it in: -hook and --hook,
// bare or with a value. -hook=false is no hook, as the parse will find; a
// value that is no boolean is a hook whose arguments do not parse.
func hookCall(args []string) bool {
	for _, a := range args {
		name, value, valued := strings.Cut(a, "=")
		if name != "-hook" && name != "--hook" {
			continue
		}
		if !valued {
			return true
		}
		if on, err := strconv.ParseBool(value); err != nil || on {
			return true
		}
	}
	return false
}

// hookEnd ends a hook, deferred: whatever happened, a panic included, its
// status is 0. Claude Code reads 2 from a Stop hook as an order to keep the
// agent working, and 2 is what a Go program that panics exits with. It holds
// for a panic of this goroutine; a stack overflow and an out-of-memory end
// the program past any recover, so what a repository can make deep or large
// is bounded where it is read.
func hookEnd(code *int, stderr io.Writer) {
	if recover() != nil {
		fmt.Fprintln(stderr, "pgraph: not synced (internal error); run pgraph sync <root> for the detail")
	}
	*code = 0
}

// hookStart is where the hook looks for the project: the cwd of the call in
// Claude Code's payload on in, where rashomon's recorder keys the session's
// project from (baseline.KeyOf), else CLAUDE_PROJECT_DIR, else the working
// directory. At most maxPayload of the payload is read, and a terminal is not
// read at all, so a person who types the command is not left waiting.
func hookStart(in io.Reader) string {
	if f, ok := in.(*os.File); ok {
		if fi, err := f.Stat(); err != nil || fi.Mode()&os.ModeCharDevice != 0 {
			in = nil
		}
	}
	if in != nil {
		var p struct {
			CWD string `json:"cwd"`
		}
		b, _ := io.ReadAll(io.LimitReader(in, maxPayload))
		if json.Unmarshal(b, &p) == nil && p.CWD != "" {
			return p.CWD
		}
	}
	if d := os.Getenv("CLAUDE_PROJECT_DIR"); d != "" {
		return d
	}
	return "."
}

// hookSync is a sync as a Claude Code hook runs it, from start. The project
// is the nearest directory at or above start holding .git; without one, or
// without a go.mod at its root, there is nothing to do, so a project that is
// not a Go module costs the hook a walk up and a stat. Under the root's lock
// the tree is walked, and a tree the walk file was written from is not
// loaded again, whether its sync was written or refused: a README edit costs
// a walk, and code that does not compile costs one load, not one per call
// until it does. A refusal is remembered only where .pgraph already is, so a
// project whose first sync fails is left with nothing written, and only for
// a sync the tree itself refused (treeRefused). Any other failure says
// something of the machine and nothing of the tree: a sync that ran out of
// time, no go command on PATH, a module cache that holds too little, a file
// that could not be written. Remembered, it would keep every hook off the
// tree until a Go file changed, long after the machine was put right; so the
// next call loads the tree again. A tree whose last sync kept the dispatch
// facts (chaBehind) is synced again once the log is debounce old, and not
// before. A tree that reads files the walk does not count, a module in ../lib
// say, is loaded on every call, since nothing the walk sees moves when they
// do: its sync is written under a line no walk equals (unwalked), and its
// refusal is not remembered. synced is zero where nothing was loaded.
func hookSync(ctx context.Context, start string, debounce time.Duration) (synced, error) {
	root, ok, err := projectRoot(start)
	if err != nil || !ok {
		return synced{}, err
	}
	if fi, err := os.Lstat(filepath.Join(root, "go.mod")); err != nil || !fi.Mode().IsRegular() {
		return synced{}, nil
	}
	unlock, locked, err := lockRoot(ctx, root)
	if err != nil {
		return synced{}, err
	}
	defer unlock()
	tree, err := pgraph.WalkTree(ctx, root)
	if err != nil {
		return synced{}, err
	}
	walk := vouched(tree.Digest())
	dir := filepath.Join(root, pgraph.StateDir)
	last := readWalk(dir)
	if (last.synced || last.refused) && last.walk == walk {
		return synced{}, nil
	}
	if last.synced && last.walk == chaBehind(walk) && writtenWithin(filepath.Join(dir, pgraph.LogFile), debounce) {
		return synced{}, nil
	}
	s, err := syncLocked(ctx, root, tree, debounce, locked)
	if treeRefused(ctx, err) && tree.CoversRefusal(root, err) {
		// The directory itself, or a link to one inside the root, which a
		// sync writes through too.
		if sd, serr := stateDir(root, false); serr == nil {
			_ = writeAtomic(sd, walkFile, encodeWalk(walk, nil, nil, nil))
			sd.Close()
		}
	}
	return s, err
}

// treeRefused is whether err is a sync that the tree refused, and so one the
// same tree will refuse again: a *pgraph.LoadError, which is code that does
// not type-check or does not resolve, or a package path two modules hold. A
// cold module cache is a LoadError too and is not the tree's: go mod download
// ends it with no file of the tree changed. Nor is a load cut off by its
// deadline, whatever it failed with.
func treeRefused(ctx context.Context, err error) bool {
	var le *pgraph.LoadError
	return errors.As(err, &le) && !timedOut(ctx, err) && !isColdModCache(err)
}

// timedOut is whether err is a sync that ended because its time did, the
// class hookLine calls "timed out": the deadline's own error, or any error
// once ctx is done, since a load cut off by the deadline may fail in words
// of its own (a killed go command's).
func timedOut(ctx context.Context, err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil
}

// hookLine is the one stderr line of a hook sync that failed: fixed words
// and one class of six, never a path and never the error's own text, since
// the line lands in a session a person may share. The CLI form, pgraph sync
// <root>, prints the detail. The longest line is 78 bytes. The locked class
// keeps the words "another sync", which TestPW1b pins on the hook's line.
func hookLine(ctx context.Context, err error) string {
	class := "sync failed"
	switch {
	case errors.Is(err, errLocked):
		class = "another sync runs"
	case timedOut(ctx, err):
		class = "timed out"
	case errors.Is(err, errNotRegular):
		class = "not a regular file"
	case errors.Is(err, errOverCap):
		class = "over the size cap"
	case isColdModCache(err):
		class = "module cache empty"
	}
	return "pgraph: not synced (" + class + "); run pgraph sync <root> for the detail"
}

// maxGitFileBytes is the most of a .git file that is read
// (baseline.MaxGitFileBytes).
const maxGitFileBytes = 1 << 20

// gitEntry is whether p, a directory's .git, marks a repository's root as
// rashomon's baseline.KeyOf reads one (baseline's gitEntry; a change to one is
// a change to both): a directory, or a regular file that says "gitdir: " and
// where, a link to either included. An empty file, one with other words and
// one that cannot be read mark nothing. Were `touch sub/.git` taken for a
// root, the hook would write its graph in sub, and the Stop, which reads the
// outer repository's, would never find it.
func gitEntry(p string) bool {
	entry, err := filepath.EvalSymlinks(p)
	if err != nil {
		return false
	}
	if fi, err := os.Lstat(entry); err != nil || fi.IsDir() {
		return err == nil
	}
	b, err := readCapped(entry, maxGitFileBytes)
	if err != nil {
		return false
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
	return ok && strings.TrimSpace(rest) != ""
}

// projectRoot is the nearest directory at or above start whose .git marks a
// repository (gitEntry), start made absolute with its symlinks resolved:
// rashomon's baseline.KeyOf rule, spelled again here since pgraph imports
// nothing of rashomon's. ok is false when no ancestor holds one.
func projectRoot(start string) (root string, ok bool, err error) {
	dir, err := filepath.Abs(start)
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return "", false, err
	}
	for {
		if gitEntry(filepath.Join(dir, ".git")) {
			return dir, true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false, nil
		}
		dir = parent
	}
}

// vouched is what stands on the walk line for a tree that walked to walk: a
// digest of the walk with everything else that decides what a sync of that
// tree writes and that no file of the tree holds. That is the build
// configuration the facts are read under, the versions of the two extractors,
// and the Go release this binary was built with, whose type checker it
// links. A walk file another of them wrote then vouches for nothing here: an
// upgraded pgraph, or the same checkout seen from a container of another
// GOOS, loads the tree again and reuses no fact (reusable), where the tree's
// digest alone would have let it skip. The file keeps its v0 form: a reader
// takes the line as a name for the sync and never as a digest to compute
// (internal/platform walk.go).
func vouched(walk string) string {
	parts := []string{"vouched v1", walk, pgraph.Config{}.String(), pgraph.ExtractorVersion, pgraph.CHAVersion, runtime.Version()}
	return sum([]byte(strings.Join(parts, "\x00")))
}

// encodeWalk is the walk file for a tree that walked to walk: the sync that
// wrote log and digests, or a refused one where both are nil.
func encodeWalk(walk string, log, digests, symbols []byte) []byte {
	head := walkHeader + "\nwalk\t" + walk + "\n"
	if log == nil && digests == nil {
		return []byte(head + "refused\n")
	}
	return []byte(head + "log\t" + sum(log) + "\ndigests\t" + sum(digests) + "\nsymbols\t" + sum(symbols) + "\n")
}

// chaBehind is what stands on the walk line for a tree that walked to walk
// where the sync kept the dispatch facts of an earlier tree: a digest of its
// own, so that the file keeps its v0 form, its log, digests and symbols are
// still vouched for as one sync's, and no walk of a tree ever equals it.
func chaBehind(walk string) string { return sum([]byte("cha-behind\x00" + walk)) }

// unwalked is what stands on the walk line for a tree that walked to walk and
// whose load read files the walk does not count (pgraph.Tree.Covers): a digest
// of its own, as chaBehind is and for the same reasons. No sync reuses a fact
// written under it either (reusable): a go.mod outside the walk may have moved
// a dependency since, and nothing here would show it.
func unwalked(walk string) string { return sum([]byte("unwalked\x00" + walk)) }

// lastWalk is what a walk file says of the last sync: the digest on its walk
// line, and whether that sync was refused or was written and its log,
// digests and symbols still hold the bytes it wrote. Neither is set for
// anything else (no walk file, another header, a log moved aside or rewritten
// since), and the sync that follows rewrites them all.
type lastWalk struct {
	walk, log       string
	synced, refused bool
}

// readWalk is dir's walk file.
func readWalk(dir string) lastWalk {
	b, err := readCapped(filepath.Join(dir, walkFile), maxWalkBytes)
	if err != nil {
		return lastWalk{}
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) < 3 || lines[0] != walkHeader {
		return lastWalk{}
	}
	walk, ok := strings.CutPrefix(lines[1], "walk\t")
	if !ok {
		return lastWalk{}
	}
	if len(lines) == 3 {
		return lastWalk{walk: walk, refused: lines[2] == "refused"}
	}
	if len(lines) != 5 {
		return lastWalk{}
	}
	var logSum string
	for i, f := range [...]string{"log\t" + pgraph.LogFile, "digests\t" + pgraph.DigestsFile, "symbols\t" + pgraph.SymbolsFile} {
		key, name, _ := strings.Cut(f, "\t")
		b, err := readCapped(filepath.Join(dir, name), pgraph.MaxLogBytes)
		h := sum(b)
		if err != nil || lines[2+i] != key+"\t"+h {
			return lastWalk{}
		}
		if i == 0 {
			logSum = h
		}
	}
	return lastWalk{walk: walk, log: logSum, synced: true}
}

// compactedWalk is what a compaction makes of the walk file text, written
// beside a log whose SHA-256 was from, now that the log's is to. A file that
// vouched for that log has its log line rewritten and every other line kept
// as it is: the five lines a sync writes today, and the four of a pgraph
// from before the symbols sidecar, which the platform reader still takes
// (internal/platform walk.go) and readWalk does not. The digests and the
// symbols are the files they were, so the lines that name them say no more
// than before. A refusal is removed (remove): it was of a sync over the log
// as it was, a log one sync short of its cap among them, and kept it would
// hold every hook off this tree until an edit. Anything else is left alone
// (nil, false): a walk file that vouched for another log vouches for neither
// now, as before.
func compactedWalk(text []byte, from, to string) (next []byte, remove bool) {
	lines := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	if len(lines) < 3 || lines[0] != walkHeader || !strings.HasPrefix(lines[1], "walk\t") {
		return nil, false
	}
	if len(lines) == 3 {
		return nil, lines[2] == "refused"
	}
	if len(lines) > 5 || lines[2] != "log\t"+from {
		return nil, false
	}
	lines[2] = "log\t" + to
	return []byte(strings.Join(lines, "\n") + "\n"), false
}

// sum is the hex SHA-256 of b.
func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
