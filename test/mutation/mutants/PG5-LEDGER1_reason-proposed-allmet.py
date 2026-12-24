# PG5-LEDGER1 (PF-PG5, PF-PG7, PF-PG8): an undecided forbid_code row says why,
# a produced row is unknown where its producer or the record cannot say, a
# proposed check is met only red, then written for, then green, and a ledger is
# all met only on a green record with every row met. One break per promise;
# each row names the test that holds it.
O = "internal/verify/obligations.go"
P = "internal/verify/producers.go"

m("PG5-LEDGER1 an undecided rule's row gives no reason", O,
  "\t\tif state == ObligationUnknown && v.reason != \"\" {\n",
  "\t\tif false && state == ObligationUnknown && v.reason != \"\" {\n",
  "TestPG5_ForbidCodeUnknownCarriesContentNotRead")
m("PG5-LEDGER1 a record not green is all met", O,
  "\tif !snap.RecordGreen || len(obs) == 0 {\n",
  "\tif false && !snap.RecordGreen || len(obs) == 0 {\n",
  "TestPG8_LedgerAllMet")
m("PG5-LEDGER1 an unknown row counts as met", O,
  "\t\tif obs[i].State != ObligationMet {\n",
  "\t\tif obs[i].State != ObligationMet && obs[i].State != ObligationUnknown {\n",
  "TestPG8_LedgerAllMet")
m("PG5-LEDGER1 a row its producer could not decide is met", P,
  "\t\tcase snap.Recording != Complete || !p.Known:\n",
  "\t\tcase snap.Recording != Complete || false && !p.Known:\n",
  "TestPG5_ProducedUnknownNeverMet")
m("PG5-LEDGER1 a produced row is decided over an incomplete record", P,
  "\t\tcase snap.Recording != Complete || !p.Known:\n",
  "\t\tcase false && snap.Recording != Complete || !p.Known:\n",
  "TestPG5_ProducedIncompleteIsUnknown")
m("PG5-LEDGER1 a proposed check never seen red is met", P,
  "\tp.Met = redSeq > 0 && writeSeq > redSeq && greenSeq > writeSeq\n",
  "\tp.Met = writeSeq > redSeq && greenSeq > writeSeq\n",
  "TestPG7_ProposedCheckRowNeedsRedWriteGreen")
