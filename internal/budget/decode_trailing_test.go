package budget

import "testing"

// TestW8A4_DecodeRefusesASecondValue: a Decoder stops at the end of the
// first JSON value, so whatever followed it -- a second object from two
// files joined, the tail of a merge -- was never read and was dropped
// without a word. Decode reads one value and blanks. Break: return after
// the first Decode.
func TestW8A4_DecodeRefusesASecondValue(t *testing.T) {
	const one = `{"budgets_version": 1, "go_version": "go1.27.2"}`
	for _, ok := range []string{one, one + "\n", " \t\r\n" + one + " \n\n"} {
		if b, err := Decode([]byte(ok)); err != nil || b.Version != 1 {
			t.Errorf("Decode(%q) = version %d, %v; want the one value read", ok, b.Version, err)
		}
	}
	for _, bad := range []string{one + one, one + "\n" + `{"budgets_version": 2}`, one + " null", one + " 0", one + "]", one + "}", one + " x"} {
		if b, err := Decode([]byte(bad)); err == nil {
			t.Errorf("Decode(%q) = version %d and no error; want the text after the first value refused", bad, b.Version)
		}
	}
}
