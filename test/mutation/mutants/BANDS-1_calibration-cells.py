# The calibration table is an array read by a walk of its cells (it was a
# map built at every start of the binary, RES-2), so the walk is what a
# cell's band now rests on: both halves of the key, and the zero tally for
# a cell the table lacks.
B = "internal/graph/engine/bands.go"

m("BANDS-1 a cell is found by its kind alone", B,
  "c.kind == kind && c.basis == basis", "c.kind == kind && (true || c.basis == basis)", "TestBands_TheCalibration")
m("BANDS-1 a cell is found by its basis alone", B,
  "c.kind == kind && c.basis == basis", "(true || c.kind == kind) && c.basis == basis", "TestBands_TheCalibration")
m("BANDS-1 a cell the table lacks reads the first cell", B,
  "\t\t}\n\t}\n\treturn tally{}\n", "\t\t}\n\t}\n\treturn calibration[0].tally\n", "TestBands_TheCalibration")
