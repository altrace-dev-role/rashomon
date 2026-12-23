package store

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// serverRunPrefix starts the run directory name of an MCP server process
// (`rashomon mcp`). No client gives that process a session id, so it files
// its exposure lines under an id of its own (NewServerRun). The directory
// sits under runs/ so purge and the size cap cover it, and holds a steer log
// and nothing else: no call was recorded there and no session had that id.
const serverRunPrefix = "mcp-"

// NewServerRun is a fresh id for one server process: the prefix and 32 hex
// characters from crypto/rand.
func NewServerRun() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails (Go 1.24)
	return serverRunPrefix + hex.EncodeToString(b[:])
}

// IsServerRun reports whether a run directory name, or a session id, is one
// NewServerRun makes. The whole form is matched, so a session id that only
// starts like one is a session.
func IsServerRun(name string) bool {
	id, ok := strings.CutPrefix(name, serverRunPrefix)
	return ok && len(id) == 32 && strings.Trim(id, "0123456789abcdef") == ""
}

// AgentRun is the id a session of another agent files its exposure lines under
// (`rashomon hook --agent`): NewServerRun's form, since such a session has no
// call recorded either, and the same one at each hook of the session, which is a
// process of its own. It is keyed, so the agent's own session id is not in it.
func (s *Store) AgentRun(agent, session string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("\x00agent session\x00" + agent + "\x00" + session))
	return serverRunPrefix + hex.EncodeToString(m.Sum(nil)[:16])
}

// ServerRuns lists the run directories of MCP server processes and of other
// agents' sessions, oldest first by modification time: the ones Runs leaves
// out. Only a reader of steer logs has anything to read in one.
func (s *Store) ServerRuns() ([]string, error) {
	names, err := s.runDirs()
	return slices.DeleteFunc(names, func(n string) bool { return !IsServerRun(n) }), err
}
