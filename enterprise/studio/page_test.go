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
	chrome := os.Getenv("ALTRACE_CHROME")
	if chrome == "" {
		chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	}
	if _, err := os.Stat(chrome); err != nil {
		t.Skipf("no browser to render with: %v", err)
	}
	episodes, err := Sample()
	if err != nil {
		t.Fatal(err)
	}
	b, err := Page(episodes, false)
	if err != nil {
		t.Fatal(err)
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
