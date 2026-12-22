// Package brief is the project brief at session start (card BRIEF1): what
// the project's own files say about it, read at the moment the session
// starts, every printed line naming the file or record it came from, in a few
// words of its own text (a file's name, "(spec, trusted)", "(walk)"). A source that
// is missing or cannot be read gives that line's none form, never an
// inference: no manifest is guessed from file extensions, no test command
// from a directory's contents. probe start prints it to the user and the
// `rashomon brief` verb prints the same text.
package brief

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/gateinfer"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/seed"
	"github.com/altrace-dev-role/rashomon/internal/settings"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The kinds of a brief's facts, one line each, in the order Build gives them;
// the spec trust line only under an unsigned bindings file (trustFact), the
// history line only under a kept before count (historyFact).
const (
	KindInstructions = "instructions"
	KindBuild        = "build"
	KindTests        = "tests"
	KindSpec         = "spec"
	KindSpecTrust    = "spec trust"
	KindTask         = "task"
	KindPackages     = "packages"
	KindVerify       = "verify"
	KindHistory      = "history"
	// KindLastSession is the line that replaces the verify line at startup
	// when the project's previous session was looked for (Brief.WithVerify).
	KindLastSession = "last session"
	// LastSessionLead is the text receipt.PreviousLine opens with, which the
	// fact's kind says already.
	LastSessionLead = "last session: "
)

// The walk's bounds: MaxWalkEntries directory entries read in all and
// WalkBudget of its own time, past either of which it stops and the packages
// line says so; directories deeper than maxDepth below the root are not read.
const (
	MaxWalkEntries = 2000
	WalkBudget     = 20 * time.Millisecond
	maxDepth       = 4
	walkChunk      = 256
)

// Width is the column bound of every rendered line, and header the first
// line's text before the root.
const (
	Width  = 80
	header = "rashomon brief: "
)

// modHead is how much of go.mod is read for its module line.
const modHead = 4 << 10

// manifests is the closed list of build manifests looked for at the root, in
// the order the build line names them.
var manifests = []string{"go.mod", "package.json", "pyproject.toml", "setup.py", "Cargo.toml", "pom.xml",
	"build.gradle", "build.gradle.kts", "Makefile", "CMakeLists.txt", "Gemfile", "mix.exs", "composer.json"}

// Fact is one line of the brief: its kind, its text and the file or record
// the text was read from; Next, when not "", is a line under it, the
// command the spec line or the spec trust line names (D189).
type Fact struct {
	Kind, Text, Source string
	Next               string
}

// Brief is a project's facts, one per kind, and the root they were read at,
// with what the facts were read from as fields, for a reader that cannot take
// a fact's text as it stands (PREFLIGHT1 renders its own): the instruction
// files and the closed list's manifests found, as paths relative to the root
// (a file outside it, the user's CLAUDE.md, as its own path), go.mod's module
// ("" for none), and the packages walk's count of directories with Go files,
// whether it was capped, and those directories relative to the root, sorted;
// the walk's cap bounds them. The count is the language go.mod turns on, 0
// and not capped where it is not counted; another language's count is in the
// packages line alone.
type Brief struct {
	Root         string
	Facts        []Fact
	Instructions []string
	Manifests    []string
	Module       string
	GoDirs       int
	WalkCapped   bool
	Dirs         []string
	// Index is the project index as read from the store, nil when there is
	// none or it did not read: what the tests line counts.
	Index *verify.ProjectIndex
}

// PluginReport is the verify line's command inside the plugin: the slash
// command is the plugin's name (install.PluginName, what its manifest
// declares) and its report skill, and it reads the last session.
const PluginReport = "/" + install.PluginName + ":report last"

// Pointer is the report command a brief's verify line names: PluginReport
// when Plugin, probe start running as the plugin's entry, the one origin
// where that command exists; else the CLI's report of SessionID, the
// payload's session ("" at a terminal, where the verb has none).
type Pointer struct {
	Plugin    bool
	SessionID string
}

