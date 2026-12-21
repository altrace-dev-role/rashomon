package pylite

// The oracle of init_static_test.go: the declarations of 47c38977, before they
// were made static (RES-2), copied from git with git show and sed -n and
// renamed with the suffix Oracle. Each block names its path and lines. A test
// against these asks that the static form answers as the old form did; it
// costs the init gate nothing, which runs the rashomon binary, not this file.

// 47c38977:internal/graph/lang/pylite/sqltable.go lines 27-38: sqlKeywords, renamed sqlKeywordsOracle.
var sqlKeywordsOracle = map[string]bool{
	"ALL": true, "AND": true, "AS": true, "BY": true, "CASE": true, "CROSS": true,
	"DEFAULT": true, "DELETE": true, "DISTINCT": true, "ELSE": true, "END": true,
	"EXISTS": true, "FROM": true, "FULL": true, "GROUP": true, "HAVING": true,
	"IGNORE": true, "IN": true, "INNER": true, "INSERT": true, "INTO": true,
	"IS": true, "JOIN": true, "LATERAL": true, "LEFT": true, "LIMIT": true,
	"NATURAL": true, "NOT": true, "NULL": true, "OFFSET": true, "ON": true,
	"ONLY": true, "OR": true, "ORDER": true, "OUTER": true, "REPLACE": true,
	"RETURNING": true, "RIGHT": true, "SELECT": true, "SET": true, "TABLE": true,
	"THEN": true, "UNION": true, "UPDATE": true, "USING": true, "VALUES": true,
	"WHEN": true, "WHERE": true, "WITH": true,
}
