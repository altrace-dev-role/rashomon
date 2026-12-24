# EM-2 (EDITMARKS-WIRE1): forbid_code in-memory content-free verification.
# PostToolUse scans Edit, MultiEdit and Write inputs in memory up to
# maxCodeScanBytes, emits RuleHit on added matches and SpecEventCodeChecked on
# clean checks, and leaves unchecked/oversized/v4/Bash writes undecided.
m("EM-2 oversized input scanned anyway",
  "internal/verify/rules_code.go",
  "\tif len(input) == 0 || len(input) > maxCodeScanBytes {\n",
  "\tif len(input) == 0 {\n",
  "TestEM2_")
m("EM-2 forbid_code runs on failed calls",
  "internal/verify/rules_code.go",
  "\tif len(call.Input) == 0 || !inside || event != string(steer.EventPostToolUse) {\n",
  "\tif len(call.Input) == 0 || !inside {\n",
  "TestEM2_")
m("EM-2 forbid_code counts matches without subtracting removed text",
  "internal/verify/rules_code.go",
  "\t\tn += len(re.FindAllStringIndex(e.to, -1)) - len(re.FindAllStringIndex(e.from, -1))\n",
  "\t\tn += len(re.FindAllStringIndex(e.to, -1))\n",
  "TestEM2_")
m("EM-2 clean check omitted so Stop stays undecided",
  "internal/verify/rules_code.go",
  "\t\t\tview.CodeChecks = append(view.CodeChecks, hit)\n",
  "\t\t\t_ = hit\n",
  "TestEM2_")
m("EM-2 rule hit omitted on added match",
  "internal/verify/rules_code.go",
  "\t\tview.Hits = append(view.Hits, hit)\n",
  "\t\t_ = hit\n",
  "TestEM2_")
m("EM-2 clean check ignores source digest",
  "internal/verify/rules_code.go",
  "\t\tif h.Reason == store.SpecEventCodeChecked && h.RuleID == id && h.SourceDigest == digest && h.LandedSeq > 0 && h.LandedSeq <= at {\n",
  "\t\tif h.Reason == store.SpecEventCodeChecked && h.RuleID == id && h.LandedSeq > 0 && h.LandedSeq <= at {\n",
  "TestEM2_")