// Build reads the brief of the project at root: its instruction files, its
// manifests, its test command (the spec's declared test gate, else what the
// project index under storeRoot has seen; "" reads no index), the spec sp
// (nil for none), whether the trust bindings under storeRoot are unsigned,
// the spec's task, and, for each language of reg (the caller's, not nil)
// whose manifest is at the root, its directories. It reads names, sizes and
// go.mod's module line; it never reads an instruction file's content. The
// verify line names the report command report points at.
func Build(root, storeRoot string, report Pointer, sp *spec.Compiled, reg *lang.Registry) Brief {
	b := Brief{Root: root}
	if storeRoot != "" {
		// Read once, for the tests line and for the previous session's pointer.
		b.Index, _ = verify.ReadIndex(verify.IndexPath(storeRoot, root))
	}
	instructions := b.instructionsFact()
	build, found := b.buildFact(reg)
	packages := b.packagesFact(reg, found)
	b.Facts = []Fact{instructions, build, testsFact(root, storeRoot, b.Index, sp), specFact(root, sp)}
	if f, ok := trustFact(storeRoot, sp); ok {
		b.Facts[len(b.Facts)-1].Next = "" // the trust line below carries the command
		b.Facts = append(b.Facts, f)
	}
	b.Facts = append(b.Facts, taskFact(root, sp), packages)
	if storeRoot != "" {
		if f, ok := historyFact(root, storeRoot); ok {
			b.Facts = append(b.Facts, f)
		}
	}
	b.Facts = append(b.Facts, verifyFact(report))
	return b
}

// historyFact is the kept before count (card SEED1-KEEP, PF-HD8): the
// corrections `rashomon audit --keep` counted in the days before the install,
// this project's among them, and the one that recurred most (seed.History),
// the line naming its file as every line names its source. With none kept
// there is no line, and the brief is as it was before the card. A record that
// cannot be read is named, for the person to look at. The record's projects
// are baseline.Key's, which root is from the hook, and Key of a key is
// itself: called here, a caller's unresolved path still finds its project.
func historyFact(root, storeRoot string) (Fact, bool) {
	source := filepath.Join(storeRoot, seed.KeptFile)
	k, ok, err := seed.ReadKept(storeRoot)
	switch {
	case err != nil:
		f := newFact(KindHistory, "kept before count unreadable ("+seed.KeptFile+"):", source)
		f.Next = source
		return f, true
	case !ok:
		return Fact{}, false
	}
	text, next := seed.History(k, baseline.Key(root))
	f := newFact(KindHistory, text+" ("+seed.KeptFile+")", source)
	f.Next = next
	return f, true
}

// WithVerify is b with its verify line, the last fact, replaced by f; a brief
// whose last fact is not the verify line is returned as it is.
func (b Brief) WithVerify(f Fact) Brief {
	if n := len(b.Facts); n == 0 || b.Facts[n-1].Kind != KindVerify {
		return b
	}
	facts := append([]Fact{}, b.Facts...)
	facts[len(facts)-1] = f
	b.Facts = facts
	return b
}

// verifyFact points at this session's report: the plugin's command, which
// takes no id, or the CLI's. An empty --session renders every session
// (report/gather), so the CLI line names the id or none: a session id is 36
// columns, which leaves the line no room for more.
func verifyFact(report Pointer) Fact {
	switch {
	case report.Plugin:
		return newFact(KindVerify, PluginReport, "the plugin's report command")
	case report.SessionID == "":
		return newFact(KindVerify, "rashomon status for coverage; rashomon report --session ID", "the rashomon command")
	}
	return newFact(KindVerify, "rashomon report --session "+report.SessionID, "the payload's session_id")
}

// Render is the brief as the user reads it: a first line naming the root,
// then one line per fact, "  <kind>: <text>", and a fact's Next under it,
// "    <next>". A fact's line past Width columns ends in "..." at Width,
// which Build's texts are sized not to need; Next is whole, since a command
// cut short runs nothing, and the binary's path in it can pass Width.
func Render(b Brief) string {
	lines := []string{header + shown(b.Root, Width-len(header))}
	for _, f := range b.Facts {
		lines = append(lines, cut("  "+f.Kind+": "+f.Text, Width))
		if f.Next != "" {
			lines = append(lines, "    "+f.Next)
		}
	}
	return strings.Join(lines, "\n")
}

// unsafePath is what a line says in place of a binary path that cannot be
// shown: the verb by name, which runs from PATH, and why the path is not.
const unsafePath = " (this binary's path cannot be shown safely)"

// Resumed is the one line printed at resume in place of the brief, naming
// the verb by this binary (self).
func Resumed(root string) string {
	cmd, ok := self()
	line := header + "resumed " + shown(root, Width-len(header)) + "; " + cmd + " brief for the full brief"
	if !ok {
		line += unsafePath
	}
	return line
}

