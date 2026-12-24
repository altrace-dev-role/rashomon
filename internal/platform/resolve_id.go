package platform

import (
	"context"
	"path"
	"slices"
	"strings"
)

// The strict resolver (PF-PL8): one name to one declared symbol of the sync,
// or a refusal that says every symbol it may have meant. It reads the symbols
// file and not the log, so it answers what a name is and nothing of who calls
// it.

// NameRefused is Resolve's answer to a name that is not one symbol's:
// Candidates is the ids it may have meant, every one of them, sorted. With
// none, no symbol of the sync ends in the name.
type NameRefused struct {
	Name       string
	Candidates []string
}

// Error names every candidate. A list cut short would leave out the one the
// caller meant and read as if it were not there.
func (e *NameRefused) Error() string {
	if len(e.Candidates) == 0 {
		return "platform: no symbol is named " + e.Name
	}
	return "platform: " + e.Name + " is not the name of one symbol; it may be " + strings.Join(e.Candidates, ", ")
}

// Resolve is the one symbol of the sync under root that name names. A name is
// tried as four spellings, the narrowest first, and the first that any symbol
// has decides: the exact id (func:example.com/m/a.F), the package's path and
// the name in it (example.com/m/a.F), the path's last element and that (a.F),
// and the name in its package alone (F, or T.M for a method). Where two
// symbols have it, or none has any, it is a *NameRefused. A method named
// without its type (M) names nothing, and is refused with each it may be.
//
// The digests and the symbols are read only as the files the walk file names,
// so the answer is one sync's: ErrNotSynced where there is no walk file, or
// one from before the symbols file, and ErrUnvouched where a file is not the
// one it names. The place is where the sync read the symbol: the file may have
// changed since. The read runs in a worker, and ctx's error is returned as
// soon as ctx is done.
func Resolve(ctx context.Context, root, name string) (Place, error) {
	if root == "" {
		return Place{}, ErrNotSynced
	}
	if err := ctx.Err(); err != nil {
		return Place{}, err
	}
	v, err := readVouch(root)
	if err != nil {
		return Place{}, err
	}
	if !v.on || v.symbols == "" {
		return Place{}, ErrNotSynced
	}
	places, err := inWorker(ctx, func() ([]Place, error) {
		dg, err := readDigests(digestsPath(root))
		if err != nil {
			return nil, err
		}
		if dg.sum != v.digests {
			return nil, errNotVouched
		}
		return readSymbols(symbolsPath(root), v.symbols, dg.sum)
	})
	if err != nil {
		return Place{}, err
	}
	return resolveIn(places, name)
}

// spellings is how many ways of writing a symbol's name Resolve takes.
const spellings = 4

// spelled is p's names, the narrowest first: its id, then, for an id that is
// its package's, the three that end in its spelling after the package.
func spelled(p Place) [spellings]string {
	out := [spellings]string{p.ID}
	_, rest, _ := strings.Cut(p.ID, ":")
	if q, ok := strings.CutPrefix(rest, p.Pkg+"."); ok && q != "" {
		out[1], out[2], out[3] = rest, path.Base(p.Pkg)+"."+q, q
	}
	return out
}

// resolveIn is Resolve over places.
func resolveIn(places []Place, name string) (Place, error) {
	var hits [spellings][]Place
	var near []string
	last := name[strings.LastIndexByte(name, '.')+1:]
	for _, p := range places {
		names := spelled(p)
		for i, s := range names {
			if s != "" && s == name {
				hits[i] = append(hits[i], p)
			}
		}
		if q := names[spellings-1]; last != "" && q != "" && q[strings.LastIndexByte(q, '.')+1:] == last {
			near = append(near, p.ID)
		}
	}
	for _, found := range hits {
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			near = nil
			for _, p := range found {
				near = append(near, p.ID)
			}
			break
		}
	}
	slices.Sort(near)
	return Place{}, &NameRefused{Name: name, Candidates: near}
}
