package slot

import (
	"errors"
	"strings"
	"testing"
)

// TestValidateShapeEqualsCheckShape: ValidateShape returns what checkShape
// returns, nil or the same refusal, on one input per shape rule, refused
// and admitted, on every path the secret tests keep, and on every value of
// secretShaped.
func TestValidateShapeEqualsCheckShape(t *testing.T) {
	part128 := strings.Repeat("a", 128)
	part129 := strings.Repeat("a", 129)
	path256 := strings.Repeat("abcdefg/", 31) + "abcdefgh"
	path257 := strings.Repeat("abcdefg/", 31) + "abcdefghi"
	refused := []Path{"", Path(path257), "/abs", ".", "..", "a/./b", "a/../b", "-x", "a/-x", "a b", "caf\xc3\xa9", "a\x1bb", "a\xffb", Path(part129), "a/", "a//b", "user:token@host"}
	admitted := []Path{"a", "internal/recap", "a.b/c@d+e-f_g", "...", ".hidden", "a/.b", "x-", Path(part128), Path(path256)}
	for _, p := range refused {
		if p.checkShape() == nil {
			t.Errorf("Path(%q).checkShape() = nil, want a refusal", p)
		}
	}
	for _, p := range admitted {
		if err := p.checkShape(); err != nil {
			t.Errorf("Path(%q).checkShape() = %v, want nil", p, err)
		}
	}
	var all []Path
	all = append(all, refused...)
	all = append(all, admitted...)
	all = append(all, ordinaryPaths...)
	all = append(all, identifierPaths...)
	for _, s := range secretShaped {
		all = append(all, Path(s))
	}
	for _, p := range all {
		got, want := p.ValidateShape(), p.checkShape()
		if (got == nil) != (want == nil) {
			t.Errorf("Path(%q): ValidateShape() = %v, checkShape() = %v", p, got, want)
			continue
		}
		if got != nil && got.Error() != want.Error() {
			t.Errorf("Path(%q): ValidateShape() = %v, checkShape() = %v", p, got, want)
		}
	}
}

// TestValidateShapeRunsNoSecretCheck: a path clean in shape that the
// secret checks refuse passes ValidateShape while Validate refuses it, for
// every value of secretShaped clean in shape (the deny list and the key
// run, at least 17 of them) and for samples the entropy test refuses.
func TestValidateShapeRunsNoSecretCheck(t *testing.T) {
	hex64 := strings.Repeat("0123456789abcdef", 4)
	config64 := "config/" + hex64
	samples := []Path{"tokens/q8Zr4LmP0xT7vK2nW9yB3cHd.json", "objects/DA39A3EE5E6B4B0D3255BFEF95601890AFD80709", Path(config64)}
	clean := 0
	for _, s := range secretShaped {
		if Path(s).checkShape() != nil {
			continue
		}
		clean++
		samples = append(samples, Path(s))
	}
	if clean < 17 {
		t.Fatalf("%d values of secretShaped are clean in shape, want at least 17: the rows below would test fewer", clean)
	}
	for _, p := range samples {
		if err := p.Validate(); !errors.Is(err, ErrSecretShaped) {
			t.Errorf("Path(%q).Validate() = %v, want ErrSecretShaped: the row needs a secret-shaped path", p, err)
		}
		if err := p.ValidateShape(); err != nil {
			t.Errorf("Path(%q).ValidateShape() = %v, want nil: it ran a secret check", p, err)
		}
	}
}
