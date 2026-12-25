package learn

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// TestW11_ARecordNamesItsOwnCommit (the contract the two exporters of these
// records share): a ticket's id may end in "@" and the record's own commit,
// and a link may be a full commit id alone. Both are read, and the record is
// kept word for word. A run of that length anywhere else is still a key's
// shape: after an "@" where it is not the record's commit or the record is no
// ticket, in a link with other words, and at any other length. Break: cut the
// id at any "@" and forty digits, or skip each link that holds a commit.
func TestW11_ARecordNamesItsOwnCommit(t *testing.T) {
	const at = "2026-10-02T11:04:00Z"
	links := func(l ...string) func(*SourceRecord) { return func(r *SourceRecord) { r.Links = l } }
	on := func(commit string) func(*SourceRecord) { return func(r *SourceRecord) { r.Commit = commit } }
	for name, r := range map[string]SourceRecord{
		"a ticket at its commit":      rec("ticket", "AUTH-88@"+shaA, at, on(shaA)),
		"a ticket at its long commit": rec("ticket", "AUTH-88@"+sha64, at, on(sha64)),
		"a ticket at a short commit":  rec("ticket", "AUTH-88@"+shaA[:7], at, on(shaA[:7])),
		"a link that is a commit":     rec("ticket", "AUTH-88", at, links(shaA)),
		"links of a git record":       rec("git", shaA, at, links("pr:412", shaB, sha64)),
		"a link of a wiki page":       rec("wiki", "W-1", at, links(shaB, "ticket:AUTH-88")),
	} {
		got, err := ParseSourceRecord(recordJSON(t, r))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got.ID != r.ID || got.Commit != r.Commit || !reflect.DeepEqual(got.Links, r.Links) {
			t.Errorf("%s: read %+v, want its words whole", name, got)
		}
	}
	for name, r := range map[string]SourceRecord{
		"a ticket at another commit":     rec("ticket", "AUTH-88@"+shaB, at, on(shaA)),
		"a ticket at a commit it has no": rec("ticket", "AUTH-88@"+shaA, at, nil),
		"a ticket at a commit cut short": rec("ticket", "AUTH-88@"+shaA, at, on(shaA[:12])),
		"a review at its commit":         rec("review", "pr-1@"+shaA, at, on(shaA)),
		"a ticket that is its commit":    rec("ticket", shaA, at, on(shaA)),
		"a commit and more":              rec("ticket", "AUTH-88@"+shaA+"-a", at, on(shaA)),
		"a link with words":              rec("ticket", "AUTH-88", at, links("see:"+shaA)),
		"a link of 32 digits":            rec("ticket", "AUTH-88", at, links(shaA[:32])),
		"a link in upper case":           rec("ticket", "AUTH-88", at, links(strings.ToUpper(shaA))),
		"a key by a link":                rec("ticket", "AUTH-88", at, links(shaA, "AK"+"IA"+strings.Repeat("Q", 16))),
	} {
		_, err := ParseSourceRecord(recordJSON(t, r))
		if !errors.Is(err, ErrSourceRecord) || !strings.Contains(err.Error(), "secret-shaped") {
			t.Errorf("%s: error %v, want the refusal of a secret's shape", name, err)
			continue
		}
		if strings.Contains(err.Error(), shaA[:12]) {
			t.Errorf("%s: the refusal %q holds the value", name, err)
		}
	}
}
