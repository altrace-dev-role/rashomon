package host

import "testing"

// TestW8A4_OnlyASCIILettersFold: DNS folds A to Z and nothing else.
// strings.ToLower folds U+212A, the Kelvin sign, to "k" and U+0130, the
// dotted capital I, to "i", so a name spelled with either came back as the
// ASCII name it is not and compared equal to a host that was never named.
// Such a name is returned as written, its ASCII letters alone in lower
// case. Break: lower-case the host with strings.ToLower.
func TestW8A4_OnlyASCIILettersFold(t *testing.T) {
	for _, tc := range []struct{ in, want, not string }{
		{"pyp\u0130.org", "pyp\u0130.org", "pypi.org"},
		{"PYP\u0130.ORG", "pyp\u0130.org", "pypi.org"},
		{"\u212Aubernetes.io", "\u212Aubernetes.io", "kubernetes.io"},
		{"https://\u212AUBERNETES.io:443/x", "\u212Aubernetes.io", "kubernetes.io"},
		{"B\u00DCCHER.Example", "b\u00DCcher.example", ""},
		{"b\u00FCcher.example", "b\u00FCcher.example", ""},
	} {
		got, ok := Canonical(tc.in)
		if !ok || got != tc.want {
			t.Errorf("Canonical(%q) = %q, %v; want %q", tc.in, got, ok, tc.want)
		}
		if got == tc.not {
			t.Errorf("Canonical(%q) = %q: a rune outside ASCII folded into an ASCII letter", tc.in, got)
		}
		if again, ok := Canonical(got); !ok || again != got {
			t.Errorf("Canonical(%q) = %q, %v; want the fixed point %q", got, again, ok, got)
		}
		if name, ok := CanonicalName(tc.in); !ok || name != tc.want {
			t.Errorf("CanonicalName(%q) = %q, %v; want %q", tc.in, name, ok, tc.want)
		}
	}
}

// TestW8A4_LowerASCII: the 26 letters and no other byte, and a name already
// in lower case costs no copy.
func TestW8A4_LowerASCII(t *testing.T) {
	for in, want := range map[string]string{
		"":                   "",
		"pypi.org":           "pypi.org",
		"PyPI.ORG":           "pypi.org",
		"A-Z_0.9@[`{":        "a-z_0.9@[`{",
		"\u0130\u212A\u00DC": "\u0130\u212A\u00DC",
	} {
		if got := lowerASCII(in); got != want {
			t.Errorf("lowerASCII(%q) = %q, want %q", in, got, want)
		}
	}
	if n := testing.AllocsPerRun(100, func() { _ = lowerASCII("registry.npmjs.org") }); n != 0 {
		t.Errorf("lowerASCII of a lower-case name allocates %v times, want 0", n)
	}
}
