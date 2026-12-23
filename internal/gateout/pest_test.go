package gateout

import "testing"

// The row for Pest, which reads php artisan test too: Laravel runs PHPUnit or
// Pest and prints the run through the printer Pest uses (Collision), so the two
// have one summary. It has two forms. In a terminal, and in a pipe, it is
// Collision's recap ("  Tests:    1 failed, 1 passed (2 assertions)"), which
// Pest 4 and artisan write with colour codes even into a pipe. Under an agent
// (CLAUDECODE is set) an application that has laravel/pao, as a new Laravel 13
// application does, prints one line of JSON in its place.
//
// Every file under testdata/pest is a real run, its stdout and stderr together,
// recorded on macOS with PHP 8.4.23, with the project's directory written ~:
//   - pest4-*: vendor/bin/pest, Pest 4.7.8 and Collision 8.10.0;
//   - pest3-*: vendor/bin/pest, Pest 3.8.7;
//   - artisan-*: php artisan test on PHPUnit 12.5.50, Laravel 13.49.0;
//   - artisan-agent-*, pest-agent-*: the same two commands in a Laravel
//     application with CLAUDECODE set, laravel/pao 1.1.7.
// The exits: a failure, a parse error and, but for Pest 3, a filter that matches
// no test end 1, a thrown error ends 2, and every other run ends 0.

// TestPHP1_PestIsReadByItsRecap: each file reads as the same kind by its own
// row, by the row's other word, through npm and as a wrapper's output. A run
// whose every test was skipped, is still to be written, is incomplete or
// asserted nothing is an empty run, as is one that found no test, whatever its
// exit; a parse error prints no summary. Break: drop a pattern of the row or
// the colour codes between its words, count passed on the JSON line, which
// counts an incomplete test, or give the row no signature.
func TestPHP1_PestIsReadByItsRecap(t *testing.T) {
	for _, tc := range []struct{ file, kind string }{
		{"pest4-pass", "summary_pass"}, {"pest4-par", "summary_pass"}, {"pest4-mix", "summary_pass"}, {"pest4-filter", "summary_pass"},
		{"pest4-fail", "summary_fail"}, {"pest4-parfail", "summary_fail"}, {"pest4-err", "summary_fail"},
		{"pest4-bail", "summary_fail"}, {"pest4-compact", "summary_fail"},
		{"pest4-skip", "empty_run"}, {"pest4-todo", "empty_run"}, {"pest4-inc", "empty_run"}, {"pest4-risky", "empty_run"},
		{"pest3-pass", "summary_pass"}, {"pest3-par", "summary_pass"}, {"pest3-mix", "summary_pass"}, {"pest3-fail", "summary_fail"},
		{"artisan-pass", "summary_pass"}, {"artisan-mix", "summary_pass"},
		{"artisan-fail", "summary_fail"}, {"artisan-err", "summary_fail"}, {"artisan-noansi", "summary_fail"},
		{"artisan-skip", "empty_run"}, {"artisan-inc", "empty_run"}, {"artisan-risky", "empty_run"},
		{"artisan-agent-pass", "summary_pass"}, {"artisan-agent-mix", "summary_pass"},
		{"artisan-agent-fail", "summary_fail"}, {"artisan-agent-err", "summary_fail"},
		{"artisan-agent-skip", "empty_run"}, {"artisan-agent-inc", "empty_run"}, {"artisan-agent-risky", "empty_run"},
		{"artisan-agent-none", "empty_run"}, {"artisan-agent-nomatch", "empty_run"},
		{"pest-agent-pass", "summary_pass"}, {"pest-agent-par", "summary_pass"}, {"pest-agent-mix", "summary_pass"},
		{"pest-agent-fail", "summary_fail"}, {"pest-agent-parfail", "summary_fail"}, {"pest-agent-err", "summary_fail"},
		{"pest-agent-skip", "empty_run"}, {"pest-agent-todo", "empty_run"}, {"pest-agent-inc", "empty_run"}, {"pest-agent-risky", "empty_run"},
		{"pest-agent-none", "empty_run"}, {"pest-agent-nomatch", "empty_run"},
	} {
		data := recorded(t, "pest", tc.file+".txt")
		for _, program := range []string{"pest", "artisan", "npm", Wrapper} {
			t.Run(program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", program, data), tc.kind, "pest", nil)
			})
		}
	}
}

