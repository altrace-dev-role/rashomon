package trace

import (
	"reflect"
	"strings"
	"testing"
)

type listed struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

func elements(raw string) (got []listed, ok, cut bool) {
	list, ok := List[listed]([]byte(raw))
	var v listed
	for list.Next(&v) {
		got = append(got, v)
	}
	return got, ok, list.Cut()
}

// TestList_ReadsEachElementIntoAFreshValue: the elements come out in order,
// and one that leaves a field out does not keep the field of the one before
// it, though both are read into the same value. An element of another shape is
// passed over and the ones after it are still read. Break: do not zero the
// value between elements, or stop at the first element that does not read.
func TestList_ReadsEachElementIntoAFreshValue(t *testing.T) {
	got, ok, cut := elements(` [{"name":"a","n":1},{"name":"b"},"a string",{"name":7,"n":9},null,{"n":3}] `)
	want := []listed{{Name: "a", N: 1}, {Name: "b"}, {}, {N: 3}}
	if !ok || cut || !reflect.DeepEqual(got, want) {
		t.Errorf("elements = %+v, ok %v, cut %v\nwant %+v, a list read to its end", got, ok, cut, want)
	}
}

// TestList_WhatIsNoList: a null is a list of nothing, as it is where a list is
// decoded whole; an object, a string and no bytes at all are no list, and
// nothing is read of them. ListOrNone takes what a field declared as a list
// decodes without an error: a list, a null and no value.
func TestList_WhatIsNoList(t *testing.T) {
	for raw, want := range map[string]struct{ list, orNone bool }{
		`[]`: {true, true}, `[{"n":1}]`: {true, true}, `null`: {true, true}, ` null `: {true, true},
		``: {false, true}, `{"n":1}`: {false, false}, `"[]"`: {false, false}, `7`: {false, false},
	} {
		got, ok, cut := elements(raw)
		if ok != want.list || cut || (len(got) > 0) != (raw == `[{"n":1}]`) {
			t.Errorf("List(%q) = %+v, ok %v, cut %v; want ok %v", raw, got, ok, cut, want.list)
		}
		if got := ListOrNone([]byte(raw)); got != want.orNone {
			t.Errorf("ListOrNone(%q) = %v, want %v", raw, got, want.orNone)
		}
	}
}

// TestList_StopsAtMaxList: a list of exactly MaxList elements is read whole
// and is not cut; one element more and the reading stops at MaxList and says
// so, however many follow. Break: read every element, or report a full list
// as cut.
func TestList_StopsAtMaxList(t *testing.T) {
	for extra, wantCut := range map[int]bool{0: false, 1: true, 5000: true} {
		raw := "[" + strings.TrimSuffix(strings.Repeat(`{"n":1},`, MaxList+extra), ",") + "]"
		got, ok, cut := elements(raw)
		if !ok || cut != wantCut || len(got) != MaxList {
			t.Errorf("%d elements: read %d, ok %v, cut %v; want %d read and cut %v", MaxList+extra, len(got), ok, cut, MaxList, wantCut)
		}
	}
}

// TestList_HoldsNoMoreThanOneElement: a list of many empty elements is read
// without a slice of them: the memory a reading takes does not grow with the
// count, where decoding the list whole takes a value's size for each. Break:
// decode the list into a slice before handing its elements over.
func TestList_HoldsNoMoreThanOneElement(t *testing.T) {
	type wide struct {
		A, B, C, D, E, F, G, H string
	}
	raw := []byte("[" + strings.TrimSuffix(strings.Repeat(`{},`, MaxList), ",") + "]")
	read := 0
	allocs := testing.AllocsPerRun(5, func() {
		list, _ := List[wide](raw)
		var v wide
		for list.Next(&v) {
			read++
		}
	})
	if read == 0 || (!raceEnabled && allocs > 64) {
		t.Errorf("reading %d empty elements took %.0f allocations; want a handful, whatever the count", MaxList, allocs)
	}
}

// TestExecOrEdit: the classes whose answers the client words itself are a
// command run or driven and a file changed or written; a read, a search, an
// external tool and a tool the adapter does not know are not.
func TestExecOrEdit(t *testing.T) {
	yes := map[ActClass]bool{ActExec: true, ActExecControl: true, ActEdit: true, ActWrite: true}
	for c := ActOther; c <= ActExternal; c++ {
		if got := c.ExecOrEdit(); got != yes[c] {
			t.Errorf("ActClass(%d).ExecOrEdit() = %v, want %v", c, got, yes[c])
		}
	}
}
