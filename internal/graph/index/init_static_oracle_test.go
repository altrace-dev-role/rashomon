package index

// The oracle of init_static_test.go: the declarations of 47c38977, before they
// were made static (RES-2), copied from git with git show and sed -n and
// renamed with the suffix Oracle. Each block names its path and lines. A test
// against these asks that the static form answers as the old form did; it
// costs the init gate nothing, which runs the rashomon binary, not this file.

import "fmt"

// 47c38977:internal/graph/index/infer.go lines 179-179: noRoomWhy, renamed noRoomWhyOracle.
var noRoomWhyOracle = fmt.Sprintf("a unit the configuration has no room for (%s, %d KiB at most)", ConfigFile, MaxConfigBytes>>10)
