package disclose

// firstRunFiles is the inventory's row for the first-run records the
// plugin's graph sync hook keeps (cmd/rashomon's cmdGraphSync, FIRSTRUN1):
// one file per git repository the hook wrote .rashomon/graph.json in, or
// removed .rashomon/graph.jsonl in on finding no .rashomon/graph.json beside
// it (ruling 101), named by the SHA-256 digest of the repository root's
// path, and beside it, while
// a hook run builds that repository's graph, the run's lock. The base is
// graph's (StoreDir and FirstRunSubdir), written here as a literal since
// disclose does not import graph. One row covers both names, so no file
// matches two rows: the record's 64 hex, and the lock's 64 hex and ".lock".
func firstRunFiles() []FileRule {
	return []FileRule{
		{
			Base:    "graph/firstrun",
			Pattern: "*",
			Mode:    "0600",
			Purpose: "the record that rashomon's plugin hook wrote .rashomon/graph.json in one git repository where none " +
				"was, or removed .rashomon/graph.jsonl there on finding no .rashomon/graph.json beside it, named by the " +
				"SHA-256 digest of the repository root's path, kept so the next session start in that repository says " +
				"once that the hook wrote the file, and so the hook writes neither file there while no " +
				".rashomon/graph.json is there; and, while a hook run builds that repository's graph, the run's lock, the " +
				"record's name with .lock added",
			Holds: "the record: new until the session start has shown its line, then shown, and shown from its first " +
				"write where the hook removed .rashomon/graph.jsonl; the lock: nothing, it is empty",
			NeverHolds: "the repository's path or name, any file's contents, and any word of a prompt",
			RemovedBy:  "purge; the lock: the run that made it, or the next run once the lock is two minutes old",
			Owner:      "cmd",
		},
	}
}
