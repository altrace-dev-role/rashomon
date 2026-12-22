package shape

import (
	"encoding/json"
	"testing"
)

// The Java test commands card's Maven and Gradle rows as RulesVersion 24
// reads them (repairs R1, R2, R4, R5 and R6; R7 held): a line whose test
// row's words are not at its front is read word by word, as the tool reads
// it (buildToolRuns). A run of the tests, read whole, records what `mvn test`
// records; a run that does not run them, or a line the reader does not name,
// records the build 1.2 records; a hiding flag anywhere on a run of the tests
// masks it.
var (
	jt1Run   = [3]string{VerbTest, MaskedNone, RunnerTest}
	jt1Build = [3]string{VerbExecute, MaskedNone, RunnerBuild}
	jt1Mask  = [3]string{VerbExecute, MaskedTest, RunnerTest}
)

// TestJT1_TheCardsRowsReadAsTheToolRunsThem: each row of the card, by its id,
// reads as the tool runs it. Break: read only test as Maven's tests (R1), let
// an option's value be a goal (R2), read a plugin goal as its phase (R5), read
// past -x test (R6), read past an option on no list, or read the arguments
// from where the positional search stopped (R4).
func TestJT1_TheCardsRowsReadAsTheToolRunsThem(t *testing.T) {
	for _, c := range []struct {
		row, cmd string
		want     [3]string
	}{
		// Maven: a phase from test on runs the tests (R1).
		{"M16", "mvn clean test", jt1Run},
		{"M17", "./mvnw clean test", jt1Run},
		{"M18", "mvn verify", jt1Run},
		{"M19", "mvn clean install", jt1Run},
		{"M20", "mvn -Dtest=X test", jt1Run},
		{"M21", "mvn clean package", jt1Run},
		{"M22", "mvn deploy", jt1Run},
		{"M23", "mvn prepare-package", jt1Run},
		{"M24", "mvn integration-test", jt1Run},
		{"M25", "mvn dependency:tree package", jt1Run},
		{"M26", "mvn -V test", jt1Run},
		{"M27", "mvn --batch-mode test", jt1Run},
		{"M28", "mvn -T 4 test", jt1Run},
		{"M28", "mvn -T4 test", jt1Run},
		{"M28", "mvn --threads=4 test", jt1Run},
		{"M29", "mvn -o test", jt1Run},
		{"M29", "mvn -ntp test", jt1Run},
		{"M30", "mvn -fae test", jt1Run},
		{"M31", "mvn -pl core -am test", jt1Run},
		{"M32", "mvn -P ci test", jt1Run},
		{"M34", "mvn -DskipTests=false install", jt1Run},
		{"R1", "mvn verify site", jt1Run},
		// Maven: no phase from test on, a plugin goal (R5), an option's value
		// (R2), and a line the reader does not name.
		{"M13", "mvn surefire:test", jt1Build},
		{"M14", "mvn failsafe:integration-test", jt1Build},
		{"M15", "mvn compile", jt1Build},
		{"M15", "mvn test-compile", jt1Build},
		{"M33", "mvn -f app/pom.xml test", jt1Build},
		{"M38", "mvn -P test compile", jt1Build},
		{"M38", "mvn -pl test compile", jt1Build},
		{"R4", "mvn -DskipTests install", jt1Build},
		{"R4", "mvn -D skipTests test", jt1Build},
		{"R4", "mvn clean test -DskipTests", jt1Build},
		{"L", "mvn foo test", jt1Build},
		{"L", `mvn clean "test"`, jt1Build},
		{"L", "mvn --define=skipTests clean test", jt1Build},
		{"L", "mvn clean -P", jt1Build},
		{"L", "mvn -B=true clean test", jt1Build},
		// Maven: a hiding flag anywhere on a run of the tests.
		{"R4", "mvn clean test -fn", jt1Mask},
		{"R4", "mvn -fn clean install", jt1Mask},
		{"R4", "mvn -D maven.test.failure.ignore test", jt1Mask},
		{"R4", "mvn verify -Dmaven.test.failure.ignore=true", jt1Mask},
		// Gradle: test, check or build, by name or project path, runs the
		// tests.
		{"G15", "./gradlew clean test", jt1Run},
		{"G16", "./gradlew build", jt1Run},
		{"G17", "./gradlew check", jt1Run},
		{"G18", "./gradlew :app:test", jt1Run},
		{"G19", "./gradlew app:test", jt1Run},
		{"G20", "./gradlew clean build", jt1Run},
		{"G21", "./gradlew assemble test", jt1Run},
		{"G22", "./gradlew --continue test", jt1Run},
		{"G23", "./gradlew -q test", jt1Run},
		{"G24", "./gradlew --offline test", jt1Run},
		{"G26", "./gradlew clean test --tests X", jt1Run},
		{"R6", "./gradlew build -x javadoc", jt1Run},
		{"R1", "gradle build javadoc", jt1Run},
		// Gradle: no task that runs them, one left out (R6), a task named by a
		// prefix (L5), and a directory option on no list (R7, held).
		{"G07", "./gradlew build -x test", jt1Build},
		{"G08", "./gradlew assemble", jt1Build},
		{"G09", "./gradlew testClasses", jt1Build},
		{"G13", "./gradlew che", jt1Build},
		{"G25", "./gradlew -p app test", jt1Build},
		{"G27", "./gradlew build -x check", jt1Build},
		{"G28", "./gradlew build --exclude-task test", jt1Build},
		{"G28", "./gradlew build --exclude-task=test", jt1Build},
		{"R6", "./gradlew build -x :app:test", jt1Build},
	} {
		if got := jt3Fields(t, c.cmd); got != c.want {
			t.Errorf("%s %q reads (verb, masked, kind) %v, want %v", c.row, c.cmd, got, c.want)
		}
	}
}

