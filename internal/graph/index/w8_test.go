package index

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// link makes name a symbolic link to target, and skips the test where the
// system makes none.
func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("no symbolic link here: %v", err)
	}
}

// TestW8_AListedPathThatIsALinkOutOfTheWorkspaceIsNotRead (W8-Audit-3 X15):
// the workspace file is one a commit can write, and so is a link beside it.
// A listed repository whose path is a link to a directory outside the
// workspace's, or whose index directory is one, is left out by its path and
// a reason that says nothing of what is there: its index is not read, so
// neither its ends nor the id it was written under reach this repository.
// Before, the index of whatever directory the link named was read, its ends
// joined under the listed id, or its own id echoed in the reason.
func TestW8_AListedPathThatIsALinkOutOfTheWorkspaceIsNotRead(t *testing.T) {
	const why = "its path leads out of the workspace's directory through a link"
	const secret = "host.example/secret/vault"
	for _, c := range []struct {
		name string
		rid  string // the id the directory outside is indexed under
		at   func(dir, outside string) (target, name string)
	}{
		{"the checkout is a link, its index another repository's", secret,
			func(dir, outside string) (string, string) { return outside, filepath.Join(dir, "api") }},
		{"the checkout is a link, its index under the listed id", apiRID,
			func(dir, outside string) (string, string) { return outside, filepath.Join(dir, "api") }},
		{"the index directory is a link", apiRID,
			func(dir, outside string) (string, string) {
				return filepath.Join(outside, ".rashomon"), filepath.Join(dir, "api", ".rashomon")
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			outside := t.TempDir()
			saved(t, filepath.Dir(outside), filepath.Base(outside), c.rid, "a1", readTS(t, filepath.Dir(outside), filepath.Base(outside), "a1", "svc/routes.ts", apiTS))
			dir := t.TempDir()
			put(t, filepath.Join(dir, "web", ".git", "config"), "[remote \"origin\"]\n\turl = https://host.example/org/web.git\n")
			put(t, filepath.Join(dir, filepath.FromSlash(WorkspaceFile)), declaring(compAPI))
			target, name := c.at(dir, outside)
			link(t, target, name)
			web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS)
			rev := graph.RevCommit(webCommit)
			left, err := joinWorkspace(web, filepath.Join(dir, "web"), webRID, rev)
			if err != nil {
				t.Fatal(err)
			}
			if want := []graph.LeftDir{{Path: "../api", Why: why}}; !slices.Equal(left, want) {
				t.Errorf("left %+v; want %+v", left, want)
			}
			if got := ends(web, rev, theRoute, graph.Exposes); len(got) != 0 {
				t.Errorf("the route has the exposers %v; want none read through the link", got)
			}
			for _, line := range records(web, rev) {
				if strings.Contains(line, "g:") || strings.Contains(line, secret) {
					t.Errorf("the store holds %q; want nothing of the directory outside", line)
				}
			}
		})
	}
}

// TestW8_AListedPathInsideTheWorkspaceIsRead (X15): what held lets through.
// A link that stays in the workspace's directory is the checkout it leads to,
// a path one level up is held in the directory above, and a checkout that is
// not there has no index, as before.
func TestW8_AListedPathInsideTheWorkspaceIsRead(t *testing.T) {
	t.Run("a link inside the workspace", func(t *testing.T) {
		dir := twoRepos(t, strings.Replace(declaring(compAPI), `"path": "api"`, `"path": "current"`, 1))
		saved(t, dir, "api", apiRID, "a1", readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS))
		link(t, "api", filepath.Join(dir, "current"))
		web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS)
		rev := joinWeb(t, dir, web)
		sameLines(t, "exposers", ends(web, rev, theRoute, graph.Exposes), []string{"g:" + apiRID + "#file:svc/routes.ts exposes"})
	})
	t.Run("a path one level up", func(t *testing.T) {
		dir := twoRepos(t, "")
		text := strings.NewReplacer(`"path": "api"`, `"path": "../api"`, `"path": "web"`, `"path": "."`).Replace(declaring(compAPI))
		put(t, filepath.Join(dir, "web", filepath.FromSlash(WorkspaceFile)), text)
		saved(t, dir, "api", apiRID, "a1", readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS))
		web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS)
		rev := joinWeb(t, dir, web)
		sameLines(t, "exposers", ends(web, rev, theRoute, graph.Exposes), []string{"g:" + apiRID + "#file:svc/routes.ts exposes"})
	})
	t.Run("held", func(t *testing.T) {
		// above holds the workspace's directory dir and the checkout sib
		// beside it; far is a directory neither holds.
		above, far := t.TempDir(), t.TempDir()
		dir := filepath.Join(above, "ws")
		put(t, filepath.Join(dir, "api", "a.txt"), "")
		put(t, filepath.Join(above, "sib", "a.txt"), "")
		link(t, far, filepath.Join(dir, "out"))
		link(t, filepath.Join(dir, "api"), filepath.Join(dir, "in"))
		link(t, filepath.Join(above, "sib"), filepath.Join(dir, "near"))
		for p, want := range map[string]bool{"api": true, "in": true, "missing": true, ".": true, "../sib": true, "..": true,
			"out/missing": true, "out": false, "near": false, "../ws/out": false} {
			if got, err := held(dir, p); got != want || err != nil {
				t.Errorf("held(%q) = %v, %v; want %v", p, got, err, want)
			}
		}
	})
}

// TestW9C_C3_APathThatDoesNotResolveIsNotCalledALinkOut (Wave IX C3): a
// listed checkout that cannot be searched, that is a link to itself or that is
// a file was left out as one that "leads out of the workspace's directory
// through a link", which sends the person after a link that is not there. It
// is left out still, with the system's own reason and no absolute path. Break:
// answer false for every error, and the reason is the link's; let the error
// through as held, and the index is read past it.
func TestW9C_C3_APathThatDoesNotResolveIsNotCalledALinkOut(t *testing.T) {
	for _, c := range []struct {
		name, reason string
		make         func(t *testing.T, api string)
	}{
		{"a directory that may not be searched", "permission denied", func(t *testing.T, api string) {
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("no directory here refuses a search")
			}
			put(t, filepath.Join(api, "a.txt"), "")
			if err := os.Chmod(api, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(api, 0o700) })
		}},
		{"a link to itself", "too many links", func(t *testing.T, api string) { link(t, "api", api) }},
		{"a file", "not a directory", func(t *testing.T, api string) {
			if runtime.GOOS == "windows" {
				t.Skip("windows says a path through a file is not there")
			}
			put(t, api, "")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			put(t, filepath.Join(dir, "web", ".git", "config"), "[remote \"origin\"]\n\turl = https://host.example/org/web.git\n")
			put(t, filepath.Join(dir, filepath.FromSlash(WorkspaceFile)), declaring(compAPI))
			c.make(t, filepath.Join(dir, "api"))
			if in, err := held(dir, "api"); in || err == nil {
				t.Fatalf("held = %v, %v; want not held, and why", in, err)
			}
			web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS)
			left, err := joinWorkspace(web, filepath.Join(dir, "web"), webRID, graph.RevCommit(webCommit))
			if err != nil || len(left) != 1 || left[0].Path != "../api" {
				t.Fatalf("left %+v, %v; want ../api alone", left, err)
			}
			if why := left[0].Why; !strings.HasPrefix(why, "its path does not resolve: ") || !strings.Contains(why, c.reason) || strings.Contains(why, dir) {
				t.Errorf("why = %q; want that it does not resolve, %q and no absolute path", why, c.reason)
			}
		})
	}
}
