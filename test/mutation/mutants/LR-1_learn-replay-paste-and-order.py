# LR-1: `rashomon learn replay --label` prints a command the person pastes. LR
# is not a row prefix, so the file claims no row (sweep.py ROW_PREFIXES). Each
# break undoes one promise: the name in the pasted line is read by a shell as one
# word, and the line above it still names the file as given.
C = "cmd/rashomon/learn_replay.go"
P = "len(rows), o.label, install.ShellQuote(o.label))"
INSTALL = '\t"github.com/altrace-dev-role/rashomon/internal/install"\n'

# The pasted line (LR1a).
m("LR-1 the score command names the file unquoted", C, P, "len(rows), o.label, o.label)", "TestLR1a_")
IMPORTS["LR-1 the score command names the file unquoted"] = (C, INSTALL, "")
m("LR-1 the score command quotes the name as a Go string, not as a shell word", C, P, "len(rows), o.label, strconv.Quote(o.label))", "TestLR1a_")
IMPORTS["LR-1 the score command quotes the name as a Go string, not as a shell word"] = (C, INSTALL, "")
m("LR-1 the wrote line is quoted too", C, P, "len(rows), install.ShellQuote(o.label), install.ShellQuote(o.label))", "TestLR1a_")
m("LR-1 the two names are swapped", C, P, "len(rows), install.ShellQuote(o.label), o.label)", "TestLR1a_")
