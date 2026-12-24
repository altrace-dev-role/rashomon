package index

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
)

// TestCONTRACT1_TheJoinedBriefNamesTheOtherRepositorysEnd: over two
// repositories a workspace declares, the brief for a request in web names
// the code in api at the other end of what web's code publishes and of
// what it calls: the subscriber of its event under the declared broker,
// and the file that serves the route under the declared component, each
// by its name there and "in repo 'org/api'". Without the workspace file the same
// request names nothing of api: the join is the only road.
func TestCONTRACT1_TheJoinedBriefNamesTheOtherRepositorysEnd(t *testing.T) {
	const (
		broker   = `"broker:bus": {"in": [{"repo": "` + apiRID + `"}, {"repo": "` + webRID + `"}]}`
		listener = "export function listen() {\n  bus.subscribe('user.created', f)\n}\n"
		sender   = "export function publishUserCreated(u) {\n  bus.publish('user.created', u)\n}\n"
	)
	for _, c := range []struct {
		name, declared, api, apiRel, web, prompt string
		want                                     []string
	}{
		{"an event", declaring(broker), listener, "svc/listen.ts", sender,
			"change publishUserCreated so the user.created event carries the plan",
			[]string{"event 'user.created' is published by 'ev.publishUserCreated'", "is subscribed to by 'listen.listen' in repo 'org/api'"}},
		{"a route", declaring(compAPI), apiTS, "svc/routes.ts", webTS,
			"change enter so the login request carries the device id",
			[]string{"route 'POST /v1/login' is exposed by 'svc/routes.ts' in repo 'org/api'", "is consumed by 'ev.enter'"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			brief := func(declared string) string {
				t.Helper()
				dir := twoRepos(t, declared)
				saved(t, dir, "api", apiRID, "a1", readTS(t, dir, "api", "a1", c.apiRel, c.api))
				web := readTS(t, dir, "web", webCommit, "app/ev.ts", c.web)
				rev := graph.RevCommit(webCommit)
				if declared != "" {
					rev = joinWeb(t, dir, web)
				}
				return engine.Build(web, rev, c.prompt, engine.Options{}).Text()
			}
			text := brief(c.declared)
			for _, w := range c.want {
				if !strings.Contains(text, w) {
					t.Errorf("the brief does not say %q:\n%s", w, text)
				}
			}
			if strings.Contains(text, "host.example") {
				t.Errorf("the brief names the host:\n%s", text)
			}
			if alone := brief(""); strings.Contains(alone, "org/api") {
				t.Errorf("with no workspace the brief names the other repository:\n%s", alone)
			}
		})
	}
}
