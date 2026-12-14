# GSYNC-HDR: the plugin's background hook, rashomon graph sync -hook, reads
# the commit an index was built at from the index's header line, never the
# whole graph, so a broken record waits for the next commit and that commit's
# build repairs it; one stat before the read refuses an index over its cap, as
# graph.LoadFile refused it, so no build starts from one. Each break below
# undoes one of those.
S = "cmd/rashomon/graph_sync.go"
m("GSYNC the hook decodes the whole index", S,
  "\t\th, err := indexHeader(root)\n", "\t\t_, h, err := graph.LoadFile(root)\n", "TestGSYNC_")
m("GSYNC the hook forgets the cap", S,
  "\tif fi.Size() > graph.MaxGraphFileBytes {\n", "\tif fi.Size() < 0 {\n", "TestGSYNC_")
