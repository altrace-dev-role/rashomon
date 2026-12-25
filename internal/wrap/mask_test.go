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
	"time"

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

// W7-Audit M9: a password after a short flag has no name beside it and no
// key's shape. The programs that take one so are known by name, wherever they
// stand in the words, and a request's user is kept while its password is not.
func TestMaskWords_ShortFlagsOfKnownPrograms(t *testing.T) {
	for _, c := range []struct{ name, words, want string }{
		{"a request's user", "curl|-u|me:" + typedPW + "|https://x", "curl|-u|me:[redacted]|https://x"},
		{"its long flag", "curl|--user|me:" + typedPW, "curl|--user|me:[redacted]"},
		{"in the flag's own word", "curl|-ume:" + typedPW + "|x", "curl|-ume:[redacted]|x"},
		{"after the long flag's sign", "curl|--user=me:" + typedPW, "curl|--user=me:[redacted]"},
		{"a proxy's user", "curl|-U|me:" + typedPW + "|--proxy-user|it:" + typedPW, "curl|-U|me:[redacted]|--proxy-user|it:[redacted]"},
		{"a password with the sign in it", "curl|-u|me:a:" + typedPW, "curl|-u|me:[redacted]"},
		{"a name before the sign", "curl|-u|--token " + typedPW + ": x", "curl|-u|--token [redacted]:[redacted]"},
		{"a user alone", "curl|-u|me|-s", "curl|-u|me|-s"},
		{"a user with no password yet", "curl|-u|me:", "curl|-u|me:"},
		{"another flag that opens the same", "curl|--user-agent|a:b|-s", "curl|--user-agent|a:b|-s"},
		{"last of several short flags", "curl|-sSu|me:" + typedPW + "|https://x", "curl|-sSu|me:[redacted]|https://x"},
		{"with its value in their word", "curl|-sSume:" + typedPW, "curl|-sSume:[redacted]"},
		{"a proxy's, after another", "curl|-sU|me:" + typedPW, "curl|-sU|me:[redacted]"},
		{"a letter in another flag's value", "curl|-sHu:1|-Xu:2|x", "curl|-sHu:1|-Xu:2|x"},
		{"several in a script", "sh|-c|curl -fsSLu me:" + typedPW + " https://x", "sh|-c|curl -fsSLu me:[redacted]"},
		{"several quoted", "sh|-c|curl '-sSume:" + typedPW + "' x", "sh|-c|curl '-sSume:[redacted]"},
		{"several of a program that takes none so", "tool|-sSu|me:x", "tool|-sSu|me:x"},
		{"by its path", "/usr/bin/curl|-u|me:" + typedPW, "/usr/bin/curl|-u|me:[redacted]"},
		{"started by another", "sudo|env|A=1|curl|-u|me:" + typedPW, "sudo|env|A=1|curl|-u|me:[redacted]"},
		{"a database's password", "mysql|-uroot|-p" + typedPW + "|db", "mysql|-uroot|-p[redacted]|db"},
		{"a word late", "mysql|-p|" + typedPW, "mysql|-p|[redacted]"},
		{"its long flag is a name", "mysqldump|--password=" + typedPW + "|db", "mysqldump|--password=[redacted]|db"},
		{"a port is none", "mysql|-P|3306|--port=3306|-h|x", "mysql|-P|3306|--port=3306|-h|x"},
		{"a login's password", "sshpass|-p|" + typedPW + "|ssh|me@x", "sshpass|-p|[redacted]|ssh|me@x"},
		{"in its own word", "sshpass|-p" + typedPW + "|ssh|me@x", "sshpass|-p[redacted]|ssh|me@x"},
		{"a store's password", "redis-cli|-h|x|-a|" + typedPW + "|ping", "redis-cli|-h|x|-a|[redacted]|ping"},
		{"its long flag", "redis-cli|--pass|" + typedPW + "|--pass=" + typedPW, "redis-cli|--pass|[redacted]|--pass=[redacted]"},
		{"the flag of a program not known", "tool|-p|" + typedPW + "|-a|" + typedPW + "|-u|me:x", "tool|-p|" + typedPW + "|-a|" + typedPW + "|-u|me:x"},
		{"a flag with nothing after it", "sshpass|-p", "sshpass|-p"},
		{"a script", "sh|-c|cd x && curl -s -u me:" + typedPW + " https://x\nls", "sh|-c|cd x && curl -s -u me:[redacted]\nls"},
		{"quoted words in a script", "sh|-c|'sshpass' '-p' '" + typedPW + "' ssh x", "sh|-c|'sshpass' '-p' [redacted]"},
		{"a script's flag with its value", "sh|-c|mysql -uroot  -p" + typedPW + " db <dump", "sh|-c|mysql -uroot  -p[redacted]"},
		{"a script's line that runs on", "sh|-c|redis-cli -a \\\n  " + typedPW + "\nls", "sh|-c|redis-cli -a [redacted]\n[redacted]\nls"},
		{"a name before the flag", "sh|-c|curl --token " + typedPW + " -u me:x", "sh|-c|curl --token [redacted]"},
		{"a name after the flag", "sh|-c|curl -u me:" + typedPW + " -H X-Api-Key:k", "sh|-c|curl -u me:[redacted]"},
	} {
		words := strings.Split(c.words, "|")
		got := maskWords(words)
		if s := strings.Join(got, "|"); s != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, s, c.want)
		}
		if again := maskWords(got); !reflect.DeepEqual(again, got) {
			t.Errorf("%s: masked twice is %q", c.name, again)
		}
	}
}

