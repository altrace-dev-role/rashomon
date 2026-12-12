# FA1: the files lead beside a gate that never ran, where the turn also wrote in a repository with no check known.
# The value line then reads "N file(s) edited" and S1's clause for that repository, and says nothing of the gate
# (T46 case 1; the consent screen's section 3 paragraph on a done claim the record does not show). Each break
# restores one silent or wrong line and names the tests that hold it. The positive rows are in cmd/rashomon, where
# the real hooks set the also-unchecked repository; the negative control is in internal/recap.
V = "internal/recap/value.go"
m("FA1 the also-clause condition always holds", V,
  "\t\t\tif _, ok := v.Summary.AlsoUnchecked(); ok {\n\t\t\t\treturn strings.TrimSuffix(lead, \"; \")\n",
  "\t\t\tif true {\n\t\t\t\treturn strings.TrimSuffix(lead, \"; \")\n", "TestFA1_")
m("FA1 the files lead keeps its trailing separator", V,
  "\t\t\t\treturn strings.TrimSuffix(lead, \"; \")\n",
  "\t\t\t\treturn lead\n", "TestFA1_")
m("FA1 the unchecked repository is read where the also-unchecked one is meant", V,
  "\t\t\tif _, ok := v.Summary.AlsoUnchecked(); ok {\n",
  "\t\t\tif _, ok := v.Summary.Unchecked(); ok {\n", "TestFA1_")
m("FA1 the also-clause branch is removed", V,
  "\t\t\tif _, ok := v.Summary.AlsoUnchecked(); ok {\n\t\t\t\treturn strings.TrimSuffix(lead, \"; \")\n\t\t\t}\n",
  "", "TestFA1_")
