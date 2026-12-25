package shape

import (
	"path"
	"strings"
)

// The words of cp, mv and install that say where the stage writes, and zsh's
// reading of an output redirection's word (rules version 37). They stand apart
// from writetargets.go, which holds the walk that calls them (Law 10).

// copyOption is what one option word of cp, mv or install says of where its
// stage writes.
type copyOption struct {
	// dir: -t or --target-directory, the directory each source is written
	// into, and off where in the word it starts, 0 where it is the next word.
	dir bool
	off int
	// value: the next word is the option's value, and no operand.
	value bool
	// unsure: the stage may write what no word names. A recursive copy (-r,
	// -R, -a, --recursive, --archive) writes every file under its source; -S
	// takes its suffix as the next word in GNU's tools and none in BSD's
	// install, so the operands after it are one of two lists.
	unsure bool
}

// copyValues are the long options of cp, mv and install that take the next
// word as their value where no `=` gives it in the word.
var copyValues = []string{"--mode", "--owner", "--group", "--suffix", "--strip-program"}

// copyOptionOf reads text, an option word of name's stage: a long option, or
// a cluster of letters, which is read to the first letter that takes the rest
// of the word as its value. `-rt dir`, `-vt dir` and `-Dt dir` end in -t, whose
// directory is the next word, and `-rtdir` holds it. install's -m, -o and -g
// take a value in GNU's and in BSD's, so `install a b -m 755` copies to b. A
// letter this does not know is passed over: the over-claim is a letter of a
// value read as a flag, which names the last operand as before.
func copyOptionOf(name, text string) (o copyOption) {
	if strings.HasPrefix(text, "--") {
		switch word, _, glued := strings.Cut(text, "="); {
		case word == "--target-directory" && glued:
			o.dir, o.off = true, len(word)+1
		case word == "--target-directory":
			o.dir, o.value = true, true
		case word == "--recursive" || word == "--archive":
			o.unsure = true
		case !glued && onExact(word, copyValues):
			o.value = true
		}
		return o
	}
	for k := 1; k < len(text); k++ {
		last := k+1 == len(text)
		switch c := text[k]; {
		case c == 't' && last:
			o.dir, o.value = true, true
			return o
		case c == 't':
			o.dir, o.off = true, k+1
			return o
		case c == 'r' || c == 'R' || c == 'a':
			o.unsure = true
		case c == 'S':
			o.value, o.unsure = last, o.unsure || last
			return o
		case name == "install" && (c == 'm' || c == 'o' || c == 'g'):
			o.value = last
			return o
		}
	}
	return o
}

// place reads ahead, for the cp, mv or install at at, where its stage writes
// (destination), and leaves the list incomplete where a word of the stage
// says it may write what no word names (copyOption.unsure).
func (o *operands) place(at int) {
	var unsure bool
	o.dest, o.off, o.dir, unsure = destination(o.name, o.w.toks, at, o.e)
	if unsure {
		o.w.complete = false
	}
}

// placed reads the argument word at j of a cp, mv or install stage. Without
// -t the destination's own word is the one target. With it the destination is
// known to be a directory, so each source operand is written into it (into),
// and the options and their values, the directory's word among them, are
// passed over as destination passed over them.
func (o *operands) placed(j int) {
	t := o.w.toks[j]
	switch {
	case !o.dir:
		if j == o.dest {
			o.target(t, t.text)
		}
	case o.value:
		o.value = false
	case !o.ended && t.text == "--":
		o.ended = true
	case !o.ended && len(t.text) > 1 && t.text[0] == '-':
		o.value = copyOptionOf(o.name, t.text).value
	default:
		o.into(t)
	}
}

// into names the file the source operand src is written as in -t's directory:
// the directory joined with the source's last element, `cp -t out a/b.go`
// writing out/b.go. A directory or a source that names no one path -- an
// expansion, a glob, a tilde, a source that is itself a directory (`.`, `..`,
// a trailing `/`), `-`, an empty word -- leaves the list incomplete: the
// joined word is read as any target is (name), and what joining would hide
// is read here.
func (o *operands) into(src token) {
	dir := o.w.toks[o.dest]
	base := path.Base(src.text)
	if dir.opaque || dir.ticks > 0 || len(dir.text) <= o.off || src.text == "" || src.text == "-" ||
		strings.HasSuffix(src.text, "/") || base == "." || base == ".." {
		o.w.complete = false
		return
	}
	o.target(src, path.Join(dir.text[o.off:], base))
}

// positional reports an operand rule that reads a word by its place among the
// stage's operands: the destination is the last, sed's script and perl's
// program file the first. A word that is an operand in one shell and a
// redirection's target in another moves every place after it.
func positional(rule int) bool {
	return rule == ruleLast || rule == ruleSed || rule == rulePerl
}

// bang names zsh's target of the output redirection whose word is toks[k], in
// the stage that ends at e, and reports whether it is another word of the
// stage than bash's. zsh reads a `!` that stands against the operator, with no
// blank between them and no quote, as part of the operator (`>!`, `>>!`,
// `>&!`: write over a file noclobber would keep), so `cmd >! out.log` writes
// out.log there and a file named ! in bash, and `cmd >!out.log` writes
// out.log there and !out.log in bash. The walk has named bash's; this names
// zsh's too, so the list holds the write under either shell, and macOS's
// shell is zsh. Where zsh's target is the next word, bash reads that word as
// an argument, which the caller's operand rule may read by its place
// (positional). A word after it that is an fd prefix is no target in zsh
// either. words.go's refusal of a leading `>! f cmd` is the program search's
// and stands as it was.
func (w *targetWalk) bang(k, e int) (next bool) {
	t := w.toks[k]
	if !t.glued || t.opaque || t.quotedAt == 0 || !strings.HasPrefix(t.text, "!") {
		return false
	}
	if len(t.text) > 1 {
		w.name(t, t.text[1:])
		return false
	}
	if k+1 >= e || w.toks[k+1].meta || fdPrefix(w.toks, k+1, e) {
		return false
	}
	w.name(w.toks[k+1], w.toks[k+1].text)
	return true
}
