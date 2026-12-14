package pylite

import (
	"slices"
	"strings"
	"testing"
)

// sqlKeywords is a sorted slice that tableName searches (RES-2: a map literal
// is built at every start of the binary). These tests ask that it holds the
// words of the map it replaced, no more and no fewer, as init_static_oracle_test.go
// copies that map from 47c38977.

// A word of the map is found, the list holds nothing else, and a word that is
// no key of the map (a lower-case word, a near miss, a longer word, the empty
// string) is not found and is no keyword to tableName.
func TestInitStatic_SQLKeywordsAreTheWordsOfTheOldMap(t *testing.T) {
	member := func(w string) bool {
		_, ok := slices.BinarySearch(sqlKeywords, w)
		return ok
	}
	for k, v := range sqlKeywordsOracle {
		if !v {
			t.Errorf("the 47c38977 map holds %q as false: the oracle is not a set of keywords", k)
		}
		if !member(k) {
			t.Errorf("%q is a keyword of the 47c38977 map and the list does not hold it", k)
		}
		if tableName(k) {
			t.Errorf("tableName(%q) = true; a keyword is no table's name", k)
		}
	}
	if len(sqlKeywords) != len(sqlKeywordsOracle) {
		t.Errorf("the list holds %d words; the 47c38977 map holds %d", len(sqlKeywords), len(sqlKeywordsOracle))
	}
	for _, w := range sqlKeywords {
		if !sqlKeywordsOracle[w] {
			t.Errorf("%q is in the list and is no keyword of the 47c38977 map", w)
		}
	}
	if member("") {
		t.Error(`the list holds ""`)
	}
	for k := range sqlKeywordsOracle {
		// A case variant, a longer word and a near miss are plain names that
		// are no keyword: tableName keeps each of them.
		for _, w := range []string{strings.ToLower(k), k + "X", "X" + k, k[:len(k)-1]} {
			if sqlKeywordsOracle[w] {
				continue // a variant that is a keyword itself
			}
			if member(w) {
				t.Errorf("%q is no keyword of the 47c38977 map and the list holds it", w)
			}
			if !tableName(w) {
				t.Errorf("tableName(%q) = false; it is no keyword and a plain name", w)
			}
		}
		// A word with a space is no keyword either; it is no plain name.
		for _, w := range []string{k + " ", " " + k} {
			if member(w) {
				t.Errorf("%q is no keyword of the 47c38977 map and the list holds it", w)
			}
		}
	}
}

// BinarySearch needs byte order, and a word listed twice is an entry too many:
// the list is sorted and holds no word twice.
func TestInitStatic_SQLKeywordsAreSortedAndDistinct(t *testing.T) {
	if !slices.IsSorted(sqlKeywords) {
		t.Error("sqlKeywords is not in byte order: BinarySearch would miss a word")
	}
	for i := 1; i < len(sqlKeywords); i++ {
		if sqlKeywords[i] == sqlKeywords[i-1] {
			t.Errorf("sqlKeywords lists %q twice", sqlKeywords[i])
		}
	}
}
