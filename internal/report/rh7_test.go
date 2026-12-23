package report

import (
	"regexp"
	"testing"
)

// TestRH7_LessonsLineNamesWhoProposes: the lessons line never prints "0
// proposed". A lesson comes in at proposed by `rashomon learn import` or by
// `rashomon learn mine`, and each runs only when a person runs it, so a zero
// would read as a search that found nothing. With none proposed the line says
// so and names the two; with some proposed it names them as where those came
// from. It said "no lesson miner exists" until this, eight commits after the
// miner (4172f0ac). The approved and demoted counts, the fired clause and the
// two lines with no counts to read (no ledger opened, a ledger that did not
// check) are as before.
func TestRH7_LessonsLineNamesWhoProposes(t *testing.T) {
	zeroProposed := regexp.MustCompile(`(^|[^0-9])0 proposed`)
	// A learned-fact note names the lesson it carried, as the stored line's
	// key does (RC-9): the fired count is of the lessons the notes name.
	learned := func(seq int64) AutosteerNote {
		return AutosteerNote{Pattern: "learned-fact", Seq: seq, Learned: []string{"L-0004"}}
	}
	for _, c := range []struct {
		name string
		a    Autosteer
		want string
	}{
		// Controls: the same line before and after item 7.
		{"not_read", Autosteer{}, "not read here"},
		{"unchecked", Autosteer{Lessons: &AutosteerLessons{Proposed: 1, Unchecked: true}},
			"the ledger did not check, so all 1 read proposed (this project)"},
		// None proposed: the line names who proposes in place of a zero.
		{"empty_ledger", Autosteer{Lessons: &AutosteerLessons{}},
			"0 approved, 0 demoted (this project); none proposed by learn import or learn mine; none fired this session"},
		{"none_proposed_one_fired", Autosteer{Lessons: &AutosteerLessons{Approved: 2, Demoted: 1},
			Delivered: []AutosteerNote{learned(4), {Pattern: "regression-location", Seq: 5}}},
			"2 approved, 1 demoted (this project); none proposed by learn import or learn mine; 1 fired this session"},
		// Some proposed: each came in by learn import or by learn mine.
		{"imported", Autosteer{Lessons: &AutosteerLessons{Approved: 1, Proposed: 3}},
			"1 approved, 3 proposed by learn import or learn mine, 0 demoted (this project); none fired this session"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := lessonsText(&c.a)
			if got != c.want {
				t.Errorf("lessons line = %q, want %q", got, c.want)
			}
			if zeroProposed.MatchString(got) {
				t.Errorf("lessons line %q prints 0 proposed, which reads as a search that found nothing", got)
			}
		})
	}
}
