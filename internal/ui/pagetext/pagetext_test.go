package pagetext

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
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
		"open '/Users/John Smith/x'":                "open '~/x'",
		`open "/home/Mary Jane Watson/a/b" c`:       `open "~/a/b" c`,
		"open `/home/Ludwig van Beethoven/a`":       "open `~/a`",
		"rm -rf /Users/ada src/app":                 "rm -rf ~ src/app",
		"cp -r /home/ada docs old/docs":             "cp -r ~ docs old/docs",
		`dir C:\Users\ada src\app`:                  `dir ~ src\app`,
		"cd /Users/ada && make -C sub/dir":          "cd ~ && make -C sub/dir",
		"cp /Users/ada/a.txt b/c":                   "cp ~/a.txt b/c",
		"file:///Users/ada/x:/home/ada/y":           "file://~/x:~/y",
		"ls /host_mnt/Users/ada/x":                  "ls ~/x",
		"ls /host_mnt/c/Users/ada/x":                "ls ~/x",
		"ls '/host_mnt/Users/John Smith/x'":         "ls '~/x'",
		"src/host_mnt/Users/list":                   "src/host_mnt/Users/list",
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

// A page says which paths a command named, and what is said of rm has to be
// what was run (Wave X-C M1): a space ends a path unless it is escaped, or the
// path is quoted, starts its text or is a file's address. Break: join words
// across any space, and the second path is gone.
func TestFillTakesNoSecondPathForAName(t *testing.T) {
	t.Setenv("HOME", "/root")
	t.Setenv("USERPROFILE", "/root")
	for said, want := range map[string]string{
		"rm -rf /Users/ci Documents/old":         "rm -rf ~ Documents/old",
		"rm -rf /home/ci 文書/old":                 "rm -rf ~ 文書/old",
		"rm -rf /home/ci van Documents/old":      "rm -rf ~ van Documents/old",
		"rm -rf /Volumes/Disk/Users/ci Docs/old": "rm -rf ~ Docs/old",
		"rm -rf /host_mnt/Users/ci Docs/old":     "rm -rf ~ Docs/old",
		`rd /s C:\Users\ci Documents\old`:        `rd /s ~ Documents\old`,
		`rd /s C:\Users\ci\ Documents\old`:       `rd /s ~\ Documents\old`,
		"rm -rf '/Users/ci' Documents/old":       "rm -rf '~' Documents/old",
		`rm -rf "/Users/ci" Documents/old`:       `rm -rf "~" Documents/old`,
		`sh -c "rm -rf /Users/ci Documents/old"`: `sh -c "rm -rf ~ Documents/old"`,
		`{"cmd":"rm -rf /Users/ci Docs/old"}`:    `{"cmd":"rm -rf ~ Docs/old"}`,
		// One path, whose name has a space.
		"/Users/John Smith/x":                    "~/x",
		"cd '/Users/John Smith' Docs/old":        "cd '~' Docs/old",
		`cd "/Users/John Smith"`:                 `cd "~"`,
		`type "C:\Users\John Smith\a" B\c`:       `type "~\a" B\c`,
		`cd "C:\Users\John Smith"`:               `cd "~"`,
		`rm -rf /Users/John\ Smith/a Docs/old`:   `rm -rf ~/a Docs/old`,
		`rm -rf /Users/john\ smith Docs/old`:     `rm -rf ~ Docs/old`,
		`{"cmd":"ls /Users/John\\ Smith/a B/c"}`: `{"cmd":"ls ~/a B/c"}`,
		`{"cwd":"/Users/John Smith/a"}`:          `{"cwd":"~/a"}`,
		`{"cwd":"C:\\Users\\John Smith\\a"}`:     `{"cwd":"~\\a"}`,
		"see file:///Users/John Smith/x":         "see file://~/x",
		"see file://host/Users/John Smith/x":     "see file://host~/x",
		"see file:///C:/Users/John Smith/x":      "see file:///C:~/x",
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
			"ls /host_mnt/data/people/ada":      "ls ~",
			"ls app/host_mnt/data/people/ada":   "ls app/host_mnt/data/people/ada",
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

// The forms of a home a tool writes and a person does not: a drive in lower
// case, a drive's colon escaped in a file's address, an editor's own link, and
// a volume macOS mounts. A route that only reads like one is left, and so are
// the words between a volume and a home that is not on it.
func TestFillWritesNoHomeDirectoryNameInAnAddressOrOnAVolume(t *testing.T) {
	t.Setenv("HOME", "/root")
	t.Setenv("USERPROFILE", "/root")
	for said, want := range map[string]string{
		`cd c:\users\ada\src`:                               `cd ~\src`,
		"file:///c%3A/Users/ada/x":                          "file:///c%3A~/x",
		"file:///c%3a/Users/John Smith/x":                   "file:///c%3a~/x",
		"vscode://file/Users/ada/a.go:3":                    "vscode://file~/a.go:3",
		"vscode://file/root/a.go":                           "vscode://file~/a.go",
		"ls /System/Volumes/Data/Users/ada/src":             "ls ~/src",
		"ls /System/Volumes/Data/root/src":                  "ls ~/src",
		"cp /Volumes/Backup/Users/ada/a b":                  "cp ~/a b",
		"cp '/Volumes/Macintosh HD/Users/ada/a' b":          "cp '~/a' b",
		`cp /Volumes/Macintosh\ HD/Users/ada/a b`:           "cp ~/a b",
		`cp /Volumes/Old\ /Users/ada/a b`:                   "cp ~/a b",
		"ls /Volumes/Backup /Users/bob":                     "ls /Volumes/Backup ~",
		"diskutil unmount /Volumes/Disk; cd /Users/bob/src": "diskutil unmount /Volumes/Disk; cd ~/src",
		"ls /Volumes/Disk;/Users/bob/run":                   "ls /Volumes/Disk;~/run",
		"cat /Volumes/Disk|/Users/bob/run":                  "cat /Volumes/Disk|~/run",
		"ls >-Users-ada-src":                                "ls >-~-src",
		"ls /Volumes/Backup/src":                            "ls /Volumes/Backup/src",
		"GET /users/42 and x/System/Volumes/Data/abc":       "GET /users/42 and x/System/Volumes/Data/abc",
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

// The home known exactly is found in any case of its letters where the system
// folds them, and nowhere else, and as the folder name an agent derives from
// it, whose surname the patterns would leave.
func TestHideHomeFoldsCaseAndTakesTheFolderNameWhole(t *testing.T) {
	for name, c := range map[string]struct {
		home, in string
		fold     bool
		want     string
	}{
		"another case, folded":         {"/Users/ada", "cd /users/ADA/src", true, "cd ~/src"},
		"another case, not folded":     {"/Users/ada", "cd /users/ADA/src", false, "cd /users/ADA/src"},
		"the rest keeps its case":      {"/Users/ada", "Cat /users/ada/README É", true, "Cat ~/README É"},
		"a folder name with a surname": {"/Users/john-smith", "projects/-Users-john-smith-src/s", false, "projects/-~-src/s"},
		"a dot is a dash in one":       {"/Users/john.smith", "projects/-Users-john-smith", false, "projects/-~"},
		"a folder name, folded":        {"/data/People/ada", "projects/-data-people-ada-x", true, "projects/-~-x"},
		"a longer folder name":         {"/data/people/ada", "projects/-data-people-adam", false, "projects/-data-people-adam"},
		"a home of one part":           {"/root", "find -root /root", false, "find -root ~"},
	} {
		if got := string(hideHome([]byte(c.in), c.home, c.fold)); got != c.want {
			t.Errorf("%s: hideHome(%q, %q) = %q, want %q", name, c.in, c.home, got, c.want)
		}
	}
}

// A secret and its name are side by side on the page whatever blank stood
// between them, so they are to the redactor too. A line's end still ends a
// value, and the lines of a private key are still read as one block.
func TestCleanRedactsASecretABlankPartsFromItsName(t *testing.T) {
	const value = "zqvalue7"
	credential := "dXNlcjp" + "6cXZhbHVlNw=="
	for name, in := range map[string]string{
		"a control after the scheme":     "Authorization: Basic\x01" + credential,
		"a line after the scheme":        "Authorization: Basic\n" + credential,
		"a line after the header's name": "Authorization:\r\nBasic " + credential,
		"a line after a name":            "password:\n" + value,
		"blank lines after a name":       "password:\n\n \t\n" + value,
		"a line before the sign":         "password\n= " + value,
		"a sign alone":                   "DB_PASSWORD =\n" + value,
		"a quoted name":                  "\"password\":\n\"" + value + "\"",
		"a C1 control after a name":      "password:\u0085" + value,
		"a line separator after a name":  "password:\u2028" + value,
	} {
		if got := Clean("run "+in+"\nand go on", 200); strings.Contains(got, value) || strings.Contains(got, credential) || !strings.HasSuffix(got, " and go on") {
			t.Errorf("%s: Clean = %q, want the secret gone and the next line kept", name, got)
		}
	}
	key := "-----BEGIN RSA " + "PRIVATE KEY-----\r\nQUJD\r\nREVG\r\n-----END RSA " + "PRIVATE KEY-----\r\nand go on"
	if got := Clean(key, 200); strings.Contains(got, "QUJD") || strings.Contains(got, "REVG") || !strings.HasSuffix(got, " and go on") {
		t.Errorf("a key's lines are written: %q", got)
	}
	// PGP's armor ends the key with a checksum line that opens with the sign a
	// name's value does. Break: join it to the short line before it.
	armor := "-----BEGIN PGP " + "PRIVATE KEY BLOCK-----\nVersion: 1\n\nQUJD\nREVG\n=aB3d\n-----END PGP " + "PRIVATE KEY BLOCK-----\nand go on"
	if got := Clean(armor, 400); strings.Contains(got, "QUJD") || strings.Contains(got, "REVG") || strings.Contains(got, "aB3d") || !strings.HasSuffix(got, " and go on") {
		t.Errorf("an armored key's lines are written: %q", got)
	}
	if got := Clean("the plan:\nfirst this\nthen: that", 200); got != "the plan: first this then: that" {
		t.Errorf("Clean of lines with no secret is %q", got)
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

// A shell's redirect and its "&" stand right before a path, and the encoder
// writes each as six bytes whose last is a letter or a digit (\u003e, \u003c,
// \u0026), so the path after one read as the rest of a file's name and its
// home was written: by the patterns (/Users/ada, a drive) and for the home
// known exactly (/root) alike. Text that only ends as such an escape does,
// with no backslash, is a file's name still.
func TestFillWritesNoHomeDirectoryNameAfterARedirect(t *testing.T) {
	t.Setenv("HOME", "/root")
	t.Setenv("USERPROFILE", "/root")
	for said, want := range map[string]string{
		"echo x >/Users/ada/out.txt":        "echo x >~/out.txt",
		"cat </root/in":                     "cat <~/in",
		"a&/root/b":                         "a&~/b",
		"sort </home/ada/in >/home/ada/out": "sort <~/in >~/out",
		"make&/Users/John Smith/x":          "make&~ Smith/x",
		"wc -l </var/home/ada/notes":        "wc -l <~/notes",
		`type >C:\Users\ada\out.txt`:        `type >~\out.txt`,
		"echo x >/root":                     "echo x >~",
		"xu003e/root/b and v0026/Users/ada": "xu003e/root/b and v0026/Users/ada",
		"see <https://example.com/home/p>":  "see <https://example.com/home/p>",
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
	// json.Marshal writes the escape in lower case; another encoder's upper
	// case is the same character.
	for in, want := range map[string]string{
		`"x \u003E/Users/ada/y"`: `"x \u003E~/y"`,
		`"x \u003C/home/ada"`:    `"x \u003C~"`,
		`"x \u003EC:/Users/ada"`: `"x \u003E~"`,
		`"x \u0041/Users/ada/y"`: `"x \u0041/Users/ada/y"`,
	} {
		if got := string(noHomes([]byte(in))); got != want {
			t.Errorf("noHomes(%s) = %s, want %s", in, got, want)
		}
	}
}

// The name known exactly starts a path after "<", ">" or "&" as JSON holds
// one, in either case of its hex. Another character written the same way is
// no such mark: \u0041 is a letter and \u1f3e is one too, so the name after
// either is the end of a longer one, and so it is after the five bytes of an
// escape with no backslash before them.
func TestReplaceNameAfterAnEscapedMark(t *testing.T) {
	for in, want := range map[string]string{
		`\u003c/root`:       `\u003c~`,
		`\u003e/root/a`:     `\u003e~/a`,
		`a\u0026/root b`:    `a\u0026~ b`,
		`\u003C/root`:       `\u003C~`,
		`\u003E/root`:       `\u003E~`,
		`\u003e/rooted`:     `\u003e/rooted`,
		`\u0041/root`:       `\u0041/root`,
		`\u0036/root`:       `\u0036/root`,
		`\u1f3e/root`:       `\u1f3e/root`,
		`u003e/root`:        `u003e/root`,
		`xu003e/root`:       `xu003e/root`,
		`\u003e\u003e/root`: `\u003e\u003e~`,
	} {
		if got := string(replaceName([]byte(in), []byte("/root"), []byte("~"))); got != want {
			t.Errorf("replaceName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Bytes that are no UTF-8 decode as no character, so a C1 control written as
// one raw byte (0x9b, as a terminal of eight-bit controls reads it) passed
// every test of a character and was written as it was. Each run of such
// bytes is one space, and what Clean writes is UTF-8.
func TestCleanWritesNoRawC1Byte(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"a raw control sequence":       {"clear \x9b2J screen", "clear 2J screen"},
		"the raw C1s at both ends":     {"\x80a\x85b\x9f", "a b"},
		"a run of them":                {"a\x9b\x9b\x9bb", "a b"},
		"a letter cut short":           {"caf\xc3", "caf"},
		"only bytes of no character":   {"\xff\xfe \x9b", ""},
		"beside one of no width":       {"pass\u200b\x9bword", "pass word"},
		"text that is UTF-8 is as was": {"caf\u00e9 ok", "caf\u00e9 ok"},
	} {
		got := Clean(c.in, 80)
		if got != c.want || !utf8.ValidString(got) {
			t.Errorf("%s: Clean(%q) = %q, want %q", name, c.in, got, c.want)
		}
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
