package shape

import "testing"

// jt3Fields is what a Bash line's record says of a runner: its verb class,
// status_masked and runner_kind, a nil one shown as <nil>.
func jt3Fields(t *testing.T, cmd string) [3]string {
	t.Helper()
	s := Derive("Bash", bashInput(t, cmd), benchKey)
	return [3]string{s.VerbClass, mo1Word(s.StatusMasked), mo1Word(s.RunnerKind)}
}

// TestJT3_DefineApartReadsAsJoined: Maven's parser takes the word after a bare
// -D or --define as its value, so `mvn test -D skipTests` skips the tests as
// `mvn test -DskipTests` does, and `mvn test -D maven.test.failure.ignore`
// hides their status as the joined word does (Java test commands card, R3:
// M35 to M37). Each line apart reads exactly as its joined twin, whose own
// reading the matcher pin and the masked tests hold. Break: read -D by its
// own word, in refusesRun or in rowOf's hiding check.
func TestJT3_DefineApartReadsAsJoined(t *testing.T) {
	for _, c := range []struct{ apart, joined string }{
		{"mvn test -D skipTests", "mvn test -DskipTests"},                                 // M35
		{"mvn test -D maven.test.failure.ignore", "mvn test -Dmaven.test.failure.ignore"}, // M36
		{"mvn -D skipTests install", "mvn -DskipTests install"},                           // M37
		{"mvn test --define skipTests", "mvn test -DskipTests"},                           // the long spelling
		{"mvn test -D maven.test.skip", "mvn test -Dmaven.test.skip"},                     // each skip property
		{"mvn test -D maven.test.skip.exec", "mvn test -Dmaven.test.skip.exec"},
		{"mvnw test -D skipTests", "mvnw test -DskipTests"}, // the wrapper
		{"mvnw test -D maven.test.failure.ignore", "mvnw test -Dmaven.test.failure.ignore"},
		{"mvn test -D skipTests=TRUE", "mvn test -DskipTests=TRUE"},                           // a value Java reads as true
		{"mvn test -D skipTests=false", "mvn test -DskipTests=false"},                         // and one it reads as false
		{"mvn test -D maven.test.failure.ignore=1", "mvn test -Dmaven.test.failure.ignore=1"}, // 1 is not true to Java
	} {
		if got, want := jt3Fields(t, c.apart), jt3Fields(t, c.joined); got != want {
			t.Errorf("%q reads (verb, masked, kind) %v, want %v as %q reads", c.apart, got, want, c.joined)
		}
	}
}

// TestJT3_ApartIsNotARunOfTheTests: the twins above could agree by both being
// read as a plain test run; these show the joined word is read. A skip
// property apart leaves no test run of the line's runner (runner_kind is not
// test's), and the ignore property apart masks the run that plain `mvn test`
// does not.
func TestJT3_ApartIsNotARunOfTheTests(t *testing.T) {
	plain := jt3Fields(t, "mvn test")
	if plain[2] != RunnerTest || plain[1] != MaskedNone {
		t.Fatalf("mvn test reads (verb, masked, kind) %v, want a test run, unmasked", plain)
	}
	if got := jt3Fields(t, "mvn test -D skipTests"); got[2] == RunnerTest || got[0] == VerbTest {
		t.Errorf("mvn test -D skipTests reads (verb, masked, kind) %v: a run of the tests, but they are skipped", got)
	}
	if got := jt3Fields(t, "mvn test -D maven.test.failure.ignore"); got[1] == MaskedNone {
		t.Errorf("mvn test -D maven.test.failure.ignore reads (verb, masked, kind) %v: unmasked, but a failure ends 0", got)
	}
	if got := jt3Fields(t, "mvnw test -D maven.test.failure.ignore"); got[1] == MaskedNone {
		t.Errorf("mvnw test -D maven.test.failure.ignore reads (verb, masked, kind) %v: unmasked, but a failure ends 0", got)
	}
}

// TestJT3_DefineAloneIsAPlainRun: a -D with no word after it, or with a word
// that names no property mavenSkip or the hiding check reads, leaves the line
// a plain run of the tests; one last on the line reads past nothing. Break:
// read past the end of the arguments.
func TestJT3_DefineAloneIsAPlainRun(t *testing.T) {
	plain := jt3Fields(t, "mvn test")
	for _, cmd := range []string{
		"mvn test -D",
		"mvn test --define",
		"mvn test -D -X",
		"mvn test -D skip",
		"mvn test -D project.version=1",
	} {
		if got := jt3Fields(t, cmd); got != plain {
			t.Errorf("%q reads (verb, masked, kind) %v, want %v as mvn test reads", cmd, got, plain)
		}
	}
}
