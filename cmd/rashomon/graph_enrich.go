package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/enrich"
	"github.com/altrace-dev-role/rashomon/internal/graph/lexicon"
)

// enrichAsk is what `graph enrich` was asked for.
type enrichAsk struct {
	request, answer string
	opt             enrich.Options
	dirs            []string
}

func enrichFlags(args []string) (enrichAsk, error) {
	var a enrichAsk
	for i := 0; i < len(args); i++ {
		value := ""
		if i+1 < len(args) {
			value = args[i+1]
		}
		switch arg := args[i]; {
		case arg == "--knowledge":
			a.opt.Knowledge = true
		case arg == "--request" && value != "":
			a.request = value
			i++
		case arg == "--answer" && value != "":
			a.answer = value
			i++
		case arg == "--request" || arg == "--answer":
			return a, fmt.Errorf("%s needs a value: a file", arg)
		case arg == "--items":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return a, errors.New("--items needs a number of items, 1 or more")
			}
			a.opt.Most = n
			i++
		case strings.HasPrefix(arg, "-"):
			return a, fmt.Errorf("unknown argument %q", arg)
		default:
			a.dirs = append(a.dirs, arg)
		}
	}
	switch {
	case a.request == "":
		return a, errors.New("graph enrich needs --request FILE")
	case a.answer != "" && a.opt != (enrich.Options{}):
		return a, errors.New("--knowledge and --items are for writing a request, not for reading its answer")
	}
	return a, nil
}

// graphEnrich is `rashomon graph enrich`: the two ends of asking a model for
// a lexicon, both of them files. The person carries the request to a model
// and the answer back; this program opens no connection (AD16).
func graphEnrich(args []string, stdout io.Writer) error {
	a, err := enrichFlags(args)
	if err != nil {
		return err
	}
	dir, err := oneDir("graph enrich", a.dirs)
	if err != nil {
		return err
	}
	// The brief reads the lexicon beside a saved index, and a row stands only
	// while an item reads there as it was sent, so both ends read that index.
	root := graph.FindIndex(dir)
	if root == "" {
		return graph.ErrNoGraph
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		return err
	}
	rev := graph.RevCommit(h.Rev.Commit)
	if a.answer == "" {
		return writeRequest(a, s, rev, stdout)
	}
	return readAnswer(a, root, s, rev, stdout)
}

// writeRequest writes a new file and never over one: a request an answer is
// on its way to is what that answer is checked against.
func writeRequest(a enrichAsk, s *graph.Store, rev graph.Rev, stdout io.Writer) (err error) {
	r := enrich.NewRequest(s, rev, a.opt)
	if len(r.Items) == 0 {
		return errors.New("the index holds no symbol or file to ask about; nothing was written")
	}
	f, err := os.OpenFile(a.request, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(r.Write(f), f.Close()); err != nil {
		return errors.Join(err, os.Remove(a.request))
	}
	held := "symbol names, signatures, comments and file paths"
	if a.opt.Knowledge {
		held += ", and the text of its decisions and lessons"
	}
	fmt.Fprintf(stdout, "wrote %s: %s of this repository (%s)\n", shown(a.request), counted(len(r.Items), "item"), held)
	if r.Left > 0 {
		fmt.Fprintf(stdout, "left out: %s, the least used; --items takes more\n", counted(r.Left, "item"))
	}
	if r.Withheld > 0 {
		fmt.Fprintf(stdout, "left out: %s whose name reads as a secret\n", counted(r.Withheld, "item"))
	}
	fmt.Fprintf(stdout, "rashomon sends it nowhere. Give it to a model you choose, save the answer, then run: rashomon graph enrich --request %s --answer FILE\n", shown(a.request))
	return nil
}

// readAnswer writes the rows of the answer that hold in the place of the
// lexicon there was, and names every row that does not. With none that holds
// the file is left as it is.
func readAnswer(a enrichAsk, root string, s *graph.Store, rev graph.Rev, stdout io.Writer) error {
	req, err := enrich.ReadRequest(a.request)
	if err != nil {
		return err
	}
	ans, err := enrich.ReadAnswer(a.answer)
	if err != nil {
		return err
	}
	rows, refused, err := enrich.Ingest(req, ans, s, rev)
	if err != nil {
		return err
	}
	for _, r := range refused {
		fmt.Fprintf(stdout, "row %d is left out: %s\n", r.Row, r.Why)
	}
	if len(rows) == 0 {
		return errors.New("no row of the answer holds; " + lexicon.File + " was left as it was")
	}
	before, readErr := lexicon.Read(root)
	path, err := lexicon.Write(root, rows)
	if err != nil {
		return err
	}
	was := ""
	if readErr == nil && len(before) > 0 {
		was = " in the place of " + counted(len(before), "row")
	}
	fmt.Fprintf(stdout, "wrote %s: %s%s. The prompt brief reads it from now on; read it over before you commit it\n", shown(path), counted(len(rows), "row"), was)
	return nil
}

// lexiconLine says what of the lexicon a brief did not use, "" for all of it.
func lexiconLine(w io.Writer, stale int, err error) {
	switch {
	case err != nil:
		fmt.Fprintf(w, "lexicon: not used, it does not read: %v\n", err)
	case stale > 0:
		fmt.Fprintf(w, "lexicon: %s not used, the code they were made from has changed\n", counted(stale, "row"))
	}
}