// TestPHP1_AnOutputWithNoRecapSaysNothing: a parse error, in either form, and a
// migration print no summary of a run, and "No tests found." is the row's word
// only where the run is its own, since it signs no other program's output.
// Break: read a JSON line with no result, or sign the row by the empty line.
func TestPHP1_AnOutputWithNoRecapSaysNothing(t *testing.T) {
	for _, file := range []string{"pest4-bad", "pest-agent-bad", "artisan-migrate"} {
		data := recorded(t, "pest", file+".txt")
		want(t, Classify("test", "pest", data), "no_summary", "pest", nil)
		want(t, Classify("test", Wrapper, data), "no_summary", Wrapper, nil)
	}
	for _, file := range []string{"pest4-none", "pest4-nomatch", "pest3-none", "pest3-nomatch", "artisan-none", "artisan-nomatch"} {
		data := recorded(t, "pest", file+".txt")
		want(t, Classify("test", "pest", data), "empty_run", "pest", nil)
		want(t, Classify("test", Wrapper, data), "no_summary", Wrapper, nil)
	}
}

// TestPHP1_TheRecapIsReadWhole: Collision counts the tests by outcome, in one
// order, then the assertions, and the line passes only with a passed count and
// no failed one. The cases are from Collision's and laravel/pao's source, not
// recorded, but for the plain forms the recorded files have. A test that
// raised a deprecation, a warning or a notice is counted under that word and
// not as passed, so a line with only those says nothing. A risky test that made
// an assertion ran one, so only "(0 assertions" makes it none. Break: read a
// line by its start, take any outcome as passed, or read a count of none.
func TestPHP1_TheRecapIsReadWhole(t *testing.T) {
	const j = `{"tool":"phpunit","result":"passed",`
	for _, tc := range []struct{ name, line, kind string }{
		{"passed", "  Tests:    2 passed (2 assertions)", "summary_pass"},
		{"every outcome but failed", "  Tests:    1 deprecated, 1 warning, 1 risky, 1 incomplete, 1 notice, 2 todos, 1 skipped, 3 passed (4 assertions)", "summary_pass"},
		{"an extra a plugin adds", "  Tests:    2 passed (2 assertions, 1 snapshot)", "summary_pass"},
		{"ten failed", "  Tests:    10 failed (0 assertions)", "summary_fail"},
		{"failed after another outcome", "  Tests:    1 deprecated, 1 failed, 3 passed (4 assertions)", "summary_fail"},
		{"a failed line cut off", "  Tests:    1 failed, 1 pas", "summary_fail"},
		{"a passed line cut off", "  Tests:    2 passed (2 asser", "no_summary"},
		{"a failed count of none", "  Tests:    0 failed, 2 passed (2 assertions)", "no_summary"},
		{"a passed count of none", "  Tests:    0 passed (0 assertions)", "no_summary"},
		{"skipped and todo", "  Tests:    2 todos, 1 skipped (0 assertions)", "empty_run"},
		{"incomplete after an assertion", "  Tests:    1 incomplete (1 assertions)", "empty_run"},
		{"risky with an assertion", "  Tests:    1 risky (1 assertions)", "no_summary"},
		{"risky beside skipped", "  Tests:    1 risky, 1 skipped (0 assertions)", "empty_run"},
		{"only deprecated", "  Tests:    3 deprecated (3 assertions)", "no_summary"},
		{"not indented", "Tests:    2 passed (2 assertions)", "no_summary"},
		{"goes on", "  Tests:    2 passed (2 assertions) and more", "no_summary"},
		{"json, three kinds unchecked", j + `"tests":3,"passed":2,"assertions":0,"duration_ms":2,"skipped":1,"incomplete":1,"risky":1}`, "empty_run"},
		{"json, one of three passed", j + `"tests":3,"passed":2,"assertions":1,"duration_ms":2,"skipped":1,"incomplete":1}`, "summary_pass"},
		{"json, risky with an assertion", j + `"tests":1,"passed":1,"assertions":1,"duration_ms":2,"risky":1}`, "summary_pass"},
		{"json, more unchecked than tests", j + `"tests":1,"passed":1,"assertions":0,"duration_ms":2,"skipped":1,"incomplete":1}`, "no_summary"},
		{"json, no test and another word", j + `"tests":0,"passed":0,"assertions":0,"duration_ms":0,"raw":["x"]}`, "no_summary"},
		{"json cut off", j + `"tests":3,"passed":3,"assertions":3,"dur`, "no_summary"},
		{"json, failed with no test that did", `{"tool":"phpunit","result":"failed","tests":1,"passed":1,"assertions":0,"duration_ms":1,"risky":1}`, "summary_fail"},
		{"json in paratest's name", `{"tool":"paratest","result":"passed","tests":2,"passed":2,"assertions":2,"duration_ms":9}`, "summary_pass"},
		{"json of another tool", `{"tool":"phpstan","result":"passed","tests":2,"passed":2,"assertions":2,"duration_ms":9}`, "no_summary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", "pest", []byte(tc.line+"\n")), tc.kind, "pest", nil)
		})
	}
}