// Only a call read back masked is looked for among the acts, and by its seq: a
// run of many calls and many changes is joined in their size and not in its
// square. Break: search every act for every call.
func TestTouched_FindsACallsActByItsSeq(t *testing.T) {
	const calls, every = 20_000, 10
	acts := make([]gad.Act, calls*every)
	for i := range acts {
		acts[i].Seq = int64(i + 2)
	}
	j := &Journal{}
	for i := range calls {
		j.Calls = append(j.Calls, Call{Argv: []string{"tool"}, Masked: i%2 == 0, Broke: []string{"spec:all"}, seq: int64((i+1)*every + 1)})
	}
	j.Calls = append(j.Calls, Call{Masked: true, Broke: []string{"spec:all"}, seq: int64(len(acts) + 9)}) // of no act
	start := time.Now()
	touched(acts, j)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("%d calls among %d acts took %v", calls, len(acts), d)
	}
	for i, a := range acts {
		call := (a.Seq - 1) / every
		if want := (a.Seq-1)%every == 0 && call%2 == 1; want != (len(a.Touches) == 1) {
			t.Fatalf("act %d touched %+v, want one: %v", i, a.Touches, want)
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

// FuzzMaskWords: whatever words stand around it, a value after a flag that
// names a secret is not in what maskWords gives back: as the word after the
// flag, in the flag's own word, and in a script either way. before and after
// are words with a NUL between them, and the last one before is what a script
// holds ahead of the flag.
func FuzzMaskWords(f *testing.F) {
	f.Add("tool", "drop", uint8(0))
	f.Add("sudo\x00curl\x00-u\x00me", ": x\x00-s", uint8(1))
	f.Add("curl\x00-u", ": x", uint8(0))
	f.Add("sh\x00-c\x00cd x && mysql -uroot \\\n", "\\\n  y\x00z", uint8(2))
	f.Add("curl\x00--token=\x00'a' \"b", "' two\x00--token", uint8(3))
	f.Fuzz(func(t *testing.T, before, after string, which uint8) {
		if len(before)+len(after) > 4<<10 || strings.Contains(before+after, typedPW) {
			return
		}
		flags := []string{"--token", "--password", "--api-key", "--client-secret", "--db-password", "'--token'"}
		flag := flags[int(which)%len(flags)]
		head, tail := strings.Split(before, "\x00"), strings.Split(after, "\x00")
		last := head[len(head)-1]
		for form, words := range map[string][]string{
			"the word after":         {flag, typedPW + tail[0]},
			"its own word":           {flag + "=" + typedPW + tail[0]},
			"a script's next word":   {last + " " + flag + " " + typedPW + tail[0]},
			"a script's flag's word": {last + " " + flag + "=" + typedPW + tail[0]},
		} {
			argv := slices.Concat(head, words, tail[1:])
			if got := maskWords(argv); len(got) != len(argv) || strings.Contains(strings.Join(got, "\x00"), typedPW) {
				t.Fatalf("%s: %q is masked as %q", form, argv, got)
			}
		}
	})
}
