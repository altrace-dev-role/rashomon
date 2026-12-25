//go:build race

package pylite

// raceFactor is what an allocation bound is multiplied by in a -race build,
// whose sync.Pool drops a value put in it at random (sync/pool.go): a regexp
// keeps what it matches with in one, so a match allocates it again.
const raceFactor = 8
