package lang

import "testing"

func TestMarkedOf(t *testing.T) {
	for _, c := range []struct {
		path string
		want Marked
	}{
		{"a/b_test.go", MarkedGo},
		{"A/B_TEST.GO", MarkedGo},
		{"tests/test_a.py", MarkedPython},
		{"tests/test_a.PY", MarkedPython},
		{"a.js", MarkedJS}, {"a.jsx", MarkedJS}, {"a.mjs", MarkedJS}, {"a.cjs", MarkedJS},
		{"a.test.ts", MarkedJS}, {"a.TSX", MarkedJS}, {"a.mts", MarkedJS}, {"a.cts", MarkedJS},
		{"src/lib.rs", MarkedRust},
		{"ATest.java", MarkedJVM}, {"a.kt", MarkedJVM}, {"a.kts", MarkedJVM}, {"a.scala", MarkedJVM}, {"a.groovy", MarkedJVM},
		{"a_spec.rb", MarkedRuby}, {"ATest.php", MarkedPHP}, {"ATests.cs", MarkedDotNet}, {"a.fs", MarkedDotNet},
		{"a.css", NotMarked}, {"a.json", NotMarked},
		{"a_test.pyc", NotMarked},
		{"a.go.txt", NotMarked},
		{"go", NotMarked},
		{"", NotMarked},
	} {
		if got := MarkedOf([]byte(c.path)); got != c.want {
			t.Errorf("MarkedOf(%q) = %d, want %d", c.path, got, c.want)
		}
	}
}
