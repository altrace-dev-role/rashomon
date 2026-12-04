package consent

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// TestScopeNotice_AnUpgradeNoticeCoversTheScope: a plugin enable one scope
// behind this build followed by an upgrade notice at this build's scope is
// covered, by ScopeCoveredBy, by ScopeCovered over the same file and by
// Covers, and ScopeNotice names the notice, the latest of the highest after
// the act. With the act alone, a notice before the act, or one after it at
// no higher scope, ScopeNotice names none. Breaks: name a notice at the
// act's own scope; take the earliest of two notices at one scope; name a
// record from before the act.
func TestScopeNotice_AnUpgradeNoticeCoversTheScope(t *testing.T) {
	n := disclose.ScopeVersion
	enable := record(ViaPluginEnable, n-1, steer.DisclosureVersion, RecordScopeV5)
	notice := record(ViaUpgradeNotice, n, steer.DisclosureVersion, RecordScopeV5)
	later := notice
	later.At++

	if ScopeCoveredBy(nil) || ScopeCoveredBy([]Record{enable}) {
		t.Errorf("ScopeCoveredBy is true with no record or an act one scope behind alone")
	}
	root := t.TempDir()
	mustAppend(t, root, enable)
	mustAppend(t, root, notice)
	recs, err := Read(root)
	if err != nil {
		t.Fatal(err)
	}
	covered, err := ScopeCovered(root)
	if err != nil || !covered || !ScopeCoveredBy(recs) || !Covers(recs) {
		t.Errorf("an upgrade notice at this build's scope: ScopeCovered %v (%v), ScopeCoveredBy %v, Covers %v; want all true",
			covered, err, ScopeCoveredBy(recs), Covers(recs))
	}

	for _, c := range []struct {
		name string
		recs []Record
		want *Record
	}{
		{"no record", nil, nil},
		{"the act alone", []Record{enable}, nil},
		{"a notice after the act", []Record{enable, notice}, &notice},
		{"two notices at one scope", []Record{enable, notice, later}, &later},
		{"a notice before the act", []Record{notice, enable}, nil},
		{"a notice at the act's scope", []Record{enable, record(ViaUpgradeNotice, n-1, steer.DisclosureVersion, RecordScopeV5)}, nil},
	} {
		got, ok := ScopeNotice(c.recs)
		if ok != (c.want != nil) || ok && got != *c.want {
			t.Errorf("%s: ScopeNotice = %+v, %v; want %+v", c.name, got, ok, c.want)
		}
	}
}
