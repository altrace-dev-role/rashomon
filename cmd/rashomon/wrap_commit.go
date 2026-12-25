package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
	"github.com/altrace-dev-role/rashomon/internal/safe"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/wrap"
)

// errBroken is a staged change that breaks a rule: the error that ends
// `wrap pre-commit` with status 1, and the only one outside a hook that stops
// commits (wrapCommit).
type errBroken int

func (n errBroken) Error() string {
	return "the staged change breaks " + counted(int(n), "rule")
}

// wrapCommit judges the staged change on stdin. The hook it stands in stops a
// commit on status 1, so nothing but a broken rule is an error here: a check
// that could not be made says so on stderr and stops nobody's commit, a panic
// among them.
//
// The one other error is under a hook that stops commits, which says that it
// does (wrap.EnforceVar): there a staged change that does not read is an
// error too. Whoever stages a change can make it one that does not read, a
// file past the bound is enough, and it would else pass the hook unjudged. A
// file a code rule covers and git gives no text of is such a change too
// (W10 H2): one line of a .gitattributes calls any file binary. So is one made
// while the spec the person trusted is not what they trusted (errEdited).
func wrapCommit(stdin io.Reader, stdout, stderr io.Writer) error {
	err := safe.Guard(func() error { return checkStaged(stdin, stdout, stderr) })
	var broken errBroken
	if err == nil || errors.As(err, &broken) {
		return err
	}
	if errors.Is(err, wrap.ErrDiff) && os.Getenv(wrap.EnforceVar) == "1" {
		return fmt.Errorf("the staged change was not judged, and this hook stops a commit it cannot check: %w", err)
	}
	fmt.Fprintln(stderr, "rashomon: the staged change was not checked:", err)
	return nil
}

// errEdited is a staged change that the rules the person trusted did not judge,
// since the spec at the path, which declares them, has changed since. To a hook
// that stops commits it is a change that does not read (Wave X-C M2): one byte
// put in that file, staged or not, would else pass the hook unjudged.
type errEdited string

func (p errEdited) Error() string {
	return shown(string(p)) + " has changed since you trusted it, or is gone, so its rules judged nothing; read it and run rashomon spec trust, or rashomon spec untrust " +
		shellWord(string(p)) + " if it is to declare nothing here"
}

func (errEdited) Unwrap() error { return wrap.ErrDiff }

// editedSpec is the path of a spec that applies at root and is not now what the
// person trusted, "" for none. One that no longer parses, does not read or was
// removed is as edited as one with other rules in it. A spec nobody trusted
// is none: it never bound a commit.
func editedSpec(root string) string {
	st, err := openStoreForRead()
	if err != nil {
		return ""
	}
	b, err := spec.ReadBindings(spec.OSFS{}, st.Root())
	if err != nil {
		return ""
	}
	projectDir, _ := specDirs()
	for _, path := range hook.SpecLocations(root, projectDir) {
		trusted, ok := b.Of(hook.SpecProject(path), path)
		if !ok {
			continue
		}
		data, err := spec.OSFS{}.ReadFile(path)
		if err != nil {
			return path
		}
		if _, digest, err := spec.Parse(data); err != nil || digest != trusted.SpecDigest {
			return path
		}
	}
	return ""
}

func checkStaged(stdin io.Reader, stdout, stderr io.Writer) error {
	o, withheld, err := wrapOptions("commit-" + strings.ToLower(rand.Text()))
	if err != nil {
		return err
	}
	if withheld != "" {
		fmt.Fprintln(stderr, "rashomon:", withheld)
	}
	rep, err := wrap.PreCommitCheck(o, stdin)
	if err != nil {
		return err
	}
	rows := map[string]bool{}
	for _, b := range rep.Broken() {
		rows[b.Row] = true
	}
	if unread := rep.Unread(); len(rows) == 0 && len(unread) > 0 {
		return fmt.Errorf("%w: the rule %s covers %s, whose content could not be judged: git calls the file binary, or it holds too many matches to count", wrap.ErrDiff,
			shown(strings.TrimPrefix(unread[0].Row, "rule:")), shown(unread[0].Subject))
	}
	if len(rows) == 0 {
		staged := counted(len(rep.Changes), "file")
		if path := editedSpec(o.Root); path != "" && len(rep.Changes) > 0 {
			return errEdited(path)
		}
		// Not "no rule broken", which is what the rules nobody read would say.
		if left, some := strings.CutPrefix(withheld, notJudged); some {
			fmt.Fprintf(stdout, "rashomon: %s staged, and whether a rule is broken is not known: %s not judged\n", staged, left)
			return nil
		}
		fmt.Fprintf(stdout, "rashomon: %s staged, no rule broken\n", staged)
		return nil
	}
	if err := wrapPrint(stdout, o.Root, rep, nil, "Whether an agent had been told of these rules is not read here. "+
		"Which rules you trust is read from rashomon's own store, which a program run as you can write."); err != nil {
		return err
	}
	return errBroken(len(rows))
}

