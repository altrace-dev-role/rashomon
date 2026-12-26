package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/altrace-ai/rashomon/internal/graph/index"
	"github.com/altrace-ai/rashomon/internal/rootio"
)

// graphWorkspaceUsage is the usage screen's graph workspace entry.
const graphWorkspaceUsage = `  rashomon graph workspace [--write] [DIR]
                               list the git repositories beside DIR (default
                               the working directory) and the routes, tables,
                               events and packages they share, read from each
                               one's index and manifests; writes nothing.
                               --write (or: graph workspace init) writes
                               DIR/.rashomon/workspace.json, which the next
                               rashomon graph index joins them under, and
                               never replaces one already there

`

// workspaceAsk is what `graph workspace` was asked for.
type workspaceAsk struct {
	write bool
	dir   string
}

func workspaceFlags(args []string) (workspaceAsk, error) {
	a := workspaceAsk{}
	if len(args) > 0 && args[0] == "init" {
		a.write, args = true, args[1:]
	}
	for _, arg := range args {
		switch {
		case arg == "--write":
			a.write = true
		case strings.HasPrefix(arg, "-"):
			return a, fmt.Errorf("unknown argument %q", arg)
		case a.dir != "":
			return a, errors.New("graph workspace takes at most one DIR")
		default:
			a.dir = arg
		}
	}
	if a.dir == "" {
		a.dir = "."
	}
	return a, nil
}

// graphWorkspace shows the workspace index.DiscoverWorkspace finds, and
// writes it only when asked. A workspace already declared for the directory,
// in it or above it, is named and left alone: a second one closer in would
// take its place without a word.
func graphWorkspace(args []string, stdout io.Writer) error {
	ask, err := workspaceFlags(args)
	if err != nil {
		return err
	}
	root, err := filepath.Abs(ask.dir)
	if err != nil {
		return err
	}
	_, declared, err := index.ReadWorkspace(root)
	if err != nil {
		return err
	}
	at := shown(filepath.Join(declared, filepath.FromSlash(index.WorkspaceFile)))
	if ask.write && declared != "" {
		return fmt.Errorf("%s is there already, and a workspace is yours to edit; nothing was written", at)
	}
	d, err := index.DiscoverWorkspace(root)
	if err != nil {
		return err
	}
	workspaceLines(d, stdout)
	switch {
	case len(d.Repos) < 2:
		fmt.Fprintln(stdout, "nothing to join; nothing was written")
		return nil
	case declared != "":
		fmt.Fprintf(stdout, "nothing was written: %s declares this workspace already\n", at)
		return nil
	case !ask.write:
		fmt.Fprintf(stdout, "nothing was written; `rashomon graph workspace --write` writes %s\n", index.WorkspaceFile)
		return nil
	}
	err = index.WriteWorkspace(root, d.Workspace)
	var left *rootio.LeftError
	if errors.As(err, &left) {
		fmt.Fprintf(stdout, "warning: %s was left beside the workspace; remove it\n", shown(filepath.ToSlash(left.Temp)))
	} else if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %s: %s, %s; its scopes were read from names, so review it, then run `rashomon graph index` in each repository, this one last\n",
		index.WorkspaceFile, repositories(len(d.Repos)), counted(len(d.Workspace.ServiceMap), "scope"))
	return nil
}

// sharedWords is how each kind of shared name is said: what its provider
// does with it, and its user.
func sharedWords(kind string) (provides, uses string) {
	switch kind {
	case index.SharedRoute:
		return "served by", "called by"
	case index.SharedTable:
		return "written by", "read by"
	case index.SharedEvent:
		return "published by", "subscribed to by"
	}
	return "from", "needed by"
}

// maxSharedShown is how many shared names of one kind are printed; past it
// one line counts the rest.
const maxSharedShown = 20

func workspaceLines(d index.Discovery, stdout io.Writer) {
	unread := 0
	for _, r := range d.Repos {
		how := "indexed"
		if !r.Indexed {
			how = "no index"
			unread++
		}
		fmt.Fprintf(stdout, "repository %s (%s): %s\n", shown(r.Name), shown(r.Path), how)
	}
	for _, l := range d.Left {
		fmt.Fprintf(stdout, "left out %s: %s\n", shown(l.Path), shown(l.Why))
	}
	seen := map[string]int{}
	for _, s := range d.Shared {
		if seen[s.Kind]++; seen[s.Kind] > maxSharedShown {
			continue
		}
		scope := s.Scope
		if scope == "" {
			scope = "not joined: " + s.Why
		}
		provides, uses := sharedWords(s.Kind)
		line := fmt.Sprintf("%s %s: %s %s", s.Kind, s.Name, provides, strings.Join(s.Providers, ", "))
		if len(s.Users) > 0 {
			line += ", " + uses + " " + strings.Join(s.Users, ", ")
		}
		fmt.Fprintf(stdout, "%s (%s)\n", shown(line), shown(scope))
	}
	for _, kind := range []string{index.SharedRoute, index.SharedTable, index.SharedEvent, index.SharedPackage} {
		if n := seen[kind] - maxSharedShown; n > 0 {
			fmt.Fprintf(stdout, "and %s more\n", counted(n, "shared "+kind))
		}
	}
	if len(d.Shared) == 0 && len(d.Repos) > 1 {
		fmt.Fprintln(stdout, "shared: none found")
	}
	if unread > 0 && len(d.Repos) > 1 {
		fmt.Fprintf(stdout, "%s with no index: run `rashomon graph index` there to find the routes, tables and events it shares\n", repositories(unread))
	}
}

// repositories is n repositories as a person counts them.
func repositories(n int) string {
	if n == 1 {
		return "1 repository"
	}
	return fmt.Sprintf("%d repositories", n)
}