// executable is the path this process runs as; a test replaces it.
var executable = os.Executable

// self is the command that runs this binary at a terminal (D189): the path
// the process runs as, true for both installs, since a plugin's binary is
// off PATH and a settings install may be too; rashomon when there is no
// path. A path is printed bare only when every character is one a shell
// reads as itself (safeBare); any other is single-quoted. ok is false when
// the path holds a control, non-printing or bidirectional-format rune or is
// not valid UTF-8: it is then not shown at all (a "?" for it would still
// be a path that runs nothing), and the command is "rashomon", from PATH.
func self() (cmd string, ok bool) {
	exe, err := executable()
	if err != nil || exe == "" {
		return "rashomon", true
	}
	if !utf8.ValidString(exe) || strings.IndexFunc(exe, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return "rashomon", false
	}
	if !safeBare(exe) {
		return "'" + strings.ReplaceAll(exe, "'", `'\''`) + "'", true
	}
	return exe, true
}

// safeBare is whether s is made of characters a POSIX shell takes literally
// outside quotes: letters, digits and _@%+=:,./-.
func safeBare(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_@%+=:,./-", r)) {
			return false
		}
	}
	return s != ""
}

// room is the columns a fact of kind k has for its text on a rendered line.
func room(k string) int { return Width - len("  "+k+": ") }

// newFact is a fact whose text has every rune that does not print replaced:
// a newline in a task goal or a path would add a line to the brief, and an
// escape byte would reach the user's terminal.
func newFact(kind, text, source string) Fact {
	return Fact{Kind: kind, Text: printable(text), Source: source}
}

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '?'
	}, s)
}

// cut is s at most n runes long, its tail replaced by "..." when it was over.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-3]) + "..."
}

// shown is root at most n runes long: whole when it fits, else "..." and
// its tail, from a separator when the tail holds one.
func shown(root string, n int) string {
	root = printable(root)
	r := []rune(root)
	if len(r) <= n {
		return root
	}
	tail := string(r[len(r)-(n-3):])
	if i := strings.IndexRune(tail, filepath.Separator); i > 0 {
		tail = tail[i:]
	}
	return "..." + tail
}

// rel is p relative to root, slash-separated, when p is under root; else p.
func rel(root, p string) string {
	r, err := filepath.Rel(root, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return p
	}
	return filepath.ToSlash(r)
}

// size is n bytes as the instructions line prints it: "812 B", "2.1 KiB",
// "12 KiB", "1.5 MiB".
func size(n int64) string {
	if n < 1024 {
		return strconv.FormatInt(n, 10) + " B"
	}
	f, unit := float64(n)/1024, "KiB"
	if f >= 1024 {
		f, unit = f/1024, "MiB"
	}
	if f < 10 {
		return fmt.Sprintf("%.1f %s", f, unit)
	}
	return fmt.Sprintf("%.0f %s", f, unit)
}

// instructionsFact names each instruction file present with its size: the
// root's CLAUDE.md, .claude/CLAUDE.md and AGENTS.md, and the user's
// CLAUDE.md in Claude Code's configuration directory. A symlink is named
// "(link)" and not followed. When the sized list does not fit its line, the
// names alone do.
func (b *Brief) instructionsFact() Fact {
	root := b.Root
	type file struct{ name, path string }
	files := []file{{"CLAUDE.md", filepath.Join(root, "CLAUDE.md")},
		{".claude/CLAUDE.md", filepath.Join(root, ".claude", "CLAUDE.md")}, {"AGENTS.md", filepath.Join(root, "AGENTS.md")}}
	// The user's directory is the project's own .claude when the project is
	// the home directory; that file is already named.
	if dir, err := settings.ConfigDir(); err == nil && filepath.Join(dir, "CLAUDE.md") != files[1].path {
		files = append(files, file{"user CLAUDE.md", filepath.Join(dir, "CLAUDE.md")})
	}
	var sized, names, paths, all []string
	for _, f := range files {
		all = append(all, f.path)
		fi, err := os.Lstat(f.path)
		switch {
		case err != nil:
			continue
		case fi.Mode()&fs.ModeSymlink != 0:
			sized = append(sized, f.name+" (link)")
		case fi.Mode().IsRegular():
			sized = append(sized, f.name+" "+size(fi.Size()))
		default:
			continue
		}
		names, paths = append(names, f.name), append(paths, f.path)
		b.Instructions = append(b.Instructions, rel(root, f.path))
	}
	if len(names) == 0 {
		var looked []string
		for _, f := range files {
			looked = append(looked, f.name)
		}
		return newFact(KindInstructions, "none ("+strings.Join(looked, ", ")+")", strings.Join(all, ", "))
	}
	text := strings.Join(sized, ", ")
	if utf8.RuneCountInString(text) > room(KindInstructions) {
		text = strings.Join(names, ", ")
	}
	return newFact(KindInstructions, text, strings.Join(paths, ", "))
}

