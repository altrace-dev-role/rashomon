# The origin's url is read from .git/config as git's own parser reads it
# (internal/baseline/gitconfig.go, configValueCut): section and variable names
# fold case and a quoted subsection keeps it, the dotted [remote.origin] form
# names the same section, an unquoted ; or # starts a comment, quotes go and
# \" \\ \t \n \b are read, unquoted whitespace at either end goes, a trailing
# \ (before LF or CRLF) joins the next line, the last value wins, a leading
# byte order mark is skipped, and a text git refuses (bad header, a name that
# starts with no letter, an unknown escape, an open quote) gives no origin.
# Each row breaks one of those; TestOriginURL_ReadsTheConfigAsGitDoes holds
# each against the value git 2.43 prints for the same file.
G = "internal/baseline/gitconfig.go"
T = "^TestOriginURL_ReadsTheConfigAsGitDoes$"

m("RID-GC a section name keeps its case", G,
  "\t\tb.WriteByte(asciiLower(c))\n", "\t\tb.WriteByte(c)\n", T)
m("RID-GC a variable name's first letter keeps its case", G,
  "\tb := []byte{asciiLower(first)}\n", "\tb := []byte{first}\n", T)
m("RID-GC a variable name's later letters keep their case", G,
  "\t\tb = append(b, asciiLower(c))\n", "\t\tb = append(b, c)\n", T)
m("RID-GC a subsection is lowered", G,
  "\t\t}\n\t\tb = append(b, c)\n\t}\n}\n\n// variable is", "\t\t}\n\t\tb = append(b, asciiLower(c))\n\t}\n}\n\n// variable is", T)
m("RID-GC the dotted section form is refused", G,
  "\t\tcase !isKeyChar(c) && c != '.':\n", "\t\tcase !isKeyChar(c):\n", T)
m("RID-GC a space before the header's ] is read", G,
  "\t\t\treturn string(b), r.next() == ']'\n", "\t\t\treturn string(b), r.next() == ']' || true\n", T)
m("RID-GC a refused header is read past", G,
  "\t\t\tif !ok {\n\t\t\t\treturn \"\", false, false\n\t\t\t}\n\t\t\tsection = s\n", "\t\t\t_ = ok\n\t\t\tsection = s\n", T)
m("RID-GC a refused value is read past", G,
  "\t\t\tif !ok {\n\t\t\t\treturn \"\", false, false\n\t\t\t}\n\t\t\tif section", "\t\t\t_ = ok\n\t\t\tif section", T)
m("RID-GC a line that starts with no letter is skipped", G,
  "\t\tdefault:\n\t\t\treturn \"\", false, false\n\t\t}\n\t}\n}\n", "\t\tdefault:\n\t\t}\n\t}\n}\n", T)
m("RID-GC the first value wins", G,
  "\t\t\tif section+\".\"+key == name {\n", "\t\t\tif section+\".\"+key == name && !found {\n", T)
m("RID-GC a variable with no = is refused", G,
  "\tcase '\\n':\n\t\treturn string(b), \"\", true\n", "\tcase '\\n':\n\t\treturn string(b), \"\", false\n", T)
m("RID-GC a ; or # after the value is kept", G,
  "\t\tcase !quote && (c == ';' || c == '#'):\n", "\t\tcase false && !quote && (c == ';' || c == '#'):\n", T)
m("RID-GC a # after the value is kept", G,
  "\t\tcase !quote && (c == ';' || c == '#'):\n", "\t\tcase !quote && (c == ';'):\n", T)
m("RID-GC a quote is kept in the value", G,
  "\t\t\tquote = !quote\n\t\t\tcontinue\n", "\t\t\tquote = !quote\n", T)
m("RID-GC an open quote is read", G,
  "\t\t\tif quote {\n\t\t\t\treturn \"\", false\n", "\t\t\tif quote && false {\n\t\t\t\treturn \"\", false\n", T)
m("RID-GC a trailing \\ does not join the next line", G,
  "\t\t\tcase '\\n':\n\t\t\t\tcontinue\n", "\t\t\tcase '\\n':\n", T)
m("RID-GC \\t is kept as t", G,
  "\t\t\t\tc = '\\t'\n", "\t\t\t\tc = 't'\n", T)
m("RID-GC \\b is kept as b", G,
  "\t\t\t\tc = '\\b'\n", "\t\t\t\tc = 'b'\n", T)
m("RID-GC \\n is kept as n", G,
  "\t\t\t\tc = '\\n'\n", "\t\t\t\tc = 'n'\n", T)
m("RID-GC an escaped quote or backslash is refused", G,
  "\t\t\tcase '\\\\', '\"':\n", "\t\t\tcase 0:\n", T)
m("RID-GC an unknown escape is read", G,
  "\t\t\tdefault:\n\t\t\t\treturn \"\", false\n", "\t\t\tdefault:\n", T)
m("RID-GC unquoted whitespace at the end stays", G,
  "\t\t\tif trim > 0 {\n", "\t\t\tif trim > 0 && false {\n", T)
m("RID-GC unquoted whitespace at the start stays", G,
  "\t\t\tif len(b) > 0 {\n", "\t\t\tif len(b) > 0 || true {\n", T)
m("RID-GC a CRLF is two bytes", G,
  "\tif c == '\\r' && r.i < len(r.s) && r.s[r.i] == '\\n' {\n", "\tif false && c == '\\r' && r.i < len(r.s) && r.s[r.i] == '\\n' {\n", T)
m("RID-GC a byte order mark is read as text", G,
  "strings.TrimPrefix(text, \"\\xef\\xbb\\xbf\")", "strings.TrimPrefix(text, \"\")", T)

# A hand-written url whose user name or password holds an unquoted ; or #
# is cut there by git, and the part kept would put the secret's first bytes
# in the id: an @ in the comment cut from the origin's value is no origin
# (repoid.go, originURL; gitconfig.go, configValueCut). A comment with no @
# is cut and the url read, and the @ of an earlier value's comment refuses
# nothing once a later value replaces it.
R = "internal/baseline/repoid.go"
AT = "^TestRepoID_ACutCommentWithAnAtIsNoOrigin$|^TestNormalizeOrigin_KeepsNoUserPart$"
m("RID-GC an @ in a cut comment is read past", R,
  "\tif cutAt {\n", "\tif cutAt && false {\n", AT)
m("RID-GC a cut comment's @ is not looked for", G,
  "\t\t\tr.cutAt = r.cutAt || c == '@'\n", "\t\t\tr.cutAt = r.cutAt || c == '@' && false\n", AT)
m("RID-GC any cut comment refuses the origin", G,
  "\t\t\tr.cutAt = r.cutAt || c == '@'\n", "\t\t\tr.cutAt = r.cutAt || c == '@' || true\n", AT)
m("RID-GC an earlier value's cut @ outlives it", G,
  "\tr.cutAt = false\n", "", AT)
