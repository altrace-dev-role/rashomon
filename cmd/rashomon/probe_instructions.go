package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// probeInstructions is the probe entry's word for InstructionsLoaded (PF-HD9).
// install.Events does not subscribe the event yet, so it runs only where a
// person's own settings name it.
const probeInstructions = "instructions"

// eventInstructionsLoaded is the one event cmdProbeInstructions records.
const eventInstructionsLoaded = "InstructionsLoaded"

// instructionsLostLine is what stderr says of a load that was not recorded.
const instructionsLostLine = "rashomon: a load of instructions was not recorded"

// instructionsHashed is how much of a loaded file its digest is over.
const instructionsHashed = 1 << 20

// cmdProbeInstructions records that the session loaded a file of
// instructions: which file, why, and a digest of its first 1 MiB, never a
// word of it. Nothing goes to stdout and the exit is 0 whatever happens.
func cmdProbeInstructions(args []string, stdin io.Reader, stderr io.Writer) int {
	return guardedHook(stderr, func() error {
		hook.IgnoreBrokenPipe()
		fault.Inject(fault.PointProbeStart)

		payload, _, standDown, _ := claudeHostGuard(stdin)
		if standDown || payload == nil {
			return nil
		}
		event, _ := payload.Str(hookio.HookEventName)
		session := sessionOf(payload)
		if event != eventInstructionsLoaded || session == "" || len(session) > store.MaxIDBytes || pausedNow() {
			return nil
		}
		in, err := hookio.ParseInstructions(payload)
		if err != nil {
			return nil // a payload of another form records nothing
		}
		st := openForHook(args, stderr)
		if st == nil || standsDown(args, st, stderr) {
			return nil
		}
		scope, _ := store.RecordScopeMarker(st.Root())
		if err := st.AppendRecord(session, instructionsRecord(session, in, scope, time.Now())); err != nil {
			fmt.Fprintln(stderr, instructionsLostLine) // never the error: it can name a path
		}
		return nil
	})
}

// instructionsRecord is the record of one load at the record scope given. The
// file is opened only at v5, the one scope that keeps its digest.
func instructionsRecord(session string, in hookio.Instructions, scope string, now time.Time) *store.Instructions {
	rec := store.NewInstructions(session, now.UnixMilli())
	rec.PromptID, rec.AgentID = orNull(in.PromptID), orNull(in.AgentID)
	rec.FilePath, rec.TriggerFilePath = orNull(in.FilePath), orNull(in.TriggerFilePath)
	rec.MemoryType, rec.LoadReason, rec.GlobsCount = in.MemoryType, in.LoadReason, in.GlobsCount
	if scope == store.RecordScopeV5 {
		rec.FileSHA256 = headSHA256(in.FilePath)
	}
	store.GateInstructions(rec, scope)
	return rec
}

func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// headSHA256 is the hex SHA-256 of the first 1 MiB of the regular file at
// path, nil for a path that is not absolute or a file that does not read.
func headSHA256(path string) *string {
	if !filepath.IsAbs(path) {
		return nil
	}
	f, err := regfile.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close() //nolint:errcheck // read-only
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, instructionsHashed)); err != nil {
		return nil
	}
	sum := hex.EncodeToString(h.Sum(nil))
	return &sum
}
