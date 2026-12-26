package main

import (
	"fmt"
	"io"
	"os"

	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/graph/index"
	"github.com/altrace-ai/rashomon/internal/safe"
)

// The first index of a repository. An install answers a prompt from the index,
// so with none its first turns are told nothing of what an edit reaches. watch
// therefore ends by naming the command that builds one, and with --index runs
// it. Only --index writes in the person's repository.

// The two flags: watch's, and graph index's.
const (
	flagIndex  = "--index"
	flagSource = "--source"
)

// takeFlag is args without flag, and whether it was there.
func takeFlag(args []string, flag string) (rest []string, on bool) {
	for _, a := range args {
		if a != flag {
			rest = append(rest, a)
		}
	}
	return rest, len(rest) < len(args)
}

// cmdWatchAgents is `rashomon watch [--agent NAME] [--index]`: the install,
// then the first index of the repository it was typed in, or the line that
// names how to build it (firstIndex). Neither follows an install that failed,
// was declined, or was only shown.
func cmdWatchAgents(args []string, stdout io.Writer) error {
	args, now := takeFlag(args, flagIndex)
	installed, err := watchAgents(args, stdout)
	if err != nil || !installed {
		return err
	}
	if cwd, err := os.Getwd(); err == nil {
		firstIndex(cwd, now, stdout)
	}
	return nil
}

// watching reports whether Claude Code's entries and the consent for them are
// in place after a cmdWatch of args that returned no error: it returns none for
// a screen shown and an answer of no as well, and says which only on the screen.
func watching(args []string) bool {
	if _, show, full, err := consentFlags(args); err != nil || show || full {
		return false
	}
	p, err := planWatch()
	return err == nil && !p.changes && p.covered
}

// firstIndex is watch's last step for the repository at or above cwd. With now
// it builds the index from the source (graph index --source), so a Go module
// needs no pgraph first; without, it writes nothing and prints one line where
// there is something to index and no index. What goes wrong is a line: the
// install before it stands.
func firstIndex(cwd string, now bool, stdout io.Writer) {
	root, ok := gitRootOf(cwd)
	at := graph.FindIndex(cwd)
	switch {
	case !now && (!ok || at != ""):
	case !now:
		if hint := indexHint(root, cwd); hint != "" {
			fmt.Fprintln(stdout, "rashomon: "+hint)
		}
	case at != "":
		fmt.Fprintf(stdout, "rashomon: %s is indexed already; rashomon graph index writes it again\n", shown(at))
	case !ok:
		fmt.Fprintf(stdout, "rashomon: %s indexed nothing: %s is in no git repository\n", flagIndex, shown(cwd))
	default:
		if err := safe.Guard(func() error { return graphIndex([]string{flagSource, root}, stdout) }); err != nil {
			fmt.Fprintf(stdout, "rashomon: %s indexed nothing, and the install stands: %v\n", flagIndex, err)
		}
	}
}

// indexHint is the command that indexes root as typed in cwd, or "" where root
// holds no project the index reads. A Go module no pgraph has synced has two:
// from the source now, or its calls type-checked, which takes a sync first.
func indexHint(root, cwd string) string {
	units, err := index.DiscoverUnits(root)
	if err != nil || len(units) == 0 {
		return ""
	}
	dir, synced := "", "."
	if !sameDir(root, cwd) {
		synced = pathWord(root)
		dir = " " + synced
	}
	if !index.WantsTool(root, units) {
		return "index this repo for Turn-1 blast-radius steering: rashomon graph index" + dir
	}
	return "index this Go repo now: rashomon graph index --source" + dir +
		"  (or full SSA: pgraph sync " + synced + " && rashomon graph index" + dir + ")"
}

// indexArgs is the graph index that writes the index at root again, by the
// reader h says wrote it: one read from Go's source is read from it again, or
// the first new commit would ask for a sync and leave the index where it was.
func indexArgs(root string, h graph.Header) []string {
	if index.FromSource(h) {
		return []string{flagSource, root}
	}
	return []string{root}
}

// sourceNote is what graph index says after an index whose Go calls are the
// source's: what they are not, and the way to better ones. dir is as typed.
func sourceNote(stdout io.Writer, h graph.Header, dir string) error {
	if !index.FromSource(h) {
		return nil
	}
	synced, again := pathWord(dir), " "+pathWord(dir)
	if dir == "." {
		again = ""
	}
	_, err := fmt.Fprintf(stdout, "Go was read from its source, so no call is proven; for full SSA: pgraph sync %s && rashomon graph index%s\n", synced, again)
	return err
}
