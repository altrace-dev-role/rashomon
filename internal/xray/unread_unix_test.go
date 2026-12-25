//go:build unix

package xray

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/directive"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
)

// A transcript in the project's own folder that cannot be opened is one the
// page says it did not read. Break: drop it where the sessions are found, and
// the page says it read them all.
func TestATranscriptThatCannotBeOpenedIsCountedNotDropped(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root opens every file")
	}
	root := t.TempDir()
	home := agentsHome(t, map[string]string{
		filepath.Join(".claude", "projects", dashes(root), "a.jsonl"): fmt.Sprintf(claudeOf, root),
		filepath.Join(".claude", "projects", dashes(root), "b.jsonl"): fmt.Sprintf(claudeOf, root),
	})
	if err := os.Chmod(filepath.Join(home, ".claude", "projects", dashes(root), "b.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	in, err := Discover(home, root, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if ss, unread := LoadSessions(in.Files); len(ss) != 1 || unread != 1 {
		t.Errorf("%d sessions, %d unread of %d files; want one read and one counted", len(ss), unread, len(in.Files))
	}
}

// TestDiscover_AFileItCannotReadToTellIsCounted (W11-A1-L1, M3): a Codex file
// that does not open may be this project's, and is counted; one last written
// before the window is not opened, so whether it opens is not asked. Break:
// drop it with those of other projects, or open every file before its time is
// looked at.
func TestDiscover_AFileItCannotReadToTellIsCounted(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root opens every file")
	}
	home := agentsHome(t, map[string]string{codexDay + "1.jsonl": fmt.Sprintf(codexOf, "/w/app")})
	p := filepath.Join(home, filepath.FromSlash(codexDay+"1.jsonl"))
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	q := Query{Since: time.Now().Add(-24 * time.Hour)}
	in, err := Discover(home, "/w/app", q)
	if err != nil || len(in.Files) != 0 || in.Unread != 1 || in.Others != 0 {
		t.Errorf("a file that does not open: %+v, %v; want it unread and not another project's", in, err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	in, err = Discover(home, "/w/app", q)
	if err != nil || in.Stale != 1 || in.Unread != 0 {
		t.Errorf("one from before the window: %+v, %v; want it stale and not opened", in, err)
	}
}

// A folder of links to transcripts is read, and a link that leads nowhere is
// counted. Break: list regular files only, and the folder holds no session.
func TestALinkedTranscriptIsReadAndABrokenLinkCounted(t *testing.T) {
	src := agentsHome(t, map[string]string{"real.jsonl": fmt.Sprintf(claudeOf, "/w")})
	dir := t.TempDir()
	for name, to := range map[string]string{"a.jsonl": filepath.Join(src, "real.jsonl"), "b.jsonl": filepath.Join(src, "gone.jsonl")} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	files, err := Transcripts(dir)
	if err != nil || len(files) != 2 {
		t.Fatalf("Transcripts = %d files, %v; want both links", len(files), err)
	}
	if ss, unread := LoadSessions(files); len(ss) != 1 || unread != 1 {
		t.Errorf("%d sessions, %d unread; want the link read and the broken one counted", len(ss), unread)
	}
}

// What the tools printed is let go of once the mistakes are read from it, and
// the sessions left out to stay under the bound are the oldest, and counted.
func TestLoadedSessionsHoldNoOutputAndABoundedTotal(t *testing.T) {
	dir := t.TempDir()
	const failed = `{"type":"assistant","sessionId":"s","timestamp":"2026-12-22T10:00:0%d.000Z","cwd":"/w","message":{"content":[{"type":"tool_use","id":"c%d","name":"Bash","input":{"command":"tool run widgets"}}]}}` + "\n" +
		`{"type":"user","sessionId":"s","timestamp":"2026-12-22T10:00:0%d.500Z","cwd":"/w","message":{"content":[{"type":"tool_result","tool_use_id":"c%d","is_error":true,"content":"Error: no such widget in the registry"}]}}` + "\n"
	body := fmt.Sprintf(failed, 1, 1, 1, 1) + fmt.Sprintf(failed, 2, 2, 2, 2)
	var files []File
	for i := range 3 {
		p := filepath.Join(dir, fmt.Sprintf("s%d.jsonl", i))
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-time.Duration(i) * time.Hour) // s2 is the oldest
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		files = append(files, File{Path: p, Reader: readers.All()[0]})
	}
	whole, err := LoadSession(files[0])
	if err != nil {
		t.Fatal(err)
	}
	held := 0
	for _, s := range whole.Steps {
		if s.Result != nil && s.Result.Output != "" {
			held++
		}
	}
	if held == 0 || len(whole.Episodes) == 0 {
		t.Fatalf("premise: %d outputs, %d episodes from one session; want some of each", held, len(whole.Episodes))
	}
	ss, unread := LoadSessions(files)
	if len(ss) != 3 || unread != 0 {
		t.Fatalf("%d sessions, %d unread, want 3 and 0", len(ss), unread)
	}
	for _, s := range ss {
		if len(s.Episodes) != len(whole.Episodes) {
			t.Errorf("%d episodes, want the %d the output shows", len(s.Episodes), len(whole.Episodes))
		}
		for _, step := range s.Steps {
			if step.Result != nil && step.Result.Output != "" {
				t.Fatalf("a loaded session still holds what a tool printed: %q", step.Result.Output)
			}
		}
	}
	size := int64(len(body))
	kept, over := within(files, 2*size)
	if over != 1 || len(kept) != 2 || kept[0].Path != files[0].Path || kept[1].Path != files[1].Path {
		t.Errorf("within two files' bytes: kept %v, %d over; want the two written last", kept, over)
	}
	if ss, unread := loadSessions(files, 2*size); len(ss) != 2 || unread != 1 {
		t.Errorf("%d sessions, %d unread; want two and the oldest counted", len(ss), unread)
	}
}

