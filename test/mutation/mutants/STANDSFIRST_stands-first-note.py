# standsFirst's own filing of the turn's no-spec note (cmd/rashomon/preflight.go):
# a typed first request that names nothing, with nothing to give, is turned away
# there, and standsFirst files the note itself and marks the payload so the
# catch-up's noteTurnSpec does not discover a second time. The first row takes
# the filing out; the build still uses both directories, which is why it reads
# them into the blank identifier. The second leaves the mark off: a second
# filing writes the same note, so only the payload's flag shows it.
FILING = ("\thook.NoteSpecFound(st, p.SessionID, p.PromptID, p.CWD, projectDir, managedDir, sp)\n"
          "\tp.specNoted = true\n\treturn false\n")
m("a request with nothing to give files no no-spec note", "cmd/rashomon/preflight.go",
  FILING, "\t_, _ = projectDir, managedDir\n\tp.specNoted = true\n\treturn false\n",
  "TestStandsFirstFilesItsNoteAndSaysSo")
m("a request with nothing to give files its note and leaves the payload unmarked", "cmd/rashomon/preflight.go",
  FILING, "\thook.NoteSpecFound(st, p.SessionID, p.PromptID, p.CWD, projectDir, managedDir, sp)\n\treturn false\n",
  "TestStandsFirstFilesItsNoteAndSaysSo")
