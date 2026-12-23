# RES-2 (PERF-INIT1, D123): the tables taken out of initialisation stay out.
# Each break below keeps every table's contents, so no behaviour test sees
# it; only the init it brings back does (TestRES2f): a holder filled by its
# initialiser, a getter that builds on every call instead of once, and a word
# set computed by a call.
R = "internal/recap/value.go"
RN = "internal/recap/notes.go"
V = "internal/verify/pathclass.go"

m("RES-2f a holder is filled at init", RN,
  "var noteKeysOnce struct {\n\tsync.Once\n\tv *jsonscan.KeySet\n}\n",
  "var noteKeysOnce = struct {\n\tsync.Once\n\tv *jsonscan.KeySet\n}{v: jsonscan.NewKeySet(\"state\", \"prompt_id\", \"event\", \"pattern\", \"model_text\")}\n",
  "TestRES2f_")
m("RES-2f a getter builds on every call", RN,
  "\tnoteKeysOnce.Do(func() {\n\t\tnoteKeysOnce.v = jsonscan.NewKeySet(\"state\", \"prompt_id\", \"event\", \"pattern\", \"model_text\")\n\t})\n\treturn noteKeysOnce.v\n",
  "\treturn jsonscan.NewKeySet(\"state\", \"prompt_id\", \"event\", \"pattern\", \"model_text\")\n",
  "TestRES2f_")
m("RES-2f a word set is computed at init", V,
  '[]string{"dist", "target"}', 'strings.Fields("dist target")', "TestRES2f_")

# Run 51409302263 read init 3,120 bytes over the macOS line; three tables
# left it. Each break keeps the table's contents and brings its init back.
T = "internal/report/timeline.go"
F = "internal/ui/graphview/flow.go"

m("RES-2f the program list is computed at init", T,
  "var subcommandPrograms = []string{\n\t\"git\",", "var subcommandPrograms = []string{\n\tstrings.TrimSpace(\"git\"),", "TestRES2f_")
m("RES-2f the look-around list is computed at init", F,
  "var lookAround = []string{\"ls\",", "var lookAround = []string{strings.TrimSpace(\"ls\"),", "TestRES2f_")
m("RES-2f the heredoc pattern is compiled at init", F,
  "var heredocOnce struct {\n\tsync.Once\n\tre *regexp.Regexp\n}\n",
  "var heredocOnce = struct {\n\tsync.Once\n\tre *regexp.Regexp\n}{re: regexp.MustCompile(`(?:^|[^<])<<-?\\s*[\"']?([A-Za-z_]\\w*)`)}\n",
  "TestRES2f_")
m("RES-2f the heredoc pattern is compiled on every call", F,
  "\theredocOnce.Do(func() { heredocOnce.re = regexp.MustCompile(`(?:^|[^<])<<-?\\s*[\"']?([A-Za-z_]\\w*)`) })\n\treturn heredocOnce.re\n",
  "\treturn regexp.MustCompile(`(?:^|[^<])<<-?\\s*[\"']?([A-Za-z_]\\w*)`)\n",
  "TestRES2f_")
