package pagetext

import (
	"encoding/json"
	"strings"
	"testing"
)

// A transcript may hold the tag that ends the page's data element.
func TestFillLetsNoValueCloseItsElement(t *testing.T) {
	b, err := Fill(`<script type="application/json">__DATA__</script>`, map[string]string{"said": "</script><img src=x onerror=1>"})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "</script>"); n != 1 || strings.Contains(string(b), "<img") {
		t.Errorf("the value escaped its element: %s", b)
	}
}

func TestRelativeKeepsToTheRoot(t *testing.T) {
	for p, want := range map[string]string{"/r/a/b": "a/b", "a/b": "a/b", "/elsewhere/a": "", "../a": "", "/r/../a": ""} {
		got, ok := Relative("/r", p)
		if ok != (want != "") || ok && got != want {
			t.Errorf("Relative(%q) = %q, %v, want %q", p, got, ok, want)
		}
	}
}

// A page is made to be shared, and a home directory names its owner: written
// as a path, or in the folder names an agent derives from one.
func TestFillWritesNoHomeDirectoryName(t *testing.T) {
	for said, want := range map[string]string{
		"cd /Users/ada/src/app && make":            "cd ~/src/app && make",
		"--dir=/home/ada":                          "--dir=~",
		"cc -I/Users/ada/inc -I/home/ada/inc":      "cc -I~/inc -I~/inc",
		"first\n/Users/ada/notes":                  "first\n~/notes",
		"next\n/home/ada/notes":                    "next\n~/notes",
		"file:///Users/ada/x:/home/ada/y":          "file://~/x:~/y",
		"~/.claude/projects/-Users-ada-src-app/s":  "~/.claude/projects/-~-src-app/s",
		"ls projects/*-home-ada-*":                 "ls projects/*-~-*",
		"see https://example.com/home/page":        "see https://example.com/home/page",
		"branch fix-home-page, flag --home-dir up": "branch fix-home-page, flag --home-dir up",
	} {
		b, err := Fill(DataMark, said)
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatalf("%q: the page's data no longer parses: %v", said, err)
		}
		if got != want {
			t.Errorf("Fill(%q) = %q, want %q", said, got, want)
		}
	}
}

// A summary cut mid-word reads as a different word. A single long token has no
// space to go back to, and is cut where the bound falls.
func TestCleanCutsBetweenWords(t *testing.T) {
	for name, c := range map[string]struct {
		in   string
		max  int
		want string
	}{
		"mid-word":                  {"call ForgetBodies now", 12, "call…"},
		"a space at the bound":      {"call ForgetBodies now", 17, "call ForgetBodies…"},
		"one long token":            {"internal/graphview/view.go", 10, "internal/g…"},
		"a long token after a word": {"at internal/graphview/view.go", 14, "at internal/gr…"},
	} {
		if got := Clean(c.in, c.max); got != c.want {
			t.Errorf("%s: Clean(%q, %d) = %q, want %q", name, c.in, c.max, got, c.want)
		}
	}
}
