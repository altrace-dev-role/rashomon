package pagetext

import (
	"strings"
	"testing"
)

// A transcript may hold the tag that ends the page's data element.
func TestFillLetsNoValueCloseItsElement(t *testing.T) {
	b, err := Fill(`<script type="application/json">__DATA__</script>`, map[string]string{"said": "</script><img src=x onerror=1>"})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "</script>"); n != 1 || strings.Contains(string(b), "<img") {
		t.Errorf("the value escaped its element: %s", b)
	}
}

func TestRelativeKeepsToTheRoot(t *testing.T) {
	for p, want := range map[string]string{"/r/a/b": "a/b", "a/b": "a/b", "/elsewhere/a": "", "../a": "", "/r/../a": ""} {
		got, ok := Relative("/r", p)
		if ok != (want != "") || ok && got != want {
			t.Errorf("Relative(%q) = %q, %v, want %q", p, got, ok, want)
		}
	}
}