// buildFact names each manifest of the closed list present at the root, and
// go.mod's module, then each manifest a language of reg names that the
// closed list lacks, in reg's order, so the line names every manifest that
// turns a count on (packagesFact). It returns the names of all it found;
// b.Manifests holds the closed list's alone.
func (b *Brief) buildFact(reg *lang.Registry) (Fact, []string) {
	all := slices.Clip(manifests)
	for _, i := range reg.Inferrers() {
		for _, m := range i.Manifests() {
			if !slices.Contains(all, m) {
				all = append(all, m)
			}
		}
	}
	var names, paths, found []string
	for k, m := range all {
		p := filepath.Join(b.Root, m)
		fi, err := os.Lstat(p)
		if err != nil || fi.IsDir() {
			continue
		}
		name := m
		switch {
		case fi.Mode()&fs.ModeSymlink != 0:
			name += " (link)"
		case !fi.Mode().IsRegular():
			// A pipe, socket or device is no manifest, and opening a pipe
			// can wait for a writer that never comes.
			continue
		case m == "go.mod":
			if b.Module = module(p); b.Module != "" {
				name += " (module " + b.Module + ")"
			}
		}
		if k < len(manifests) {
			b.Manifests = append(b.Manifests, m)
		}
		found = append(found, m)
		names, paths = append(names, name), append(paths, p)
	}
	if len(names) == 0 {
		return newFact(KindBuild, "no manifest at the root (go.mod, package.json, ...)", b.Root), nil
	}
	return newFact(KindBuild, strings.Join(names, ", "), strings.Join(paths, ", ")), found
}

// module is go.mod's module path from its first modHead bytes, "" when no
// whole line there declares one.
func module(path string) string {
	// O_NONBLOCK so a named pipe cannot hold the open until a writer comes
	// (the session would wait on it); the file is then read only if it is a
	// regular one.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	defer f.Close() //nolint:errcheck // read-only
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, modHead))
	if err != nil {
		return ""
	}
	// A line the head cuts is not read: its module path could be cut too.
	if len(b) == modHead {
		b = b[:max(bytes.LastIndexByte(b, '\n'), 0)]
	}
	for _, line := range strings.Split(string(b), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module")
		if !ok || rest == "" || rest[0] != ' ' && rest[0] != '\t' {
			continue
		}
		rest, _, _ = strings.Cut(rest, "//")
		rest = strings.TrimSpace(rest)
		if u, err := strconv.Unquote(rest); err == nil {
			rest = u
		}
		return rest
	}
	return ""
}

// testsFact is the spec's declared test gate, quoted with its trust; with
// none, the command gateinfer reads from the project's own files, quoted,
// with the file it came from (card GATE-INFER1), whatever the index holds,
// since the Stop builds that command as its inferred gate on the same
// condition (the Stop's inferredGate, card REQLINE1); with none of those,
// how many of the test-kind families the project index has seen are
// required, of how many (B2: the index counts runs, not greens).
func testsFact(root, storeRoot string, idx *verify.ProjectIndex, sp *spec.Compiled) Fact {
	if sp != nil {
		var tests []spec.Declared
		for _, d := range sp.Gates {
			if d.Gate.Kind == "test" {
				tests = append(tests, d)
			}
		}
		if len(tests) > 0 {
			d := tests[0]
			trust, source := sp.Trust, ""
			if d.Source >= 0 && d.Source < len(sp.Sources) {
				trust, source = sp.Sources[d.Source].Trust, sp.Sources[d.Source].Path
			}
			tail := " (spec, " + string(trust) + ")"
			if len(tests) > 1 {
				tail += fmt.Sprintf(" +%d more", len(tests)-1)
			}
			argv := cut(strings.Join(d.Gate.Argv, " "), room(KindTests)-len(tail)-2)
			return newFact(KindTests, strconv.Quote(argv)+tail, source)
		}
	}
	if in, ok := gateinfer.Infer(root, index.Wire().TestNames()...); ok {
		more, own := beside(root, storeRoot, idx, in)
		notYet := in.FromNames && !own && (storeRoot == "" || !verify.HasPassed(verify.PassedPath(storeRoot, root)))
		return newFact(KindTests, inferredText(in, notYet, more), filepath.Join(root, filepath.FromSlash(in.From)))
	}
	source := "no store"
	if storeRoot != "" {
		source = verify.IndexPath(storeRoot, root)
	}
	runners, required := 0, 0
	if idx != nil {
		now := time.Now().UnixMilli()
		for _, e := range idx.Entries {
			if e.Kind != "test" {
				continue
			}
			runners++
			if idx.Required(e.Family, now) {
				required++
			}
		}
	}
	if runners == 0 {
		return newFact(KindTests, "no spec check; no test runner in the index yet", source)
	}
	// The line fits room(KindTests) while K and N have 17 digits or fewer together,
	// so Render never cuts it, and K comes first (card COUNTLINE1).
	return newFact(KindTests, fmt.Sprintf("no spec check; %d required of %s in the index",
		required, count(runners, "test runner")), source)
}

