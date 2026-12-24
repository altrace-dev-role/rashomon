package main

import (
	"os"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/settings"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// steerEnv is the post's steer step's port, read from this process (card 2.3
// R1): the hook package reads no environment, so cmd does it here.
//   - The harness and surface are the host guard's identity, and the in-band
//     mirror is what Caps says that pair verifies.
//   - AI_AGENT carries the client's version (steer.ClientVersion reads it).
//   - CI set to anything is an unattended run.
//   - config.json's steer_headless is the person's opt-in to notes in a
//     session nobody watches (headlessOptIn). No variable stands for it: a
//     repository's committed settings can set one for every session opened in
//     it, and an opt-in is the person's alone.
//   - RASHOMON_HOLDOUT (hook.EnvHoldout) set to "on" draws the field holdout
//     where no spec's holdout object sets it, which is off by default, and
//     "off" skips the draw: the operator's two switches (card 2.5).
//   - RASHOMON_STEER_ARM (hook.EnvSteerArm) set to "off" or "steer" forces
//     the paired run's arm (card MEASURE1). It is honoured on a lab store
//     only (operatorArm), so it can never take the holdout's place on a
//     normal install.
//   - RASHOMON_STEER_LEVEL (hook.EnvSteerLevel) names one held pattern and
//     kind whose notes keep their own level (W-M3.4). It is read under a
//     forced arm only (operatorLevel), so it counts where the arm does.
//   - Consent is the steer_disclosure marker, never consent.json: the marker
//     is the hook path's view of it (D49, D84), which the SessionStart probe
//     keeps in step.
//   - ProjectDir and ManagedDir are specDirs'.
//   - Blast is the blast-radius read's port (blastPort, card ARCH-INLINE1).
func steerEnv(id harness.Identity, now time.Time, root string) hook.SteerEnv {
	return steerEnvFrom(id, now, root, promptProject{})
}

func steerEnvFrom(id harness.Identity, now time.Time, root string, proj promptProject) hook.SteerEnv {
	projectDir, managedDir := specDirs()
	arm := operatorArm(root)
	headless := headlessOptInFrom(id, root, proj)
	return hook.SteerEnv{
		HarnessID:    string(id.ID),
		Surface:      string(id.Surface),
		MirrorInBand: mirrorRead(id, headless),
		AIAgent:      os.Getenv("AI_AGENT"),
		CI:           os.Getenv("CI") != "",
		Headless:     headless,
		HoldoutOff:   hook.HoldoutOff(os.Getenv(hook.EnvHoldout)),
		HoldoutOn:    hook.HoldoutOn(os.Getenv(hook.EnvHoldout)),
		Arm:          arm,
		Level:        hook.SteerLevel(operatorLevel(arm)),
		Consent:      store.SteerDisclosureMarker,
		Now:          now,
		ProjectDir:   projectDir,
		ManagedDir:   managedDir,
		Blast:        blastPort(),
		Plan:         planPort(),
	}
}

// headlessOptIn is whether the person asked for notes in this session, one
// nobody watches: the SDK surface (claude -p, an Agent SDK program) or a run
// under CI. Any other session is answered no before config.json is opened, so
// it pays nothing. A config.json that does not read is no opt-in, and it
// clamps every note besides (hook.Post's steerOff).
func headlessOptIn(id harness.Identity, root string) bool {
	return headlessOptInFrom(id, root, promptProject{})
}

func headlessOptInFrom(id harness.Identity, root string, proj promptProject) bool {
	if id.Surface != harness.SurfaceSDK && os.Getenv("CI") == "" {
		return false
	}
	if proj.cfgRead {
		return proj.cfgErr == nil && proj.cfg.SteerHeadlessOn()
	}
	c, err := store.ReadConfig(root)
	return err == nil && c.SteerHeadlessOn()
}

// mirrorRead is whether the in-band mirror stands for this session: where
// harness.Cap verifies it, and on the SDK surface under the opt-in. There the
// mirror's one gap is that nobody may read it, which the opt-in accepts; the
// note itself reaches the model, since P-TRU-1 sets each event's floor on a
// claude -p run (test/live/p-tru-1.sh). A surface that could not be read stays
// closed, and so does a harness Cap answers no for.
func mirrorRead(id harness.Identity, headless bool) bool {
	switch harness.Cap(id.ID, id.Surface, harness.CapMirrorInBand) {
	case harness.Yes:
		return true
	case harness.Unverified:
		return headless && id.Surface == harness.SurfaceSDK
	}
	return false
}

// operatorArm is the operator's forced arm as the store at root lets it
// count. A repository's committed settings can set RASHOMON_STEER_ARM for
// every session opened in it, and every hook inherits it, so it is honoured
// only when root holds the lab marker `rashomon measure --prepare` writes
// (store.Lab, card MEASURE1). Elsewhere it reads as unset, with no print and
// no error, as hook.SteerArm already reads a value it does not know: a forced
// arm skips the holdout's draw, so on a normal store it would switch the
// holdout off. The marker is checked only when the variable names an arm, so
// an install without it pays nothing.
func operatorArm(root string) steer.Arm {
	arm := hook.SteerArm(os.Getenv(hook.EnvSteerArm))
	if arm == "" || store.Lab(root) {
		return arm
	}
	return ""
}

// operatorLevel is RASHOMON_STEER_LEVEL's value as arm lets it count: read
// under a forced arm only, which operatorArm gives on a lab store alone, so
// a repository's settings cannot let a held note through on a normal
// install, and an install with no forced arm makes no read. Both arms read
// it: the off arm makes the steer arm's decision and withholds only its
// effect, and a pair let through under one arm and held under the other
// would leave the paired run no control for that pair. Elsewhere it reads
// as unset, with no print and no error.
func operatorLevel(arm steer.Arm) string {
	if arm == "" {
		return ""
	}
	return os.Getenv(hook.EnvSteerLevel)
}

// armOff reports operatorArm as off for the store at root: every hook print
// is withheld from everyone and the records are written as in every arm (card
// MEASURE1), so the off arm differs from the steer arm only in what printed.
func armOff(root string) bool {
	return operatorArm(root) == steer.ArmOff
}

// specDirs is hook.DiscoverSpec's two directories from this process (card 3.1
// (c)): CLAUDE_PROJECT_DIR as claudeEnv reads it, and the managed-settings
// directory, under which the managed spec is rashomon/spec.json.
func specDirs() (projectDir, managedDir string) {
	return os.Getenv("CLAUDE_PROJECT_DIR"), settings.ManagedDir()
}
