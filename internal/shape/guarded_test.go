package shape

import (
	"strings"
	"testing"
)

// TestPG13_GuardedIsPastAnOrOfItsList: a command is Guarded where a || before
// it in its own list, or in the list of a group around it, may have skipped
// it. Each guarded command is written with a trailing !.
func TestPG13_GuardedIsPastAnOrOfItsList(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"a || b", "a b!"},
		{"a && b", "a b"},
		{"a | b", "a b"},
		{"! a || b", "a b!"},
		{"a || b && c", "a b! c!"},
		{"a || b | c", "a b! c!"},
		{"a || b; c", "a b! c"},
		{"a || b & c", "a b! c"},
		{"a || b\nc", "a b! c"},
		{"a ||\n b\nc", "a b! c"},
		{"a || { b; c; }; d", "a b! c! d"},
		{"a || (b $(x); c); d", "a b! c! d"},
		{"a || (b <(x); c); d", "a b! c! d"},
		{"a || ( b; (c || d); e ); f", "a b! c! d! e! f"},
		{"{ a || b; } && c", "a b! c"},
		{"(a || b) | c", "a b! c"},
		{"[[ a || b ]] && c", "test c"},
		{"[[ a || b ]]\nc", "test c"},
		{"if a || b; then c; fi; d", "a b! c d"},
		{"a || if b; then c; fi; d", "a b! c! d"},
		{"a || while b; do c; done && d", "a b! c! d!"},
		{"for i in 1 2; do a || b; done; c", "for a b! c"},
		{"a; case x in y) b;; esac; c", "a case c!"},
		{"a 'x || y'; b", "a b"},
		// A close that ends its line ends the list too.
		{"a || { b; }\nc", "a b! c"},
		{"a || if b; then c; fi\nd", "a b! c! d"},
		{"a || if b\nthen\nc\nfi\nd", "a b! c! d"},
		{"a || { { b; }\nc; }; d", "a b! c! d"},
		// A group the shell opens past a stage's first word.
		{"a || ( time { b; }; c ); d", "a time! c! d"},
		{"a || { time { b; }; c; }; d", "a time! c! d"},
		{"a || ( function f { b; }; c ); d", "a function! c! d"},
		{"a || { time { if b; then c; fi; }; d; }", "a time! c! d!"},
		// A close of another kind than the group's: the walk is lost.
		{"a || ( b; }; c", "a b! c!"},
		{"a || { b; fi; c; }; d", "a b! c! d!"},
	} {
		cmds, ok := Commands(c.line)
		var got []string
		for _, cmd := range cmds {
			w := cmd.Words[0]
			if cmd.Guarded {
				w += "!"
			}
			got = append(got, w)
		}
		if s := strings.Join(got, " "); !ok || s != c.want {
			t.Errorf("Commands(%q) = %q, %t; want %q", c.line, s, ok, c.want)
		}
	}
}