// inferredText is the tests line of an inferred command: the command
// quoted, then the file it came from. The file gives way only where that
// makes the command whole (card CUTCMD1): the line names the file by its
// path, else its base name, else no file, the first that leaves the
// command room to show whole. Where none does, dropping the file buys
// nothing, so the line names the file by its base name and cuts the
// command, or names no file where the base name would leave the command
// fewer than floor columns. Every form says when the Stop requires the
// command, inside its parentheses (card REQLINE1): "; required", but for
// a command read from the names of the project's files (card PYGATE1)
// with notYet, no pass recorded and no required family the command's own
// (card REQLINE2, 4(a)), "; required after a pass". more, the required
// test families that are not the command's own, follows the parentheses as
// " +N more" on every form, before the room is measured, so the count is
// never cut (REQLINE2).
func inferredText(in gateinfer.Inferred, notYet bool, more int) string {
	const floor = 16
	end := "; required)"
	if notYet {
		end = "; required after a pass)"
	}
	if more > 0 {
		end += fmt.Sprintf(" +%d more", more)
	}
	argv := strings.Join(in.Argv, " ")
	n := utf8.RuneCountInString(argv)
	left := func(tail string) int { return room(KindTests) - len(tail) - 2 }
	full := " (inferred from " + in.From + end
	base := " (inferred from " + path.Base(in.From) + end
	none := " (inferred" + end
	var tail string
	switch {
	case left(full) >= n:
		tail = full
	case left(base) >= n:
		tail = base
	case left(none) >= n:
		tail = none
	case left(base) >= floor:
		tail = base
	default:
		tail = none
	}
	return strconv.Quote(cut(argv, left(tail))) + tail
}

// count is n and noun, plural unless n is one.
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// specFact names each spec file that applies with its trust, a trusted or
// managed one with its digest's head, an untrusted one with what it holds
// back (heldBack) and, under the line, the verb that trusts it (withTrustNext),
// and how many files discovery refused.
func specFact(root string, sp *spec.Compiled) Fact {
	none := filepath.Join(root, ".claude", "rashomon", "spec.json")
	const noneText = "none (.claude/rashomon/spec.json)"
	if sp == nil || len(sp.Sources) == 0 && len(sp.Errors) == 0 {
		return newFact(KindSpec, noneText, none)
	}
	var parts, paths []string
	for i, s := range sp.Sources {
		part := rel(root, s.Path) + " " + string(s.Trust)
		if s.Trust == spec.Untrusted {
			part += untrustedText(sp, i, part)
		} else {
			part += " (" + s.Digest[:min(len(s.Digest), len("sha256:")+8)] + ")"
		}
		parts, paths = append(parts, part), append(paths, s.Path)
	}
	text := strings.Join(parts, ", ")
	if len(parts) == 0 {
		text, paths = noneText, []string{none}
	}
	if n := len(sp.Errors); n > 0 {
		text += " (" + count(n, "error") + ")"
	}
	return withTrustNext(newFact(KindSpec, text, strings.Join(paths, ", ")), sp)
}