// TestJT1_NoRunIsNamed: a line that asks the tool its version, a dry run or
// watch mode runs nothing to judge, so no runner is named. `mvn -version` is
// Maven's `--version` (R4, M39). Break: drop -version from mvn's notARun.
func TestJT1_NoRunIsNamed(t *testing.T) {
	for _, c := range []struct{ row, cmd string }{
		{"M39", "mvn -version"},
		{"M39", "mvn clean test -version"},
		{"G10", "./gradlew --dry-run test"},
		{"G10", "./gradlew test -m"},
		{"G10", "./gradlew clean test --dry-run"},
		{"G11", "./gradlew test --continuous"},
		{"G12", "./gradlew --version"},
		{"G12", "./gradlew -v"},
	} {
		if got := jt3Fields(t, c.cmd); got[2] != "<nil>" {
			t.Errorf("%s %q reads (verb, masked, kind) %v, want no runner", c.row, c.cmd, got)
		}
	}
}

// TestJT1_AWholeReadIsThePositionalReading: a line read whole records what
// the same run with the test row's words at its front records, refusals and
// hiding flags included, so the reader adds a reading and changes none.
// Break: read the arguments from where the positional search stopped.
func TestJT1_AWholeReadIsThePositionalReading(t *testing.T) {
	for _, c := range []struct{ whole, front string }{
		{"mvn clean test", "mvn test"},
		{"mvn -T 4 test", "mvn test -T 4"},
		{"mvn clean test -DskipTests", "mvn test -DskipTests"},
		{"mvn clean test -fn", "mvn test -fn"},
		{"mvn clean test -v", "mvn test -v"},
		{"./gradlew clean test", "./gradlew test"},
		{"./gradlew clean test --dry-run", "./gradlew test --dry-run"},
		{"./mvnw clean verify", "./mvnw test"},
	} {
		if got, want := jt3Fields(t, c.whole), jt3Fields(t, c.front); got != want {
			t.Errorf("%q reads (verb, masked, kind) %v, want %v as %q reads", c.whole, got, want, c.front)
		}
	}
}

// TestJT1_AWholeReadKeysAsTheTestRow: a run read whole binds the gate the
// inferred gate names (`mvn test`, `gradle test`), as the test row does.
// Break: key a whole read by its words.
func TestJT1_AWholeReadKeysAsTheTestRow(t *testing.T) {
	keyOf := func(line string) string {
		t.Helper()
		input, err := json.Marshal(map[string]string{"command": line})
		if err != nil {
			t.Fatal(err)
		}
		s := Derive("Bash", input, []byte("k"))
		name := ""
		if s.RunnerName != nil {
			name = *s.RunnerName
		}
		k, ok := RunnerKey(name, s.RunnerDigest)
		if !ok {
			t.Fatalf("%q: no runner key", line)
		}
		return k
	}
	for _, c := range []struct{ gate, run string }{
		{"mvn test", "mvn clean test"},
		{"mvn test", "./mvnw clean verify"},
		{"mvn test", "mvn -T 4 install"},
		{"gradle test", "./gradlew :app:test"},
		{"gradle test", "./gradlew clean build"},
	} {
		if keyOf(c.gate) != keyOf(c.run) {
			t.Errorf("%q does not key as the gate %q", c.run, c.gate)
		}
	}
}
