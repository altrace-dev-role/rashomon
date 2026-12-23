package episode

import "github.com/altrace-dev-role/rashomon/internal/trace"

// External is whether k is the key of a failure a session cannot lay on the
// agent: an act failure of a tool an external server provides
// (trace.ActExternal). Two things keep it out of the agent's mistakes.
//
// The key of such an act holds its class and no more (sigOf), so it names
// neither the tool nor the server. Every later call to any external tool is
// then the same kind of act run again (rerun), which is all an act failure
// needs, and a lesson of the key fits every external tool there is.
//
// And a session does not say whose failure it was: a server that is down
// fails the call whatever the agent sent. Such an act has no command, so its
// episodes carry no resolution words either, and a gate that reads agreement
// on the resolution reads them as all agreeing.
//
// The rule reads the kind and the class, never the tool's name or a word it
// printed, so it holds for any agent and any server. A refused external call
// is still a correction and one repeated unchanged is still a retry loop:
// both are what the agent did, whoever provides the tool.
func (k Key) External() bool { return k.Kind == ActFailure && k.Act.Class == trace.ActExternal }

// Split is Detect with the episodes it leaves out: own are the agent's
// mistakes, as Detect returns them, and external the failures of external
// tools (Key.External), one per run of failures, each in step order. A
// reader counts external apart and makes no lesson of it.
func Split(steps []trace.Step, o Options) (own, external []Episode) {
	s := view(steps, o.Root)
	for _, e := range failures(s, o.Baseline) {
		if e.Key.External() {
			external = append(external, e)
			continue
		}
		own = append(own, e)
	}
	own = append(own, corrections(s, o.Pushback)...)
	own = append(own, reverts(s)...)
	own = append(own, loops(s, o.Baseline)...)
	sortEpisodes(own)
	sortEpisodes(external)
	return own, external
}
