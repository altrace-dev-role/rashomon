package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// specUsage is the usage screen's spec entries, joined as learnUsage is.
const specUsage = `  rashomon spec trust [PATH]     show this project's repository spec (or the
                               one at PATH), its digest and what it declares
                               on the terminal; it counts as trusted once the
                               digest's first 8 characters are typed back
                               there, until the file is edited
  rashomon spec untrust [PATH]   take that trust back

`

// specTerminal opens the terminal the spec is shown and the answer typed on;
// a test replaces it.
var specTerminal = openTerminal

// errNoStoreForTrust is the refusal of a trust command run where no store
// exists yet. Two routes make a store, and each makes it at a different time:
// watch writes it when it installs, the plugin on its first hook call. "Run
// watch first" was true of the first route and wrong for the second, so the
// refusal says what is true on each. spec trust and graph knowledge trust both
// answer with it, so the advice cannot differ between them.
func errNoStoreForTrust() error {
	return errors.New("nothing has been recorded here, so nothing reads a trust binding. " +
		"With the command line install, run rashomon watch. " +
		"With the plugin, start a Claude Code session in this project: the plugin creates the store on its first hook call. " +
		"Then run this again")
}

// cmdSpec is `rashomon spec trust|untrust [PATH]` (card SPEC-TRUST1, PRD
// PF-SP2), the verb spec.Trusted's comment and the consent screen name. Its
// bindings live under the store root, where discovery reads them.
func cmdSpec(args []string, stdout io.Writer) error {
	if len(args) > 0 && args[0] != "trust" && args[0] != "untrust" {
		return fmt.Errorf("unknown argument %q", args[0])
	}
	if len(args) == 0 || len(args) > 2 {
		return errors.New("spec takes trust or untrust, and at most one PATH")
	}
	path, err := specPath(args[1:])
	if err != nil {
		return err
	}
	// untrust takes a spec's trust away, so its rules stop being nudges to
	// the agent: it is refused in an agent session as trust is, and writes
	// nothing.
	if s := selfguard.AgentSignal(os.Getenv); s != "" && args[0] == "untrust" {
		return selfguard.Refusal(s, "untrusting a spec stops its rules reaching your agent", "spec untrust "+shellWord(path), "written")
	}
	if args[0] == "untrust" {
		if err := refuseRecent("untrusting a spec stops its rules reaching your agent", "spec untrust "+shellWord(path), "written"); err != nil {
			return err
		}
	}
	st, err := openStoreForRead()
	if errors.Is(err, store.ErrNoStore) && args[0] == "untrust" {
		_, err = fmt.Fprintf(stdout, "%s was not trusted\n", shown(path))
		return err
	}
	if errors.Is(err, store.ErrNoStore) {
		return errNoStoreForTrust()
	}
	if err != nil {
		return err
	}
	b, err := readSpecSaying(st.Root(), stdout)
	if err != nil {
		return err
	}
	if args[0] == "trust" {
		return trustSpec(b, st.Root(), path, stdout)
	}
	was := false
	if err := changeSpecTrust(st.Root(), func(b *spec.Bindings) bool {
		was = b.Unbind(hook.SpecProject(path), path)
		return was
	}); err != nil {
		return err
	}
	if !was {
		_, err = fmt.Fprintf(stdout, "%s was not trusted\n", shown(path))
		return err
	}
	_, err = fmt.Fprintf(stdout, "untrusted %s: what it declares flags to you only\n", shown(path))
	return err
}

// readSpecSaying is the bindings under storeRoot as the person's verbs read
// them: a file that does not carry this store's MAC (D173) binds nothing,
// which discovery already reads it as, and a trust replaces it.
func readSpecSaying(storeRoot string, stdout io.Writer) (*spec.Bindings, error) {
	b, err := spec.ReadBindings(spec.OSFS{}, storeRoot)
	if errors.Is(err, spec.ErrBindingsUnsigned) {
		if _, err := fmt.Fprintf(stdout, "%s does not carry this store's MAC, so it trusts nothing\n", spec.TrustFile); err != nil {
			return nil, err
		}
		return &spec.Bindings{}, nil
	}
	return b, err
}

