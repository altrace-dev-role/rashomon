// This file is the one unwrap step the runner reader (runnerRow) and the
// edit reader (WrittenPaths) both take: a launcher that runs another program
// named on its own line, and passes that program's exit status and its file
// writes through, is read as the program it launches.

package shape

import (
	"path"
	"strings"
)

// launcher is a program that runs the program its line names next: the
// subcommand word that makes it do so ("" for none), the flags that may
// stand between that word and the program, and the flags among them that
// take the next word as their value. module names the flag after which the
// next word is a module the launcher runs (`python3 -m ruff`, `uv run -m
// pytest`), read as that module's program; must says the launcher runs a
// program only through it.
//
// A flag is listed when the launcher's own help shows it changes neither the
// directory nor the files the program reads, and neither hides the program's
// exit status nor stops the program from running in a way that ends 0. A uv
// flag may stop the run before the program starts (--locked on a stale lock,
// --offline with a package not in the cache); uv then exits non-zero, which
// reads as a failure, as a plain `uv run pytest` whose environment does not
// resolve already does: a false red, never a false green. Excluded, so that
// the line reads as it did before: uv's --directory, --project, --package,
// --env-file, --script and --with-requirements, and poetry's --directory and
// --project, each of which changes where the program runs or what it reads.
// A token not listed stops the unwrap: an under-claim.
type launcher struct {
	sub    string
	flags  []string // plain flags; an entry ending in = admits an attached value
	values []string // flags that take the next word as their value
	module string
	must   bool
}

// launcherRow is an entry of launchers: a program's name and its launcher.
type launcherRow struct {
	name string
	launcher
}

// launchers are, by program, the launchers unwrapAt passes over (uv 0.9's
// `uv run --help`, uvx 0.9.30's `uvx --help`, poetry's, hatch's, pdm's and
// pipx's run, python3 --help, npm's npx); a versioned python's name takes
// python's entry (launcherOf).
//
// uvx runs a tool in an environment of its own, not the project's, so `uvx
// pytest` may fail to import the project: a false red, never a false green.
// Its entry lists the flags of uv's that uvx's help also shows, with the
// same exclusions; --from, which names the package a program comes from, is
// not listed. pdm and pipx list no flag, since neither is installed where
// this table was written and no help of theirs was read: a flag stops the
// unwrap. pdm run, as hatch run, runs the project's own script where one has
// the program's name ([tool.pdm.scripts]); a script named for a runner is
// read as that runner, as hatch's is.
//
// It is a constant array searched by name (launcherNamed), not a map: a map
// literal, and each slice written inside one, is built on the heap at every
// start of the binary (RES-2), and a constant array is laid out by the linker.
var launchers = [...]launcherRow{
	{"uv", launcher{sub: "run", module: "-m",
		flags: []string{"--all-extras", "--no-dev", "--no-default-groups", "--all-groups", "--only-dev",
			"--no-editable", "--exact", "--no-env-file", "--isolated", "--active", "--no-sync", "--locked",
			"--frozen", "--no-project", "--all-packages", "--no-index", "--no-sources", "--reinstall",
			"--compile-bytecode", "--no-build-isolation", "--no-build", "--no-binary", "--no-cache", "-n",
			"--refresh", "--managed-python", "--no-managed-python", "--no-python-downloads", "--offline",
			"--native-tls", "--no-progress", "-q", "--quiet", "-v", "--verbose", "--dev",
			"--extra=", "--group=", "--only-group=", "--no-group=", "--with=", "--with-editable=",
			"--python=", "--index=", "--default-index=", "--index-url=", "--extra-index-url=",
			"--resolution=", "--prerelease="},
		values: []string{"--extra", "--group", "--only-group", "--no-group", "--with", "-w", "--with-editable",
			"--python", "-p", "--index", "--default-index", "--index-url", "-i", "--extra-index-url",
			"--resolution", "--prerelease"}}},
	{"uvx", launcher{
		flags: []string{"--isolated", "--no-env-file", "--no-index", "--no-sources", "--reinstall",
			"--compile-bytecode", "--no-build-isolation", "--no-build", "--no-binary", "--no-cache", "-n",
			"--refresh", "--managed-python", "--no-managed-python", "--no-python-downloads", "--offline",
			"--native-tls", "--no-progress", "-q", "--quiet", "-v", "--verbose",
			"--with=", "--with-editable=", "--python=", "--index=", "--default-index=", "--index-url=",
			"--extra-index-url=", "--resolution=", "--prerelease="},
		values: []string{"--with", "-w", "--with-editable", "--python", "-p", "--index", "--default-index",
			"--index-url", "-i", "--extra-index-url", "--resolution", "--prerelease"}}},
	{"poetry", launcher{sub: "run", flags: []string{"-q", "--quiet", "-v", "--verbose", "-n", "--no-interaction", "--no-ansi"}}},
	{"hatch", launcher{sub: "run"}},
	{"pdm", launcher{sub: "run"}},
	{"pipx", launcher{sub: "run"}},
	{"python", launcher{module: "-m", must: true, flags: pythonLeadingFlags}},
	{"python3", launcher{module: "-m", must: true, flags: pythonLeadingFlags}},
	{"npx", launcher{flags: []string{"--yes", "-y", "--no"}}},
}

