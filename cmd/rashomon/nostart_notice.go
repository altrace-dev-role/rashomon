package main

import (
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// noStartNotice is the prompt's user-only line for a session whose start
// rashomon did not see on a machine that has not agreed to notes: with no
// agreement on file every note to the agent is held, and the person was told
// nothing of why. Plugin enable is that route's act of agreement, written
// at the session's start (pluginConsent), so a plugin turned on inside a
// running session never reached it. Two lines of fixed words, joined by a
// newline like every other notice; neither names an actor, a path or a
// version.
const noStartNotice = "rashomon: it did not see this session start, so notes to the agent are off.\n" +
	"If you just turned the plugin on, start claude again. Shown once per session."

// noStartDue reports whether the session may owe the person noStartNotice:
// the three conditions under which the plugin's start would have recorded the
// agreement had it fired, and did not.
//
//  1. No agreement to notes is on file (the same comparison hook.consented
//     makes; a marker that cannot be read is 0, which is none).
//  2. The session has no fired-SessionStart marker. A session whose start was
//     seen, whatever it recorded, is not this case.
//  3. This invocation is the plugin's own entry (briefFromPlugin), the only
//     route whose start records an agreement. A settings entry's person
//     agreed at the consent screen, and a gap there is another matter.
//
// The checks run cheapest first, so the common prompt (agreed) leaves after
// one small read; the last reads the plugin's files. An error reading the
// start marker is no evidence it is absent, so it prints nothing. Whether the
// line is owed this prompt is the notice marker's to say (takeNoStart).
func noStartDue(st *store.Store, root, session string, args []string) bool {
	if n, _ := store.SteerDisclosureMarker(root); n >= steer.DisclosureVersion {
		return false
	}
	if fired, err := st.Fired(session, install.EventSessionStart); err != nil || fired {
		return false
	}
	return briefFromPlugin(args)
}
