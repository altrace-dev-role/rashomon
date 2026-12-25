package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// linkTimeout bounds a link's two loads: a sync's minute for each.
const linkTimeout = 2 * defaultTimeout

// runLink is `pgraph link` (PF-PL10): the functions and methods of the Go
// tree at <old-dir> that go by another id in the one at <new-dir>
// (pgraph.Link), added to the links under -out-root, <new-dir> unless given.
// The two are directories, each a checkout the caller made: a link runs no git
// and uses no network. -from and -to are what the caller names them, a commit
// say; a tree not named goes by the digest a sync names it by (snapshot).
//
// The status is 0 on links written, 1 on a link that failed and wrote
// nothing, 2 on a usage error.
func runLink(args []string, stdout, stderr io.Writer) int {
	fl := newFlags("pgraph link", stderr)
	timeout := fl.Duration("timeout", linkTimeout, "the most the loads of the two trees may take")
	from := fl.String("from", "", "the `revision` <old-dir> is at (default a digest of the tree)")
	to := fl.String("to", "", "the `revision` <new-dir> is at (default a digest of the tree)")
	out := fl.String("out-root", "", "keep the links under `dir`/"+pgraph.StateDir+" (default <new-dir>)")
	if err := fl.Parse(args); err != nil || fl.NArg() != 2 || *timeout <= 0 {
		return usageEnd(fl, err, false, stdout, stderr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	if *out == "" {
		*out = fl.Arg(1)
	}
	given := []string{fl.Arg(0), fl.Arg(1), *out}
	roots := make([]string, len(given))
	var err error
	for i, name := range []string{"the old tree", "the new tree", "the output root"} {
		if roots[i], err = filepath.Abs(given[i]); err == nil {
			roots[i], err = filepath.EvalSymlinks(roots[i])
		}
		if err != nil {
			fmt.Fprint(stderr, fitted(name+": "+pathless(err).Error()))
			return 1
		}
	}
	found, held, err := linkTrees(ctx, roots[0], roots[1], roots[2], *from, *to)
	if err == nil {
		fmt.Fprintf(stdout, "pgraph: linked %s\npgraph: %s holds %s\n", count(found, "renamed symbol"),
			filepath.Join(pgraph.StateDir, pgraph.LinksFile), count(held, "link"))
		return 0
	}
	if isColdModCache(err) {
		fmt.Fprint(stderr, fitted("the Go module cache does not hold every module these trees require, "+
			"and a link never uses the network, so nothing was written. Run go mod download in each tree, then link again."))
		return 1
	}
	msg := err.Error()
	for i := range roots {
		msg = sanitize(msg, given[i], roots[i])
	}
	fmt.Fprint(stderr, fitted(msg))
	return 1
}

// linkTrees links the tree at from to the one at to and merges the result
// into outRoot's links file. found is how many symbols changed id, and held
// how many links the file has after. The lock is taken after the loads, which
// read nothing under outRoot's .pgraph, so a sync of it waits for the merge
// alone.
func linkTrees(ctx context.Context, from, to, outRoot, fromRev, toRev string) (found, held int, err error) {
	oldProgs, oldSnap, err := loadTree(ctx, from)
	if err != nil {
		return 0, 0, fmt.Errorf("the old tree: %w", err)
	}
	curProgs, curSnap, err := loadTree(ctx, to)
	if err != nil {
		return 0, 0, fmt.Errorf("the new tree: %w", err)
	}
	if fromRev == "" {
		fromRev = oldSnap
	}
	if toRev == "" {
		toRev = curSnap
	}
	pairs, err := pgraph.LinkPrograms(oldProgs, curProgs)
	if err != nil {
		return 0, 0, err
	}
	var links []pgraph.SymbolLink
	for _, p := range pairs {
		if p.From != p.To { // a symbol that kept its id needs no link
			links = append(links, pgraph.SymbolLink{FromCommit: fromRev, ToCommit: toRev, FromID: p.From, ToID: p.To})
		}
	}
	held, err = mergeLinks(ctx, outRoot, links)
	return len(links), held, err
}

// loadTree is every module at or under root, loaded without dependency
// bodies, which Fingerprints does not read, and the tree's snapshot name.
func loadTree(ctx context.Context, root string) ([]*pgraph.Program, string, error) {
	mods, err := pgraph.ScanRoots(root)
	if err != nil {
		return nil, "", err
	}
	progs := make([]*pgraph.Program, 0, len(mods))
	for _, m := range mods {
		p, err := pgraph.LoadScanRoot(ctx, m, pgraph.Config{})
		if err != nil {
			rel, _ := filepath.Rel(root, m)
			return nil, "", fmt.Errorf("module %s: %w", filepath.ToSlash(rel), err)
		}
		progs = append(progs, p)
	}
	return progs, snapshot(root, mods, progs), nil
}

// mergeLinks adds links to those root's links file holds, under root's lock,
// and is how many it holds then. Where root has no lock to give, the file is
// read again just before it is replaced, and one another link wrote since is
// refused and left as it is (unchanged), as a compaction leaves a log.
func mergeLinks(ctx context.Context, root string, links []pgraph.SymbolLink) (int, error) {
	unlock, locked, err := lockRoot(ctx, root)
	if err != nil {
		return 0, err
	}
	defer unlock()
	prior, was, err := readLinks(root)
	if err != nil {
		return 0, err
	}
	enc, err := pgraph.EncodeLinks(append(links, prior...))
	if err != nil {
		return 0, err
	}
	all, err := pgraph.DecodeLinks(enc)
	if err != nil {
		return 0, err
	}
	sd, err := stateDir(root, true)
	if err != nil {
		return 0, err
	}
	defer sd.Close()
	if err := ignoreAll(sd); err != nil {
		return 0, err
	}
	if locked {
		removeCut(sd)
	} else if err := unchanged(filepath.Join(root, pgraph.StateDir, pgraph.LinksFile), pgraph.MaxLinksBytes, was); err != nil {
		return 0, err
	}
	return len(all), writeAtomic(sd, pgraph.LinksFile, enc)
}

// readLinks is the links root holds and the bytes they were read from, nil
// for both where there is no file. One that does not decode is an error and
// is left as it is, as readLog leaves a log: the trees its links were read
// from may be gone.
func readLinks(root string) ([]pgraph.SymbolLink, []byte, error) {
	name := filepath.Join(pgraph.StateDir, pgraph.LinksFile)
	b, err := readCapped(filepath.Join(root, name), pgraph.MaxLinksBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", name, pathless(err))
	}
	links, err := pgraph.DecodeLinks(b)
	if err != nil {
		return nil, nil, fmt.Errorf("%s does not decode (%w); move it aside to start a new one", name, err)
	}
	return links, b, nil
}