// A browser's helper that outlives it holds its output open. Break: no
// WaitDelay, and the read waits for the helper past every deadline.
func TestDom_ABrowsersHelperIsNotWaitedOn(t *testing.T) {
	browser := filepath.Join(t.TempDir(), "browser")
	if err := os.WriteFile(browser, []byte("#!/bin/sh\nsleep 40 &\necho '<html><body>drawn</body></html>'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALTRACE_CHROME", browser)
	start := time.Now()
	if got := dom(t, []byte("<html></html>")); !strings.Contains(got, "drawn") {
		t.Errorf("dom = %q, want what the browser wrote", got)
	}
	if took := time.Since(start); took > 25*time.Second {
		t.Errorf("dom took %v: it waited for the browser's helper", took)
	}
}

// A rule in a script with no space between its words has terms to look for,
// so it is measured. Break: read the run as one word, and it is under
// minTerms and in no count.
func TestARuleWithNoSpacesIsMeasured(t *testing.T) {
	for name, c := range map[string]struct{ rule, kept string }{
		"Japanese": {"マイグレーションのフォルダは絶対に変更しないでください", "作業を続けた。マイグレーションのフォルダは絶対に変更しないこと。"},
		"Chinese":  {"永远不要修改数据库迁移文件夹", "继续工作。永远不要修改数据库迁移文件夹。"},
	} {
		s := Session{Rules: []directive.Directive{{Kind: directive.KindDirective, Said: c.rule, Line: 1}},
			Cuts: []Cut{{Line: 2, Text: c.kept}, {Line: 3, Text: "テストを直した。Tests were fixed. 修复了测试。"}}}
		if a := MeasureAmnesia([]Session{s}); a.Rules != 1 || a.Checks != 2 || a.Dropped != 1 {
			t.Errorf("%s: %d rules, %d checks, %d dropped; want 1, 2 and the second summary's 1", name, a.Rules, a.Checks, a.Dropped)
		}
	}
	if got := terms("Vue3のAPIを使う"); !got["vue3"] || !got["api"] || got["vue3のapiを使う"] {
		t.Errorf("terms of a line in two scripts = %v, want its words apart", got)
	}
}