// maxHookFile caps the git hook that is edited.
const maxHookFile = 1 << 20

// commitHook is `wrap pre-commit --hook`: the one git hook the person names,
// with the check put in or taken out. It is never looked for: where git reads
// its hooks is the person's setting. program is the path the check is run by.
func commitHook(args []string, program func() (string, error), stdout io.Writer) error {
	file, enforce, remove := "", false, false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--hook" && i+1 < len(args) && args[i+1] != "":
			i++
			file = args[i]
		case args[i] == "--enforce":
			enforce = true
		case args[i] == "--remove":
			remove = true
		default:
			return fmt.Errorf("unknown argument %q", args[i])
		}
	}
	switch {
	case file == "":
		return errors.New("--hook needs the git hook's file, such as .git/hooks/pre-commit")
	case enforce && remove:
		return errors.New("--enforce is for adding the check, not for --remove")
	}
	mode, text := os.FileMode(0o755), ""
	fi, err := os.Lstat(file)
	if err == nil {
		b, err := regfile.ReadNoLink(file, maxHookFile)
		if err != nil {
			return err
		}
		mode, text = fi.Mode().Perm(), string(b)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if remove {
		return dropCommitHook(file, text, mode, stdout)
	}
	exe, err := program()
	if err != nil {
		return err
	}
	now, err := wrap.AddPreCommit(text, exe, enforce)
	if err != nil {
		return fmt.Errorf("%s was left as it was: %w; a hook the check can go in starts with a line such as #!/bin/sh", shown(file), err)
	}
	if err := writeHook(file, now, mode); err != nil {
		return err
	}
	does := "prints which rules a commit breaks and stops none; --enforce stops one that breaks a rule"
	if enforce {
		does = "stops a commit that breaks a rule, one whose staged change it cannot read, and any made while a spec you trusted has changed since"
	}
	fmt.Fprintf(stdout, "%s now checks each commit first: it %s\n", shown(file), does)
	if mode&0o111 == 0 {
		fmt.Fprintf(stdout, "git runs no hook that is not executable, and this one is not: chmod +x %s\n", shellWord(file))
	}
	return nil
}

// dropCommitHook takes the check out, and the file with it when nothing else
// was in it.
func dropCommitHook(file, text string, mode os.FileMode, stdout io.Writer) error {
	now, err := wrap.RemovePreCommit(text)
	switch {
	case err != nil:
		return fmt.Errorf("%s was left as it was: %w", shown(file), err)
	case now == text:
		fmt.Fprintf(stdout, "%s holds no check of rashomon's; it was left as it was\n", shown(file))
		return nil
	case now == "":
		if err := os.Remove(file); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "removed %s, which held the check alone\n", shown(file))
		return nil
	}
	if err := writeHook(file, now, mode); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "took the check out of %s\n", shown(file))
	return nil
}

func writeHook(file, text string, mode os.FileMode) error {
	dir, err := os.OpenRoot(filepath.Dir(file))
	if err != nil {
		return err
	}
	defer dir.Close() //nolint:errcheck // nothing is written through it
	return rootio.ReplaceFile(dir, filepath.Base(file), mode, maxHookFile, func(w io.Writer) error {
		_, err := io.WriteString(w, text)
		return err
	})
}
