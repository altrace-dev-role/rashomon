package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// lnCases is a family or Unit name and its ledger column (TREENAME1): bare
// where the name prints and holds no space, double quote or backslash, a
// printable name outside ASCII included; Go-quoted where it does not print
// (a control byte, a bad byte, a format rune, a space other than ASCII's)
// or holds one of the three.
var lnCases = []struct{ name, want string }{
	{"go-test", "go-test"},
	{"spec:unit", "spec:unit"},
	{"pkg/sub.x", "pkg/sub.x"},
	{"caf\xc3\xa9", "caf\xc3\xa9"},
	{"a\nb", `"a\nb"`},
	{"a\tb", `"a\tb"`},
	{"a\x1bb", `"a\x1bb"`},
	{"a\xffb", `"a\xffb"`},
	{"a\xe2\x80\xaeb", `"a\u202eb"`},
	{"a\xc2\xa0b", `"a\u00a0b"`},
	{"a\"b", `"a\"b"`},
	{"\"go\"", `"\"go\""`},
	{"a\\b", `"a\\b"`},
	{"a b", `"a b"`},
}

// lnColumn splits s after its first column: a column that opens with a
// double quote is read to its closing quote and unquoted, and a bare one
// runs to the next space or newline. The second result is what follows.
func lnColumn(s string) (string, string, error) {
	if !strings.HasPrefix(s, `"`) {
		i := strings.IndexAny(s, " \n")
		if i < 0 {
			return s, "", nil
		}
		return s[:i], s[i:], nil
	}
	q, err := strconv.QuotedPrefix(s)
	if err != nil {
		return "", s, err
	}
	col, err := strconv.Unquote(q)
	return col, strings.TrimPrefix(s, q), err
}

// TestLedgerRowQuotesNames: the family column of a session row, and the
// family and Unit columns of a turn row, print each name of lnCases as its
// want, so both of ledgerRow's ledgerName calls are held (TREENAME1).
func TestLedgerRowQuotesNames(t *testing.T) {
	for _, c := range lnCases {
		o := verify.Obligation{ID: "id1", Scope: verify.ScopeSession, Kind: verify.GateAfterWrite, Source: "gate", State: verify.ObligationMet}
		want := "id1 session gate_after_write gate met - " + c.want + "\n"
		if got := ledgerRow(o, c.name, verify.Window{}); got != want {
			t.Errorf("session row, family %q: got %q, want %q", c.name, got, want)
		}
		o.Scope = verify.ScopeTurn
		o.Unit = c.name
		want = "id1 turn gate_after_write gate met - " + c.want + " 7 " + c.want + "\n"
		if got := ledgerRow(o, c.name, verify.Window{From: 7}); got != want {
			t.Errorf("turn row, family and Unit %q: got %q, want %q", c.name, got, want)
		}
	}
}

// TestLedgerRowNamesReadBack: on a turn row, the family and Unit columns
// read back by lnColumn to the name given, for every one-byte name and
// every name of lnCases, so no bare column reads as a quoted one or ends
// early; and exactly 92 one-byte names print bare, the printable ASCII
// bytes but space, double quote and backslash (TREENAME1).
func TestLedgerRowNamesReadBack(t *testing.T) {
	var names []string
	for b := 0; b < 256; b++ {
		names = append(names, string([]byte{byte(b)}))
	}
	for _, c := range lnCases {
		names = append(names, c.name)
	}
	bare := 0
	for _, name := range names {
		o := verify.Obligation{ID: "id1", Scope: verify.ScopeTurn, Kind: verify.GateAfterWrite, Source: "gate", State: verify.ObligationMet, Unit: name}
		row := ledgerRow(o, name, verify.Window{From: 7})
		rest, ok := strings.CutPrefix(row, "id1 turn gate_after_write gate met - ")
		if !ok {
			t.Errorf("name %q: row %q does not open with the six fixed columns", name, row)
			continue
		}
		if len(name) == 1 && !strings.HasPrefix(rest, `"`) {
			bare++
		}
		family, rest, err := lnColumn(rest)
		if err != nil {
			t.Errorf("name %q: family column of %q: %v", name, row, err)
			continue
		}
		rest, ok = strings.CutPrefix(rest, " 7 ")
		if !ok {
			t.Errorf("name %q: row %q has no From column after the family", name, row)
			continue
		}
		unit, rest, err := lnColumn(rest)
		if err != nil {
			t.Errorf("name %q: Unit column of %q: %v", name, row, err)
			continue
		}
		if rest != "\n" {
			t.Errorf("name %q: row %q leaves %q after the Unit", name, row, rest)
		}
		if family != name || unit != name {
			t.Errorf("name %q: row %q reads back family %q, Unit %q", name, row, family, unit)
		}
	}
	if bare != 92 {
		t.Errorf("%d one-byte names printed bare, want 92", bare)
	}
}
