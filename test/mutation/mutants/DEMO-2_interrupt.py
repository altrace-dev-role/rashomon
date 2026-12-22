# DEMO-2: an interrupt (SIGINT, SIGHUP or SIGTERM) to `rashomon demo` removes
# its scratch directory, prints nothing on stdout, says on stderr what stopped
# it and that the directory was removed, and exits 1. The watch the demo
# replays must not take the signal itself: its gate ended the process before
# hold, skipping the removal, and from hold on kept the signal and failed,
# putting watch's install screen into the demo's error. A directory the demo
# cannot remove is said on every path, and never said removed.
# Each row below breaks one of those and names the test that must go red.
# DEMO-2 is this file's own identity; it claims no PRD row.

# watch's gate takes the signals under the demo as well, and its exit before
# hold skips the demo's removal (the rows "while watch plans").
m('DEMO-2 watch takes the signals under demo', 'cmd/rashomon/signals.go',
  '\tif !demoOwnsSignals.Load() {\n',
  '\tif true {\n', 'TestDEMO2_AnInterrupt')

# The demo never takes the signals, so nothing it does answers one. The
# signal list stays named so that syscall is still used and the build holds.
m('DEMO-2 the demo takes no signal', 'cmd/rashomon/demo.go',
  '\tsignal.Notify(sigs.ch, os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)\n',
  '\t_ = []os.Signal{os.Interrupt, syscall.SIGHUP, syscall.SIGTERM}\n', 'TestDEMO2_AnInterrupt')

# Entries keep running after the signal: the replay held at the first
# PreToolUse then hangs at every later one (the row "stops at the next step").
m('DEMO-2 entries run on after a signal', 'cmd/rashomon/demo_replay.go',
  '\tif d.stop() {\n\t\treturn ""\n\t}\n',
  '', 'TestDEMO2_AnInterrupt')

# A signal during the last entry is never asked about, and the screen prints
# (the row "during the last entry").
m('DEMO-2 a signal after the last step is dropped', 'cmd/rashomon/demo_replay.go',
  '\td.stop()\n',
  '', 'TestDEMO2_AnInterrupt')

# A directory the demo cannot remove is said only when nothing else failed,
# so an interrupted demo calls it removed (the row "a directory it cannot
# remove is said").
m('DEMO-2 a failed removal is dropped after a signal', 'cmd/rashomon/demo.go',
  '\t\tcase rerr != nil:\n',
  '\t\tcase rerr != nil && err == nil:\n', 'TestDEMO2_AnInterrupt')

# The interrupt is said without the removal.
m('DEMO-2 the removal is not said', 'cmd/rashomon/demo.go',
  '\t\t\terr = fmt.Errorf("%w; the scratch directory was removed", err)\n',
  '', 'TestDEMO2_AnInterrupt')
