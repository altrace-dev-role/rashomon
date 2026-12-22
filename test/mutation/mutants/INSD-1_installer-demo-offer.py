# INSD-1: the installer offers `rashomon demo` only when the rashomon it just
# placed lists the verb in its own usage text. install.sh on main is what
# everyone fetches, and RASHOMON_VERSION can name a release from before the
# verb, so a command the binary lacks must never be printed; and a binary that
# will not run must not stop an install that has already placed it.
# Each row below breaks one of those and names the test that must go red.
# INSD-1 is this file's own identity; it claims no PRD row.

# The installer offers demo to every release, as it would if it printed the
# line without asking the binary.
m('INSD-1 the installer offers demo without reading the usage text', 'install.sh',
  'if printf \'%s\\n\' "$HELP" | grep -q -E \'^ +rashomon demo( |$)\'; then DEMO=yes; fi\n',
  'DEMO=yes\n', 'TestInstall_AnOlderReleaseWithoutDemoOffersNothing')

# The installer never offers demo, even to a release that has it.
m('INSD-1 the installer never offers demo', 'install.sh',
  'if printf \'%s\\n\' "$HELP" | grep -q -E \'^ +rashomon demo( |$)\'; then DEMO=yes; fi\n',
  'if false; then DEMO=yes; fi\n', 'TestInstall_AReleaseWithDemoOffersIt')

# A binary that exits non-zero (help on stderr with status 2 in Go's flag
# package; a binary that will not run at all) ends the install under set -e.
m('INSD-1 a help run that exits non-zero stops the install', 'install.sh',
  'HELP=$("$INSTALL_DIR/rashomon" --help </dev/null 2>&1) || true\n',
  'HELP=$("$INSTALL_DIR/rashomon" --help </dev/null 2>&1)\n',
  'TestInstall_AnOlderReleaseWithoutDemoOffersNothing')

# The short list prints demo after watch instead of ahead of it.
m('INSD-1 the short list offers demo after watch', 'install.sh',
  '  say "Next:"\n'
  '  if [ "$DEMO" = yes ]; then\n'
  '    say "    rashomon demo           # see it catch a false claim; uses no tokens"\n'
  '  fi\n'
  '  say "    rashomon watch          # install the recorders into your Claude Code settings"\n',
  '  say "Next:"\n'
  '  say "    rashomon watch          # install the recorders into your Claude Code settings"\n'
  '  if [ "$DEMO" = yes ]; then\n'
  '    say "    rashomon demo           # see it catch a false claim; uses no tokens"\n'
  '  fi\n',
  'TestInstall_AReleaseWithDemoOffersIt')

# The long list, the one a person sees when the install directory is not on
# PATH and so the first thing they type is the binary's full path, leaves demo out.
m('INSD-1 the long list leaves demo out', 'install.sh',
  '  if [ "$DEMO" = yes ]; then\n'
  '    say "    ${RASHOMON_CMD} demo"\n'
  '    say "        # a recorded session where it catches a false claim; uses no tokens"\n'
  '    say ""\n'
  '  fi\n',
  '', 'TestInstall_AReleaseWithDemoOffersIt')
