# PSRC-1: the review, ticket and wiki text a person puts under sources/ is read
# by a learn command and never written by rashomon, so purge names the folder
# as not written by rashomon and leaves it, and the root with it (the 1.2
# review of 12-21, finding F2).
m("PSRC-1 purge walks sources/ as one of its own folders again", "internal/purge/purge.go",
  "learn.DirLearn, graph.StoreDir, store.DirClear}", "learn.DirLearn, learn.DirSources, graph.StoreDir, store.DirClear}",
  "TestLearnKept_")
