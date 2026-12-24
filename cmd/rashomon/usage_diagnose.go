package main

// diagnoseUsage is the usage screen's diagnose entry, joined in verbs.go.
const diagnoseUsage = `  rashomon diagnose [--days 30] [--project DIR] [--json] [--redact]
                    [--out-pack DIR]
                               what this project's agent sessions keep getting
                               wrong, of every agent on this machine, what it
                               cost, and which of six things to change; a
                               drafted gate or rule says how many past
                               failures it catches and how many clean
                               sessions it would have stopped; reads only.
                               --redact takes out paths and addresses;
                               --out-pack writes the drafts into DIR, where
                               none may be yet (never from an agent)

`
