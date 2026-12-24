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

// A home directory is not only /Users/name and /home/name. Windows writes one
// with backslashes and a drive, its subsystem for Linux and the shells ported
// to it put the drive in the path, an image-based Linux keeps homes under
// /var, and a name may hold a space. What follows a path is left as it was.
func TestFillWritesNoHomeDirectoryNameInTheOtherFormsOfOne(t *testing.T) {
	for said, want := range map[string]string{
		`cd C:\Users\ada\src\app`:                   `cd ~\src\app`,
		`type C:\Users\ada`:                         `type ~`,
		"cd C:/Users/ada/src":                       "cd ~/src",
		"first\nC:\\Users\\ada\\notes":              "first\n~\\notes",
		`C:\Users\John Smith\src\app`:               `~\src\app`,
		"ls /mnt/c/Users/ada/src":                   "ls ~/src",
		"ls /c/Users/ada/src":                       "ls ~/src",
		"cat /var/home/ada/notes":                   "cat ~/notes",
		"open /Users/John Smith/x":                  "open ~/x",
		"open /home/Mary Jane Watson/a/b":           "open ~/a/b",
		"cd /Users/ada && make -C sub/dir":          "cd ~ && make -C sub/dir",
		"cp /Users/ada/a.txt b/c":                   "cp ~/a.txt b/c",
		"file:///Users/ada/x:/home/ada/y":           "file://~/x:~/y",
		"see https://example.com/c/home/page":       "see https://example.com/c/home/page",
		"fetch https://example.com/var/home/page":   "fetch https://example.com/var/home/page",
		"src/a/home/page and ./x/Users/list":        "src/a/home/page and ./x/Users/list",
		"the drive D: and the ratio 3:/Users":       "the drive D: and the ratio 3:/Users",
		`a JSON line {"cwd":"C:\\Users\\ada\\src"}`: `a JSON line {"cwd":"~\\src"}`,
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

// The home directory of the person the page is made for is known exactly, so
// it is written as "~" wherever it is and whatever its name holds: no pattern
// knows a home under /data, and one that ends at a space cannot be told from
// a path followed by a word.
func TestFillWritesNoHomeDirectoryOfThePersonItIsMadeFor(t *testing.T) {
	for home, cases := range map[string]map[string]string{
		"/data/people/ada": {
			"cd /data/people/ada/src && make":   "cd ~/src && make",
			"--dir=/data/people/ada":            "--dir=~",
			"cc -I/data/people/ada/inc":         "cc -I~/inc",
			"in /data/people/ada.":              "in ~.",
			"another's: /data/people/adam/src":  "another's: /data/people/adam/src",
			"and /data/people/ada-lovelace/src": "and /data/people/ada-lovelace/src",
		},
		"/Users/John Smith": {
			"ls /Users/John Smith":              "ls ~",
			"ls '/Users/John Smith' /tmp/x":     "ls '~' /tmp/x",
			"open /Users/John Smith/x y/z":      "open ~/x y/z",
			"the other John: /Users/John/notes": "the other John: ~/notes",
		},
		`/srv/a"b<c`: {
			`cd /srv/a"b<c/src`: "cd ~/src",
		},
	} {
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		for said, want := range cases {
			b, err := Fill(DataMark, said)
			if err != nil {
				t.Fatal(err)
			}
			var got string
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatalf("home %q, %q: the page's data no longer parses: %v", home, said, err)
			}
			if got != want {
				t.Errorf("home %q: Fill(%q) = %q, want %q", home, said, got, want)
			}
		}
	}
	// A home that is the root, or is not known, redacts nothing: "/" written
	// as "~" would take every path on the page with it.
	for _, home := range []string{"/", ""} {
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		b, err := Fill(DataMark, "ls /etc/hosts")
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != `"ls /etc/hosts"` {
			t.Errorf("home %q: Fill wrote %s, want the path as it was", home, b)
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
