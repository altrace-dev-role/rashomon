# Wave X-C: calls on a type-parameter receiver in an uninstantiated generic
# body must be omitted from CHA dispatch so Dispatch agrees with its oracle
# and stays monotonic on partial programs.
MODULE = "pgraph"
F = "pgraph/cha.go"
T = "TestPL3_TypeParamConstraintCallsAreNotPublished"
m("W10C type-parameter invokes leak into CHA dispatch", F,
  "\t\t\tif _, tp := types.Unalias(e.Site.Common().Value.Type()).(*types.TypeParam); tp {",
  "\t\t\tif _, tp := types.Unalias(e.Site.Common().Value.Type()).(*types.TypeParam); false && tp {",
  T)
