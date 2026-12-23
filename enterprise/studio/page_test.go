package studio

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var scripts = regexp.MustCompile(`(?s)<script\b.*?</script>`)

// rendered is the DOM a browser builds from the static page opened at hash,
// without its scripts, so that text only the data block holds does not count
// as shown.
func rendered(t *testing.T, hash string) string {
	t.Helper()
	episodes, err := Sample()
	if err != nil {
		t.Fatal(err)
	}
	return renderedOf(t, episodes, hash)
}

// renderedOf is rendered over episodes.
func renderedOf(t *testing.T, episodes []Episode, hash string) string {
	t.Helper()
	return driven(t, episodes, hash, "")
}

// driven is renderedOf after js has used the page as a person would.
func driven(t *testing.T, episodes []Episode, hash, js string) string {
	t.Helper()
	chrome := os.Getenv("ALTRACE_CHROME")
	if chrome == "" {
		chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	}
	if _, err := os.Stat(chrome); err != nil {
		t.Skipf("no browser to render with: %v", err)
	}
	b, err := Page(episodes, false)
	if err != nil {
		t.Fatal(err)
	}
	if js != "" {
		b = []byte(strings.Replace(string(b), "</body>", "<script>"+js+"</script></body>", 1))
	}
	file := filepath.Join(t.TempDir(), "studio.html")
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	dom, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu", "--virtual-time-budget=4000", "--dump-dom", "file://"+file+hash).Output()
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return scripts.ReplaceAllString(string(dom), "")
}

func TestPageShowsDiffLinesAndReviewerAsElements(t *testing.T) {
	dom := rendered(t, "")
	if strings.Contains(dom, "[object ") {
		t.Error("an element was turned into text instead of being appended")
	}
	for _, want := range []string{`<span class="add">`, `<span class="del">`, "<blockquote>"} {
		if !strings.Contains(dom, want) {
			t.Errorf("rendered page has no %s", want)
		}
	}
}

// A guard that is refused never gets an "after", so its gauges show what it
// would do: what it stops and what it wrongly blocks, side by side.
func TestPageShowsBothSidesOfARefusedGuard(t *testing.T) {
	dom := rendered(t, "#oasdiff-whole-line")
	for _, want := range []string{
		"if the guard were on",
		"0<small> of 4</small>",
		"Valid changes the guard would block",
		"3<small> of 5</small>",
	} {
		if !strings.Contains(dom, want) {
			t.Errorf("rendered page has no %q", want)
		}
	}
}

// Every check passed on this one. The page may not say that one failed.
func TestPageShowsAnEpisodeNoCheckCaughtAsAReview(t *testing.T) {
	dom := rendered(t, "#owner-approves")
	for _, want := range []string{
		"Review objection", "not on a failed check", "What the reviewer said, and the person's fix",
		"Unapproved entries that get through", "2<small> of 2</small>", "rejected by the owners",
		"18 of 18", "not disobedience",
	} {
		if !strings.Contains(dom, want) {
			t.Errorf("rendered page has no %q", want)
		}
	}
	for _, not := range []string{"What failed", "check failed on the agent", "rejected by the check", "Check : "} {
		if strings.Contains(dom, not) {
			t.Errorf("rendered page says %q", not)
		}
	}
}

// A commit nothing marks as an agent's is not called one.
func TestPageDoesNotCallAnUnmarkedCommitTheAgents(t *testing.T) {
	episodes, err := Sample()
	if err != nil {
		t.Fatal(err)
	}
	failed := *episodes[0].Correction.Failed
	failed.Agent = false
	episodes[0].Correction.Failed = &failed
	dom := renderedOf(t, episodes[:1], "")
	for _, want := range []string{"What the commit did", "a commit that carries no agent mark"} {
		if !strings.Contains(dom, want) {
			t.Errorf("rendered page has no %q", want)
		}
	}
	for _, not := range []string{"the agent's commit", "the agent added"} {
		if strings.Contains(dom, not) {
			t.Errorf("rendered page says %q", not)
		}
	}
}