// trustFact is the spec trust line (D173): the bindings file under storeRoot
// is spec.ErrBindingsUnsigned, written by something other than `rashomon
// spec trust`, so it binds nothing and a spec the user trusted reads
// untrusted until trusted again; since D173b that includes a file over its
// size limit, not its shape, or beside an unreadable key, which the verb
// replaces, while a file that cannot be read is not named. The file is read
// only when a source reads untrusted, as discovery reads it only for a
// repository spec; storeRoot ""
// has no file. Its Next is the trust verb by this binary's path (self, D189):
// run with no PATH, it trusts the spec nearest its working directory, and the
// spec line above names that spec's path.
func trustFact(storeRoot string, sp *spec.Compiled) (Fact, bool) {
	if storeRoot == "" || sp == nil || !slices.ContainsFunc(sp.Sources, func(s spec.Source) bool { return s.Trust == spec.Untrusted }) {
		return Fact{}, false
	}
	if _, err := spec.ReadBindings(spec.OSFS{}, storeRoot); !errors.Is(err, spec.ErrBindingsUnsigned) {
		return Fact{}, false
	}
	f := newFact(KindSpecTrust, "bindings file unsigned; re-trust from a terminal:", filepath.Join(storeRoot, spec.TrustFile))
	f.Next = trustNext()
	return f, true
}

// taskFact is the active task's goal, cut to its line. The task file sits
// beside the repository spec, else at the project root (spec.Discover).
func taskFact(root string, sp *spec.Compiled) Fact {
	path := filepath.Join(root, filepath.FromSlash(spec.TaskFile))
	if sp != nil {
		for _, s := range sp.Sources {
			if s.Trust != spec.Managed {
				path = filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(s.Path))), filepath.FromSlash(spec.TaskFile))
			}
		}
	}
	if sp == nil || sp.Task == nil {
		return newFact(KindTask, "none (task/current.json)", path)
	}
	// The goal is the repository's words, not rashomon's: the line says so,
	// and names the file it is in.
	const lead, tail = "from the repo: ", " (task/current.json)"
	goal := cut(strings.Join(strings.Fields(sp.Task.Goal), " "), room(KindTask)-len(lead)-len(tail)-2)
	return newFact(KindTask, lead+strconv.Quote(goal)+tail, path)
}

// packagesFact counts, in one walk, the directories holding the files of
// each language of reg whose manifest is in found (buildFact's, by the one
// test 1.0 gave go.mod), in reg's order; with none of them at the root it
// counts each language that takes a root holding no manifest as its own
// (bareTallies, row 4's rule), and with none of those, or none of their
// files found, it names the languages it looked for (BRIEF-BARE). GoDirs, Dirs and
// WalkCapped are the count of the language go.mod turns on, the one the
// first prompt's note reads. A directory the walk could not read makes each
// count one of at least, and the line says how many (card ROW14).
func (b *Brief) packagesFact(reg *lang.Registry, found []string) Fact {
	ts, names := tallies(reg, found)
	bare := len(ts) == 0
	if bare {
		ts = bareTallies(reg, b.Root)
	}
	if len(ts) == 0 {
		return notRead(b.Root, names)
	}
	_, capped, unreadable := walk(b.Root, ts, reg.UnwalkedMarkers(), time.Now)
	if bare && !slices.ContainsFunc(ts, func(t tally) bool { return len(t.dirs) > 0 }) {
		// A bare root holding no file of a language that takes it is not
		// read, as a root with no manifest was before BRIEF-BARE.
		return notRead(b.Root, names)
	}
	goTally := slices.IndexFunc(ts, func(t tally) bool { return slices.Contains(t.manifests, "go.mod") })
	if goTally >= 0 {
		for _, d := range ts[goTally].dirs {
			b.Dirs = append(b.Dirs, rel(b.Root, d))
		}
		slices.Sort(b.Dirs)
		b.GoDirs, b.WalkCapped = len(ts[goTally].dirs), capped
	}
	n := counted(reg, ts)
	if unreadable > 0 {
		// The line fits room(KindPackages), 68, so Render never cuts it,
		// while two languages are wired: under the MaxWalkEntries cap the
		// three counts have ten digits at most, as in "at least 333 Go and
		// 333 Python directories (capped; 1001 unreadable)". A third
		// language reopens the bound (card ROW14).
		return newFact(KindPackages, unreadText(n, capped, unreadable), b.Root)
	}
	if capped {
		return newFact(KindPackages, "at least "+n+" (walk capped)", b.Root)
	}
	return newFact(KindPackages, n+" (walk)", b.Root)
}
