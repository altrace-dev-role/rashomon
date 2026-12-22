# TRU-23c: every name purge takes by name has an inventory row, the converse
# of TRU-23's walk, which missed seed.json, its temporary file and the install
# key's temporary file (the 1.2 review of 12-21); fold's names, which nothing
# in the build writes, are its one exception, held by a tripwire.
m("TRU-23c seed.json and its temporary file drop out of the inventory", "internal/disclose/disclose.go",
  "\t\t\tseedKeptFiles(),\n", "",
  "TestTRU23c_")
m("TRU-23c the install key's temporary file drops out of the inventory", "internal/disclose/disclose.go",
  "\t\t\tinstallKeyTempFiles(),\n", "",
  "TestTRU23c_")
m("TRU-23c a package outside purge imports fold, unseen", "internal/seed/kept.go",
  "\t\"github.com/altrace-dev-role/rashomon/internal/store\"\n)\n",
  "\t\"github.com/altrace-dev-role/rashomon/internal/store\"\n\t_ \"github.com/altrace-dev-role/rashomon/internal/fold\"\n)\n",
  "TestTRU23c_")
