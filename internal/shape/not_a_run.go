package shape

var pytestNotARun = []string{
	"--collect-only", "--co", "-V", "--fixtures*", "--markers", "--setup-plan", "--setup-only", "--cache-show*",
}

// scriptNotARun is shared by npm, yarn, pnpm and bun. npm's, yarn's and
// pnpm's test rows run the package's test script, a runner the line does not
// name: the words with which the runners a script most likely starts run no
// test. bun's test row runs bun's own runner, not the script (that is `bun run
// test`), and takes the same list; its -v was not measured. -v and -V show
// a version; --listTests, --showConfig, --clearCache and --init are jest's,
// --dry-run, --list-reporters and --list-interfaces mocha's, and all but
// --list are on jest's, vitest's or mocha's own entry in notARun. On the published
// 1.2.1, `npm test -v`, `npm run test -v`, `npm test -- -v`, `npm test --
// --listTests`, `npm run test -- --listTests`, `yarn test -v` and `yarn test
// --listTests` each read as a passing run of the inferred test command where
// no test ran (measured 2026-12-22).
//
// Not listed: -w, from which jest reads its number of workers (`npm test --
// -w 2` runs the tests), and no plain word (list, watch, dev, bench): `yarn
// test list` runs the tests that match list. refusesRun reads every word
// after the row's, past a `--` too, so two lines are under-claims, a test run
// read as none: `npm test --listTests`, where npm keeps the word and the
// tests run, and `npm test -- -v` where the script is pytest or go test, for
// which -v is verbose output. npm, yarn and pnpm's build rows and `npm audit`
// take the same entry (refusalsOf): `npm run build -v` shows npm's version
// and builds nothing.
var scriptNotARun = []string{
	"-v", "-V", "--listTests", "--showConfig", "--clearCache", "--init", "--dry-run", "--list", "--list-reporters",
	"--list-interfaces",
}