// changeSpecTrust applies one change to the bindings under storeRoot as they
// are now, read again under the verbs' lock (store.LockSettings), and writes
// them when change says it changed any. What a verb read before it asked is
// for its screen only: a binding another terminal took back while this one
// waited stays taken back.
func changeSpecTrust(storeRoot string, change func(*spec.Bindings) bool) error {
	release, err := store.LockSettings(storeRoot)
	if err != nil {
		return err
	}
	defer release()
	b, err := readSpecSaying(storeRoot, io.Discard)
	if err != nil || !change(b) {
		return err
	}
	return hook.WriteSpecBindings(storeRoot, b)
}

// specPath is the repository spec the verb names: PATH, which must be
// <dir>/.claude/rashomon/spec.json, the one name discovery reads, with dir
// resolved as discovery resolves a cwd; with none, the nearest that exists of
// the candidates discovery walks from the working directory.
func specPath(args []string) (string, error) {
	if len(args) == 1 {
		p, err := filepath.Abs(args[0])
		if err != nil {
			return "", err
		}
		dir := filepath.Dir(filepath.Dir(filepath.Dir(p)))
		if filepath.Join(dir, ".claude", "rashomon", "spec.json") != p {
			return "", fmt.Errorf("%s is not a repository spec: discovery reads only <dir>/.claude/rashomon/spec.json", shown(args[0]))
		}
		if r, err := filepath.EvalSymlinks(dir); err == nil {
			dir = r
		}
		return filepath.Join(dir, ".claude", "rashomon", "spec.json"), nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	locs := hook.SpecLocations(cwd, os.Getenv("CLAUDE_PROJECT_DIR"))
	if len(locs) == 0 {
		// A plain terminal with no .git above cwd and no CLAUDE_PROJECT_DIR:
		// Claude Code, started here, sets CLAUDE_PROJECT_DIR to this
		// directory, so the spec the hook would read is the one at cwd.
		locs = hook.SpecLocations(cwd, cwd)
	}
	for _, p := range locs {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no repository spec applies here; name its path")
}

// trustSpec shows the spec at path, its digest and what it declares on the
// terminal, never stdout or stdin, and binds it only when the digest's first
// 8 characters are typed back there (PRD PF-SP2; design spec 5.3): an agent's
// shell has no terminal, and under an agent signal the verb does not ask
// (tech spec 7.2.4, Trust grant). What the repository wrote is quoted, the
// spec's path and project among it (their directory names are the
// repository's), so its bytes never reach the terminal raw.
func trustSpec(b *spec.Bindings, root, path string, stdout io.Writer) error {
	if s := selfguard.AgentSignal(os.Getenv); s != "" {
		return selfguard.Refusal(s, "a trusted spec's rules become notes to your agent", "spec trust "+shellWord(path), "written")
	}
	if err := refuseRecent("a trusted spec's rules become notes to your agent", "spec trust "+shellWord(path), "written"); err != nil {
		return err
	}
	data, err := spec.OSFS{}.ReadFile(path)
	if err != nil {
		if pe := (*fs.PathError)(nil); errors.As(err, &pe) {
			err = pe.Err // its text holds the path as it is
		}
		return fmt.Errorf("%s: %w; nothing was trusted", shown(path), err)
	}
	f, digest, err := spec.Parse(data)
	if err != nil {
		return fmt.Errorf("%s: %w; nothing was trusted", shown(path), err)
	}
	in, out, closeTTY, err := specTerminal()
	if err != nil {
		return errors.New("there is no terminal to ask on, so nothing was trusted; a person trusts a spec at a terminal")
	}
	defer closeTTY()
	project, typed := hook.SpecProject(path), strings.TrimPrefix(digest, spec.DigestPrefix)[:8]
	fmt.Fprintf(out, "%q in %q\n  digest %s  %s\n", path, project, digest, trustState(b, project, path, digest))
	for _, g := range f.Gates {
		fmt.Fprintf(out, "    gate  %q  %q\n", g.ID, g.Argv)
	}
	for _, argv := range f.CICommands {
		fmt.Fprintf(out, "    ci    %q\n", argv)
	}
	for _, r := range f.Rules {
		specRuleLines(out, r)
	}
	for _, x := range f.Facts {
		fmt.Fprintf(out, "    fact  %q  %q  value %q\n", x.ID, x.Kind, x.Value)
	}
	fmt.Fprint(out, "type the first 8 characters of the digest to trust it: ")
	line, _ := bufio.NewReader(in).ReadString('\n')
	if strings.TrimSpace(line) != typed {
		return errors.New("the characters typed did not match the digest, so nothing was trusted")
	}
	if err := changeSpecTrust(root, func(b *spec.Bindings) bool {
		b.Bind(spec.Binding{ProjectRoot: project, SpecPath: path, SpecDigest: digest, BoundAtMS: time.Now().UnixMilli()})
		return true
	}); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "trusted %s at digest %s; an edit to the file untrusts it\n  undo: rashomon spec untrust %s\n", shown(path), typed, shellWord(path))
	return err
}

// specRuleLines is one rule on the trust screen: its id and kind, what it
// matches and what it leaves out, since a rule that excludes every path it names
// protects nothing (Wave X-C L2), and the words of it that a note may quote to
// the agent, which are what the person is asked to trust. Every one is the
// repository's, so quoted.
func specRuleLines(out io.Writer, r spec.Rule) {
	fmt.Fprintf(out, "    rule  %q  %q\n", r.ID, r.Kind)
	list := func(name string, words []string) {
		if len(words) > 0 {
			fmt.Fprintf(out, "      %-6s  %q\n", name, words)
		}
	}
	list("paths", r.Paths)
	list("exclude_paths", r.ExcludePaths)
	list("modes", r.Modes)
	list("languages", r.Languages)
	for _, c := range []struct {
		name string
		m    *spec.CommandMatch
	}{{"command", r.Command}, {"before", r.Before}, {"then", r.Then}, {"after", r.After}} {
		if c.m == nil {
			continue
		}
		list(c.name, c.m.Argv)
		list("  flags", c.m.Flags)
		list("  require_flags", c.m.RequireFlags)
		for _, flag := range slices.Sorted(maps.Keys(c.m.FlagValues)) {
			fmt.Fprintf(out, "        flag_values  %q  %q\n", flag, c.m.FlagValues[flag])
		}
		list("  sql", c.m.SQL)
	}
	for _, w := range [][2]string{{"pattern", r.Pattern}, {"why", r.Why}, {"clause", r.Clause}} {
		if w[1] != "" {
			fmt.Fprintf(out, "      %-6s  %q\n", w[0], w[1])
		}
	}
}

// trustState is the trust screen's word on the spec as the bindings file
// holds it, and the heading of the list after it (#153 D1, D221 item 2): a
// binding of this digest is trusted; a binding of another is an edit since
// the spec was trusted; no binding is never trusted.
func trustState(b *spec.Bindings, project, path, digest string) string {
	x, ok := b.Of(project, path)
	switch {
	case ok && x.SpecDigest == digest:
		return "now trusted\n  these count:"
	case ok:
		return "now untrusted: edited since it was trusted, so it does not count\n  once trusted again, these count:"
	}
	return "now untrusted: flags to you only\n  once trusted, these count:"
}

// shellWord is s as one shell word: bare when it holds only safe characters,
// else single-quoted, so the undo line pastes back as the path it names. One
// that shown would quote is written as $'...' (bash, zsh, ksh) with each byte
// a terminal could obey, or a person could not see, as its hex: a line break
// or an escape sequence in a directory's name does nothing where it is printed
// and is the same name where it is pasted.
func shellWord(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+:@%") == "" {
		return s
	}
	if shown(s) != s {
		var b strings.Builder
		b.WriteString("$'")
		for i := 0; i < len(s); i++ {
			switch c := s[i]; {
			case c == '\'' || c == '\\':
				b.Write([]byte{'\\', c})
			case c < ' ' || c >= 0x7f:
				fmt.Fprintf(&b, `\x%02x`, c)
			default:
				b.WriteByte(c)
			}
		}
		return b.String() + "'"
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
