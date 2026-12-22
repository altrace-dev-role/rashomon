package shape

import "testing"

// TestJT2_ReadWhole: a test row read whole, from the words after its program
// as the tool reads them (buildToolRuns), is told apart from one found at its
// front, which a declared gate keys by its runner's row (verify's
// declaredGates, the gate-key ruling of 5:13 AM 12-22 on PR 454). A refused
// row, a word the tool reading cannot vouch for, and a line no test row
// names read as no whole read.
func TestJT2_ReadWhole(t *testing.T) {
	for _, c := range []struct {
		line string
		want bool
	}{
		{"mvn verify", true},
		{"mvn clean test", true},
		{"mvn -T 4 verify", true},
		{"./gradlew build", true},
		{"gradle clean test", true},
		{"./gradlew :app:test", true},
		{"timeout 600 mvn verify", true},
		{"mvn test", false},
		{"mvn -B test -q", false},
		{"./gradlew test", false},
		{"gradle test --tests Foo", false},
		{"mvn -DskipTests verify", false},
		{"mvn compile", false},
		{"go test ./...", false},
		{"make test", false},
		{"mvn 'verify'", false},
		{`mvn verify "`, false},
	} {
		if got := ReadWhole(c.line); got != c.want {
			t.Errorf("ReadWhole(%q) = %v, want %v", c.line, got, c.want)
		}
	}
}
