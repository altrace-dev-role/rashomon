package hookset

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/settings"
)

const (
	idA = "0123456789abcdef0123456789abcdef"
	idB = "ffffffffffffffffffffffffffffffff"
)

var specA = install.Spec{Executable: "/opt/rashomon", InstallID: idA}

type entry struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

// set is a small agent: a flat entry with a command and a timeout.
func set() Set {
	return Set{
		Agent: "demo", Events: []string{"start", "stop"},
		Entry: func(_, command string) (json.RawMessage, error) { return json.Marshal(entry{command, 5}) },
		Commands: func(raw json.RawMessage) []string {
			var e entry
			if json.Unmarshal(raw, &e) != nil {
				return nil
			}
			return []string{e.Command}
		},
	}
}

func parse(t *testing.T, s string) *settings.Document {
	t.Helper()
	d, err := settings.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestHookset_OwnerReadsTheWholeCommand: an entry is ours only when its whole
// command line is the one installed for that agent and event. A longer line
// that ends the same way, another event's, another agent's, a second word
// before ours and an id that is not one are all someone else's.
func TestHookset_OwnerReadsTheWholeCommand(t *testing.T) {
	s := set()
	ours := s.Command(specA, "stop")
	if want := "/opt/rashomon hook --agent demo --event stop --install " + idA; ours != want {
		t.Fatalf("Command = %q, want %q", ours, want)
	}
	spaced := s.Command(install.Spec{Executable: "/my apps/it's/rashomon", InstallID: idA}, "stop")
	for cmd, want := range map[string]string{
		ours: idA, spaced: idA,
		"env X=1 " + ours: "", ours + " --more": "", ours + "0": "", "true; " + ours: "",
		strings.Replace(ours, "stop", "start", 1):         "",
		strings.Replace(ours, "demo", "other", 1):         "",
		strings.Replace(ours, idA, idA[:31], 1):           "",
		strings.Replace(ours, idA, idA[:31]+"Z", 1):       "",
		"hook --agent demo --event stop --install " + idA: "", "": "",
	} {
		raw, _ := json.Marshal(entry{Command: cmd})
		if got := s.Owner(raw, "stop"); got != want {
			t.Errorf("Owner(%q) = %q, want %q", cmd, got, want)
		}
	}
}

// TestHookset_ApplyKeepsWhatIsThere: an install adds its entries after the
// person's, changes no other byte, and a second install writes nothing.
func TestHookset_ApplyKeepsWhatIsThere(t *testing.T) {
	const theirs = "{\n    \"note\":   \"mine\",\n    \"hooks\": {\n        \"stop\": [\n            {\"command\": \"./say-done.sh\"}\n        ],\n        \"other\": []\n    }\n}\n"
	doc := parse(t, theirs)
	changed, err := set().Apply(doc, specA)
	if err != nil || !changed {
		t.Fatalf("Apply = %v, %v; want a change", changed, err)
	}
	out := string(doc.Bytes())
	for _, keep := range []string{"\"note\":   \"mine\"", "{\"command\": \"./say-done.sh\"}", "\"other\": []"} {
		if !strings.Contains(out, keep) {
			t.Errorf("the install lost %q:\n%s", keep, out)
		}
	}
	stop, _ := doc.HookEntries("stop")
	if len(stop) != 2 || set().Owner(stop[0], "stop") != "" || set().Owner(stop[1], "stop") != idA {
		t.Errorf("stop holds %s; want theirs, then ours", stop)
	}
	again := parse(t, out)
	if changed, err := set().Apply(again, specA); changed || err != nil {
		t.Errorf("a second Apply = %v, %v; want no change", changed, err)
	}
	if n, err := set().Remove(again, specA, false); n != 2 || err != nil {
		t.Errorf("Remove = %d, %v; want 2", n, err)
	}
	if got := string(again.Bytes()); got != theirs {
		t.Errorf("after install and remove:\n%s\nwant the file as it was:\n%s", got, theirs)
	}
}

// TestHookset_ApplyRefreshesAndCollapses: a moved program is refreshed in
// place, a second copy of ours is dropped, and another install's entry stays.
func TestHookset_ApplyRefreshesAndCollapses(t *testing.T) {
	s := set()
	old := install.Spec{Executable: "/old/rashomon", InstallID: idA}
	other := install.Spec{Executable: "/opt/rashomon", InstallID: idB}
	line := func(sp install.Spec) string { return `{"command":"` + s.Command(sp, "stop") + `","timeout":5}` }
	doc := parse(t, `{"hooks":{"stop":[`+line(old)+`,`+line(other)+`,`+line(old)+`]}}`)
	if changed, err := s.Apply(doc, specA); err != nil || !changed {
		t.Fatalf("Apply = %v, %v; want a change", changed, err)
	}
	stop, _ := doc.HookEntries("stop")
	var got []string
	for _, e := range stop {
		got = append(got, s.Commands(e)...)
	}
	want := []string{s.Command(specA, "stop"), s.Command(other, "stop")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("stop runs %q\nwant       %q", got, want)
	}
	if n, err := s.Remove(doc, specA, false); n != 2 || err != nil {
		t.Errorf("Remove = %d, %v; want our two events and not the other install's", n, err)
	}
	if left, _ := doc.HookEntries("stop"); len(left) != 1 || s.Owner(left[0], "stop") != idB {
		t.Errorf("after Remove stop holds %s; want the other install's entry", left)
	}
}

// TestHookset_AnEditedEntryIsRefused: an entry of ours someone changed is
// neither overwritten nor removed, and it counts as missing, because it no
// longer does what an install promises.
func TestHookset_AnEditedEntryIsRefused(t *testing.T) {
	s := set()
	edited := `{"hooks":{"start":[{"command":"` + s.Command(specA, "start") + `","timeout":99}]}}`
	doc := parse(t, edited)
	before := string(doc.Bytes())
	var mod *install.ErrModified
	if _, err := s.Apply(doc, specA); !errors.As(err, &mod) || mod.Event != "start" {
		t.Errorf("Apply over an edited entry = %v, want ErrModified naming start", err)
	}
	if _, err := s.Remove(doc, specA, false); !errors.As(err, &mod) {
		t.Errorf("Remove of an edited entry = %v, want ErrModified", err)
	}
	if string(doc.Bytes()) != before {
		t.Errorf("the refusal changed the file: %s", doc.Bytes())
	}
	missing, err := s.Missing(doc, specA)
	if err != nil || !reflect.DeepEqual(missing, []string{"start", "stop"}) {
		t.Errorf("Missing = %q, %v; want both events", missing, err)
	}
	fresh := parse(t, "{}")
	if _, err := s.Apply(fresh, specA); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Remove(doc, specA, true); n != 1 || err != nil || strings.Contains(string(doc.Bytes()), specA.InstallID) {
		t.Errorf("a forced Remove of an edited entry = %d, %v: %s", n, err, doc.Bytes())
	}
	if missing, err := s.Missing(fresh, specA); len(missing) != 0 || err != nil {
		t.Errorf("Missing after an install = %q, %v; want none", missing, err)
	}
	if missing, _ := s.Missing(fresh, install.Spec{Executable: "/moved/rashomon", InstallID: idA}); len(missing) != 2 {
		t.Errorf("Missing for a moved program = %q; want both, the entries run the old path", missing)
	}
}

// TestHookset_AnInstallNeedsAProgramAndAnID: a spec without either would write
// entries nothing could recognise later, so nothing is written.
func TestHookset_AnInstallNeedsAProgramAndAnID(t *testing.T) {
	for _, sp := range []install.Spec{{InstallID: idA}, {Executable: "/x"}, {Executable: "/x", InstallID: "short"}} {
		doc := parse(t, "{}")
		if changed, err := set().Apply(doc, sp); !errors.Is(err, ErrSpec) || changed || !doc.Empty() {
			t.Errorf("Apply(%+v) = %v, %v; want ErrSpec and nothing written", sp, changed, err)
		}
	}
}

// TestHookset_MemberEditsLeaveTheRest: setting, replacing and removing one
// top-level key leaves every other byte alone, whatever the layout, and a
// key set and then removed gives the file back as it was.
func TestHookset_MemberEditsLeaveTheRest(t *testing.T) {
	val := json.RawMessage(`{"a":[1]}`)
	for _, in := range []string{
		"{\n\t\"mem\": {\"x\":  1},\n\t\"z\": [ 1,2 ]\n}\n", `{"mem":{"x":1}}`, "{ \"mem\" : 1 }", "  {\n  \"mem\": \"a,}\\\"b\"\n  }\n",
	} {
		set, err := SetMember([]byte(in), "ours", val)
		if err != nil || !json.Valid(set) {
			t.Errorf("SetMember(%q) = %q, %v", in, set, err)
			continue
		}
		if v, ok, err := Member(set, "ours"); !ok || err != nil || compact(v) != string(val) {
			t.Errorf("Member after set = %s, %v, %v; want %s", v, ok, err, val)
		}
		again, err := SetMember(set, "ours", json.RawMessage(`2`))
		if v, _, _ := Member(again, "ours"); err != nil || string(v) != "2" {
			t.Errorf("a second SetMember gave %s, %v; want 2 in place", again, err)
		}
		if out, err := RemoveMember(set, "ours"); err != nil || string(out) != in {
			t.Errorf("set then remove = %q, %v; want %q", out, err, in)
		}
		if out, err := RemoveMember([]byte(in), "absent"); err != nil || string(out) != in {
			t.Errorf("removing an absent key = %q, %v; want the file unchanged", out, err)
		}
	}
	for _, in := range []string{"", "{}", " \n"} {
		out, err := SetMember([]byte(in), "ours", val)
		if v, ok, _ := Member(out, "ours"); err != nil || !ok || compact(v) != string(val) {
			t.Errorf("SetMember(%q) = %q, %v; want the one key", in, out, err)
		}
	}
	first, _ := RemoveMember([]byte(`{"ours":1,"mem":2}`), "ours")
	if string(first) != `{"mem":2}` {
		t.Errorf("removing the first key = %s", first)
	}
	if only, _ := RemoveMember([]byte(`{"ours":1}`), "ours"); string(only) != "{}" {
		t.Errorf("removing the only key = %s, want {}", only)
	}
}

func compact(raw json.RawMessage) string {
	var v any
	_ = json.Unmarshal(raw, &v)
	b, _ := json.Marshal(v)
	return string(b)
}

// TestHookset_MemberRefusesWhatItCannotRead: a file that is not one JSON
// object, or that names a key twice, is refused and never rewritten.
func TestHookset_MemberRefusesWhatItCannotRead(t *testing.T) {
	for _, in := range []string{`[1]`, `{"a":1`, `{"a":1} {"b":2}`, `{"a":1,"a":2}`, `not json`, `{"a":1,}`} {
		if _, err := SetMember([]byte(in), "k", json.RawMessage("1")); err == nil {
			t.Errorf("SetMember(%q) made an edit", in)
		}
		if _, err := RemoveMember([]byte(in), "a"); err == nil {
			t.Errorf("RemoveMember(%q) made an edit", in)
		}
		if _, _, err := Member([]byte(in), "a"); err == nil {
			t.Errorf("Member(%q) read a value", in)
		}
	}
	if _, err := SetMember([]byte("{}"), "k", json.RawMessage("{")); err == nil {
		t.Error("SetMember wrote a value that is not JSON")
	}
}

// TestHookset_UpdateWritesOnlyAChange: Update writes the edited bytes, leaves
// the file alone when the edit changed nothing or failed, and creates a file
// that was not there.
func TestHookset_UpdateWritesOnlyAChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "hooks.json")
	add := func([]byte) ([]byte, bool, error) { return []byte("{\"a\":1}\n"), true, nil }
	if changed, err := Update(path, add); !changed || err != nil {
		t.Fatalf("Update of an absent file = %v, %v", changed, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "{\"a\":1}\n" {
		t.Errorf("file = %q", b)
	}
	boom := errors.New("boom")
	for _, edit := range []func([]byte) ([]byte, bool, error){
		func(b []byte) ([]byte, bool, error) { return []byte("lost"), false, nil },
		func(b []byte) ([]byte, bool, error) { return []byte("lost"), true, boom },
	} {
		changed, _ := Update(path, edit)
		if b, _ := os.ReadFile(path); changed || string(b) != "{\"a\":1}\n" {
			t.Errorf("Update = %v and the file is %q; want it left alone", changed, b)
		}
	}
	// The file changes under the first try; the edit runs again on what is
	// there now.
	tries := 0
	changed, err := Update(path, func(b []byte) ([]byte, bool, error) {
		if tries++; tries == 1 {
			if err := os.WriteFile(path, []byte("{\"b\":2}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return append([]byte("//"), b...), true, nil
	})
	if b, _ := os.ReadFile(path); !changed || err != nil || tries != 2 || string(b) != "//{\"b\":2}\n" {
		t.Errorf("Update under a change = %v, %v after %d tries, file %q; want the second edit on the new bytes", changed, err, tries, b)
	}
}