// launcherOf is prog's entry in launchers, or python's for a versioned
// interpreter's name that pythonName reads as python (python3.12, python2):
// the same interpreter, with the same flags and the same -m.
func launcherOf(prog string) (launcher, bool) {
	if l, ok := launcherNamed(prog); ok {
		return l, true
	}
	if pythonName().MatchString(prog) {
		return launcherNamed("python")
	}
	return launcher{}, false
}

// launcherNamed is the entry of launchers for the program named prog.
func launcherNamed(prog string) (launcher, bool) {
	for i := range launchers {
		if launchers[i].name == prog {
			return launchers[i].launcher, true
		}
	}
	return launcher{}, false
}

// maxUnwrap bounds the launchers one command is unwrapped through: `uv run
// python3 -m pytest` takes two.
const maxUnwrap = 3

// unwrapAt is the program a launcher at toks[i], named prog, runs, in the
// command that ends before toks[end]: its token and its name, the module's
// name after a module flag. ok is false where prog is no launcher, or a word
// between it and the program is not one the launcher's entry passes over, or
// the program is not one literal word (a hatch env:script among them, which
// names a script of hatch's and not a program). Each launcher's words are
// plain words of the command (literalWord), as leadingFlag reads its own.
func unwrapAt(toks []token, i int, prog string, end int) (at int, name string, ok bool) {
	return unwrapIn(tokenWords(toks), i, prog, end)
}

// tokenWords reads toks as unwrapIn reads a command's words: each token's
// text, plain where literalWord says so.
func tokenWords(toks []token) func(k int) (string, bool) {
	return func(k int) (string, bool) { return toks[k].text, literalWord(toks, k) }
}

// unwrapIn is unwrapAt over a reading of a command's words, word(k) giving
// the k-th word's text and whether it is a plain word of the command, so the
// launch rule, which reads a Command's words and not its tokens (launch),
// takes the same step.
func unwrapIn(word func(k int) (string, bool), i int, prog string, end int) (at int, name string, ok bool) {
	l, known := launcherOf(prog)
	if !known {
		return i, prog, false
	}
	k := i + 1
	if l.sub != "" {
		if k >= end {
			return i, prog, false
		}
		if w, plain := word(k); !plain || w != l.sub {
			return i, prog, false
		}
		k++
	}
	for ; k < end; k++ {
		w, plain := word(k)
		if !plain {
			return i, prog, false
		}
		switch {
		case l.module != "" && w == l.module:
			if k+1 >= end {
				return i, prog, false
			}
			next, plain := word(k + 1)
			if !plain || strings.HasPrefix(next, "-") {
				return i, prog, false
			}
			return k + 1, next, true
		case launcherFlag(w, l.flags):
			continue
		case onExact(w, l.values):
			// The flag's value, whatever it says, but one literal word: an
			// expansion may be no word or two, and move the program.
			if k+1 >= end {
				return i, prog, false
			}
			if _, plain := word(k + 1); !plain {
				return i, prog, false
			}
			k++
			continue
		case strings.HasPrefix(w, "-"):
			return i, prog, false
		}
		if l.must || strings.Contains(w, ":") {
			return i, prog, false
		}
		return k, path.Base(w), true
	}
	return i, prog, false
}

// unwrapped is unwrapAt taken as far as it goes, at most maxUnwrap times:
// the token and the name of the program the launchers at toks[i] run, or i
// and prog themselves where there is none.
func unwrapped(toks []token, i int, prog string, end int) (int, string) {
	return unwrappedIn(tokenWords(toks), i, prog, end)
}

// unwrappedIn is unwrapped over a reading of a command's words (unwrapIn).
func unwrappedIn(word func(k int) (string, bool), i int, prog string, end int) (int, string) {
	for n := 0; n < maxUnwrap; n++ {
		at, name, ok := unwrapIn(word, i, prog, end)
		if !ok {
			break
		}
		i, prog = at, name
	}
	return i, prog
}

// launcherFlag reports w as one of flags: equal to an entry, or, for an
// entry ending in =, starting with it.
func launcherFlag(w string, flags []string) bool {
	for _, f := range flags {
		if w == f || strings.HasSuffix(f, "=") && strings.HasPrefix(w, f) {
			return true
		}
	}
	return false
}

// onExact reports w equal to an entry of list.
func onExact(w string, list []string) bool {
	for _, f := range list {
		if w == f {
			return true
		}
	}
	return false
}

// programWords is an entry of a table of words by program (editorValues,
// targetLaunchers): the program's name and its words. Such a table is a
// constant slice searched by name (wordsForProgram), not a map, which would
// be built at every start of the binary (RES-2).
type programWords struct {
	prog  string
	words []string
}

// wordsForProgram is the words table lists for the program prog, nil for a
// program it names no entry for, as a map's lookup of an absent key.
func wordsForProgram(table []programWords, prog string) []string {
	for i := range table {
		if table[i].prog == prog {
			return table[i].words
		}
	}
	return nil
}
