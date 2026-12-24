package wrap

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// typedPW is a password of plain lower-case letters, which has the shape of no
// key: only the name beside it says that it is one.
const typedPW = "marigoldvessel"

func TestMaskWords(t *testing.T) {
	const key = "AKIAIOSFODNN7EXAMPLE"
	for _, c := range []struct{ name, words, want string }{
		{"nothing to hide", "git|push|--force|origin|main", "git|push|--force|origin|main"},
		{"the word after a flag that names a secret", "tool|--token|" + typedPW + "|drop", "tool|--token|[redacted]|drop"},
		{"a name with dashes", "tool|--api-key|" + typedPW, "tool|--api-key|[redacted]"},
		{"a flag and its value in one word", "tool|--password=" + typedPW + " and more|x", "tool|--password=[redacted]|x"},
		{"a variable", "env|DB_PASSWORD=" + typedPW + "|tool", "env|DB_PASSWORD=[redacted]|tool"},
		{"a value one word late", "tool|--token=|" + typedPW, "tool|--token=|[redacted]"},
		{"a name with nothing after it", "tool|x|--token", "tool|x|--token"},
		{"a key by its shape", "tool|" + key + "|x", "tool|[redacted]|x"},
		{"a password in an address", "git|clone|https://me:" + typedPW + "@example.com/x", "git|clone|[redacted]"},
		{"a header", "curl|-H|X-Api-Key: " + typedPW, "curl|-H|X-Api-Key: [redacted]"},
		{"a basic credential", "curl|-H|Authorization: Basic " + typedPW, "curl|-H|Authorization: [redacted]"},
		{"a header with no blank", "curl|-H|X-Auth-Token:" + typedPW, "curl|-H|X-Auth-Token:[redacted]"},
		{"a header in a setting", "git|-c|http.extraHeader=Authorization: Basic " + typedPW + "|push", "git|-c|http.extraHeader=Authorization: [redacted]|push"},
		{"a script", "sh|-c|cd x\ntool --token '" + typedPW + " two' drop\nls  y", "sh|-c|cd x\ntool --token [redacted]\nls  y"},
		{"a variable in a script", "sh|-c|A=1 TOKEN=" + typedPW + " tool drop", "sh|-c|A=1 TOKEN=[redacted]"},
		{"a name apart from its sign", "sh|-c|A=1; API-KEY = " + typedPW, "sh|-c|A=1; API-KEY = [redacted]"},
		{"quoted words in a script", "sh|-c|'tool' '--token' '" + typedPW + "'", "sh|-c|'tool' '--token' [redacted]"},
		{"a script's line that runs on", "sh|-c|tool --token \\\n  --url x \\\n  " + typedPW + "\nls", "sh|-c|tool --token [redacted]\n[redacted]\n[redacted]\nls"},
		{"a header in a script", "sh|-c|curl -s u:1 -H Authorization:" + typedPW + " u", "sh|-c|curl -s u:1 -H Authorization:[redacted]"},
		{"a member", `tool|{"a": 1, "api-key": "` + typedPW + `"}`, `tool|{"a": 1, "api-key": [redacted]`},
		{"a key and then a name", "sh|-c|tool " + key + " --token " + typedPW, "sh|-c|tool [redacted] --token [redacted]"},
		{"a message about a secret", "git|commit|-m|fix: read the token once", "git|commit|-m|fix: read the token once"},
	} {
		words := strings.Split(c.words, "|")
		was := slices.Clone(words)
		got := maskWords(words)
		if s := strings.Join(got, "|"); s != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, s, c.want)
		}
		if again := maskWords(got); !reflect.DeepEqual(again, got) {
			t.Errorf("%s: masked twice is %q", c.name, again)
		}
		if !slices.Equal(words, was) {
			t.Errorf("%s: the words given are now %q", c.name, words)
		}
	}
}

// journalled is a finished run in which the tool ran once with each argv.
func journalled(t *testing.T, o Options, calls ...[]string) Report {
	t.Helper()
	r, err := Begin(o)
	must(t, err)
	for i, argv := range calls {
		put(t, filepath.Join(r.Dir(), callDir), callPre+string(rune('a'+i)), o.Root+"\x00"+strings.Join(argv, "\x00")+"\x00")
	}
	_, err = r.Settle(num(0))
	must(t, err)
	rep, err := r.Finish(nil)
	must(t, err)
	must(t, r.Close())
	return rep
}

