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
		// A home with a short name, as a container's root user has, is also
		// how many a file and folder is named. It is the home only where a
		// path starts: at the end of a longer path it is that path's own.
		"/root": {
			"edit app/root.tsx; cd /root/proj": "edit app/root.tsx; cd ~/proj",
			"src/root/x and ./root/y":          "src/root/x and ./root/y",
			"docs_/root and v2/root.go":        "docs_/root and v2/root.go",
			"/root/root, then /root":           "~/root, then ~",
			"first\n/root/notes\t/root/b":      "first\n~/notes\t~/b",
			"cc -I/root/inc --dir=/root":       "cc -I~/inc --dir=~",
			"file:///root/x:/root/y '/root'":   "file://~/x:~/y '~'",
			"another's: /rooted and /root-1/x": "another's: /rooted and /root-1/x",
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

// A name that is all of the text, or its first or last bytes, has no byte
// before or after it to ask about, and a name the text does not hold changes
// nothing.
func TestReplaceNameAtTheEdgesOfTheText(t *testing.T) {
	for in, want := range map[string]string{
		"/root":        "~",
		"/root/a":      "~/a",
		"a /root":      "a ~",
		"a/root":       "a/root",
		"n/root":       "n/root",
		"-n/root":      "-n~",
		`\n/root`:      `\n~`,
		"x/root /root": "x/root ~",
		"/roo":         "/roo",
		"":             "",
	} {
		if got := string(replaceName([]byte(in), []byte("/root"), []byte("~"))); got != want {
			t.Errorf("replaceName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := string(replaceName([]byte("/root"), nil, []byte("~"))); got != "/root" {
		t.Errorf("an empty name replaced something: %q", got)
	}
}

// A page is shared, and its words go to a terminal too (the project's name,
// in the line xray prints). A character that reorders what is read shows a
// command or a path as another one, one of no width hides in a word, and a
// C1 control is an escape to a terminal that reads eight-bit ones: none of
// them is written. The format characters text is written with are kept.
func TestCleanWritesNothingThatHidesOrReordersWhatIsRead(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"a right-to-left override":      {"run \u202egnp.exe now", "run gnp.exe now"},
		"an embedding and its pop":      {"a\u202ab\u202bc\u202cd\u202d", "abcd"},
		"the isolates":                  {"a\u2066b\u2067c\u2068d\u2069", "abcd"},
		"a zero width space in a word":  {"pass\u200bword", "password"},
		"a word joiner and a BOM":       {"\ufeffgo\u2060test", "gotest"},
		"a tag character":               {"ok\U000e0041\U000e007f", "ok"},
		"a C1 control sequence":         {"clear \u009b2J screen", "clear 2J screen"},
		"the C1 controls at both ends":  {"\u0080a\u0085b\u009f", "a b"},
		"a line and a paragraph break":  {"one\u2028two\u2029three", "one two three"},
		"the delete and the C0s, still": {"a\x7fb\x1b[2J\tc", "a b [2J c"},
		"only what is taken out":        {"\u202e\u200b \u009b", ""},
		"an emoji sequence is kept":     {"\U0001f468\u200d\U0001f469", "\U0001f468\u200d\U0001f469"},
		"a non-joiner is kept":          {"\u0645\u06cc\u200c\u062e", "\u0645\u06cc\u200c\u062e"},
		"a direction mark is kept":      {"a\u200eb\u200fc", "a\u200eb\u200fc"},
		"a letter past the C1s is kept": {"caf\u00e9 \u00a1ol\u00e9!", "caf\u00e9 \u00a1ol\u00e9!"},
	} {
		if got := Clean(c.in, 80); got != c.want {
			t.Errorf("%s: Clean(%q) = %q, want %q", name, c.in, got, c.want)
		}
	}
	// What is taken out does not count against the bound.
	if got := Clean("ab\u202ecd", 4); got != "abcd" {
		t.Errorf("Clean of four letters and an override, cut at 4, is %q", got)
	}
	// A secret with a character of no width inside it reads as the secret on
	// the page, so it is taken out before the secrets are looked for, and the
	// whole of it is then redacted.
	if got := Clean("key AKIA"+"\u200b"+"IOSFODNN7EXAMPLE here", 80); strings.Contains(got, "IOSFODNN7EXAMPLE") || !strings.Contains(got, "here") {
		t.Errorf("a secret split by a zero width space is written: %q", got)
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