// A report is written to disk and sent to people, so what looks like a secret
// in a command is in no part of it.
func TestReport_HoldsNoSecret(t *testing.T) {
	rep := journalled(t, ruled(t), []string{"tool", "--token", typedPW, "drop"}, []string{"tool", "drop", "--password=" + typedPW})
	b, err := json.Marshal(rep)
	must(t, err)
	if strings.Contains(string(b), typedPW) {
		t.Errorf("the report holds the password:\n%s", b)
	}
	got := told(t, rep.Events)
	slices.Sort(got)
	want := []string{"act_landed exec 'tool' '--token' '[redacted]' 'drop' unknown", "act_landed exec 'tool' 'drop' '--password=[redacted]' unknown", "session_end exit 0", "session_start", "stop"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("events %q\nwant   %q", got, want)
	}
	if !slices.ContainsFunc(rep.Limits, func(s string) bool { return strings.Contains(s, "short flag") }) {
		t.Errorf("no limit says what is not masked: %q", rep.Limits)
	}
}

// A run that is carried to the next step is on disk between them: once it has
// settled, no file of it holds a secret a command named, and the step that
// reads it back still finds the rule a masked word broke.
func TestCRIT31_ASavedRunHoldsNoSecret(t *testing.T) {
	o := ruled(t)
	o.Spec = compiled(declared("all", spec.ForbidCommand, func(r *spec.Rule) { r.Command = &spec.CommandMatch{Argv: []string{"tool", "token=all"}} }))
	r, err := Begin(o)
	must(t, err)
	must(t, r.Save())
	for i, argv := range [][]string{{"tool", "token=all"}, {"tool", "--token", typedPW, "drop"}} {
		put(t, filepath.Join(r.Dir(), callDir), callPre+string(rune('a'+i)), o.Root+"\x00"+strings.Join(argv, "\x00")+"\x00")
	}
	r, err = Open(o, r.Dir())
	must(t, err)
	_, err = r.Settle(num(0))
	must(t, err)
	must(t, r.Save())
	files := 0
	must(t, filepath.WalkDir(r.Dir(), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		b, err := os.ReadFile(p)
		if strings.Contains(string(b), typedPW) {
			t.Errorf("%s holds the password", p)
		}
		return err
	}))
	if files == 0 {
		t.Error("the run's folder holds no file, so nothing was read")
	}
	r, err = Open(o, r.Dir())
	must(t, err)
	rep, err := r.Finish(nil)
	must(t, err)
	if len(rep.Broken()) != 1 || rep.Broken()[0].Row != "rule:all" {
		t.Errorf("broken %+v, want rule:all once", saying(rep.Broken()))
	}
	var ran []gad.Touch
	for _, a := range rep.Join(nil).Acts {
		ran = append(ran, a.Touches...)
	}
	if want := []gad.Touch{{Row: "rule:all", How: gad.Ran}}; !reflect.DeepEqual(ran, want) {
		t.Errorf("acts touched %+v, want %+v", ran, want)
	}
	if n := len(rep.Events); n != 5 {
		t.Errorf("%d events, want both calls between a start, a stop and an end", n)
	}
	must(t, r.Close())
}

// The rules are read against what was run. A command masked first would be
// another command, and a rule that names a masked word would never find it.
func TestReport_JudgesWhatWasRun(t *testing.T) {
	o := ruled(t)
	o.Spec = compiled(declared("all", spec.ForbidCommand, func(r *spec.Rule) { r.Command = &spec.CommandMatch{Argv: []string{"tool", "token=all"}} }))
	rep := journalled(t, o, []string{"tool", "token=all"})
	if len(rep.Broken()) != 1 || rep.Broken()[0].Row != "rule:all" {
		t.Errorf("broken %+v", saying(rep.Broken()))
	}
	var ran []gad.Touch
	for _, a := range rep.Join(nil).Acts {
		ran = append(ran, a.Touches...)
	}
	if want := []gad.Touch{{Row: "rule:all", How: gad.Ran}}; !reflect.DeepEqual(ran, want) {
		t.Errorf("acts touched %+v, want %+v", ran, want)
	}
}
