package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// mcpUsage is the usage screen's mcp entry.
const mcpUsage = `  rashomon mcp [--dir DIR]       serve four read-only tools to an agent over
                               stdin and stdout (the Model Context Protocol),
                               for a client that starts it: the project brief,
                               who calls or imports a file or symbol, the
                               rules a plan meets, and the audit card. DIR is
                               the project (default CLAUDE_PROJECT_DIR, then
                               the working directory). It opens no socket;
                               each answer leaves one line in the steer log,
                               with its size and no word of it

`

// The protocol revisions served. A client of the newest names its version in
// every request and shakes no hands; a client of an older one opens with
// initialize. One process serves both, request by request (the versioning
// page's dual-era server), since the clients in use are of both kinds.
const (
	mcpModern = "2026-07-28"
	mcpLegacy = "2025-11-25" // the newest with a handshake
)

// mcpLegacyVersions are the handshake revisions whose tools/list and
// tools/call this server's results fit, newest first. 2025-03-26 is not one: it
// is the revision that has a server take several messages in one line, which
// this one refuses, so a client that asks for it is given the newest.
func mcpLegacyVersions() []string {
	return []string{mcpLegacy, "2025-06-18", "2024-11-05"}
}

// The keys a request of the newest revision carries in params._meta.
const (
	mcpMetaVersion = "io.modelcontextprotocol/protocolVersion"
	mcpMetaCaps    = "io.modelcontextprotocol/clientCapabilities"
	mcpMetaClient  = "io.modelcontextprotocol/clientInfo"
	mcpMetaServer  = "io.modelcontextprotocol/serverInfo"
)

// The error codes: JSON-RPC's own, and the protocol's for a version.
const (
	mcpParseError     = -32700
	mcpInvalidRequest = -32600
	mcpNoMethod       = -32601
	mcpInvalidParams  = -32602
	mcpBadVersion     = -32022
)

// mcpMaxMessage is the longest message read. A plan or a prompt is far
// under it; a longer line is refused without being held.
const mcpMaxMessage = 1 << 20

// mcpListTTLMS is how long a client may keep the tool list, which only
// another build changes.
const mcpListTTLMS = 3_600_000

// cmdMCP is `rashomon mcp`: the server over this process's stdin and stdout,
// until stdin closes. It writes nothing but protocol messages to stdout.
func cmdMCP(args []string, stdout io.Writer) error {
	dir, err := mcpDir(args)
	if err != nil {
		return err
	}
	return newMCPServer(dir).serve(os.Stdin, stdout)
}

// mcpDir is the project served: --dir, else the folder Claude Code names to
// a server it starts, else the working directory.
func mcpDir(args []string) (string, error) {
	switch {
	case len(args) == 0:
		if dir := os.Getenv("CLAUDE_PROJECT_DIR"); dir != "" {
			return dir, nil
		}
		return ".", nil
	case args[0] != "--dir":
		return "", fmt.Errorf("unknown argument %q", args[0])
	case len(args) < 2 || args[1] == "":
		return "", errors.New("--dir needs a directory")
	case len(args) > 2:
		return "", fmt.Errorf("unknown argument %q", args[2])
	}
	return args[1], nil
}

// mcpServer is one server process: the directory it serves, the run its
// exposure lines go to, and the client as it last named itself. With pushed it is
// another agent's hook, whose answers nobody asked for (answerAgent).
type mcpServer struct {
	dir, run string // dir is absolute
	client   mcpClient
	now      func() time.Time
	pushed   bool
}

// mcpClient is a client's own name and version, unverified.
type mcpClient struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// newMCPServer serves dir, made absolute once: a directory a call names is read
// from it, and a relative one that is spelled as it is would be taken for it.
func newMCPServer(dir string) *mcpServer {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return &mcpServer{dir: dir, run: store.NewServerRun(), now: time.Now}
}

// mcpOut is one message out: a result or an error, never both.
type mcpOut struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// serve answers one message a line, in order, until r ends. A message it
// cannot read is answered with an error and the next one is read: only a
// failed read or write ends it early.
func (m *mcpServer) serve(r io.Reader, w io.Writer) error {
	in := bufio.NewReaderSize(r, 64<<10)
	out := json.NewEncoder(w) // one line a message, no newline inside it
	out.SetEscapeHTML(false)
	for {
		line, over, rerr := mcpLine(in)
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			return rerr
		}
		var reply *mcpOut
		if over {
			reply = mcpRefuse(nil, &mcpError{Code: mcpInvalidRequest, Message: fmt.Sprintf("message over %d bytes", mcpMaxMessage)})
		} else if line = bytes.TrimSpace(line); len(line) > 0 {
			reply = m.answer(line)
		}
		if reply != nil {
			if err := out.Encode(reply); err != nil {
				return err
			}
		}
		if rerr != nil {
			return nil
		}
	}
}

// mcpLine is the next line. One over mcpMaxMessage is read to its end and
// dropped, over true.
func mcpLine(in *bufio.Reader) (line []byte, over bool, err error) {
	for {
		part, err := in.ReadSlice('\n')
		if over = over || len(line)+len(part) > mcpMaxMessage; over {
			line = nil
		} else {
			line = append(line, part...)
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, over, err
		}
	}
}

// mcpRefuse is an error reply; a nil id is the null of a message whose id
// could not be read.
func mcpRefuse(id json.RawMessage, e *mcpError) *mcpOut {
	if id == nil {
		id = json.RawMessage("null")
	}
	return &mcpOut{JSONRPC: "2.0", ID: id, Error: e}
}

// answer is the reply to one message, nil for one that takes none: a
// notification (no id) or a response.
func (m *mcpServer) answer(line []byte) *mcpOut {
	if !json.Valid(line) {
		return mcpRefuse(nil, &mcpError{Code: mcpParseError, Message: "not JSON"})
	}
	var msg struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  *string         `json:"method"`
		Params  json.RawMessage `json:"params"`
		Result  json.RawMessage `json:"result"`
		Error   json.RawMessage `json:"error"`
	}
	err := json.Unmarshal(line, &msg)
	id := msg.ID
	if len(id) > 0 && id[0] != '"' && id[0] != '-' && (id[0] < '0' || id[0] > '9') {
		id, err = nil, errors.New("id is no string or number")
	}
	switch {
	case err != nil || msg.JSONRPC != "2.0":
		return mcpRefuse(id, &mcpError{Code: mcpInvalidRequest, Message: "not a JSON-RPC 2.0 message"})
	case msg.Method == nil && (msg.Result != nil || msg.Error != nil):
		return nil
	case msg.Method == nil:
		return mcpRefuse(id, &mcpError{Code: mcpInvalidRequest, Message: "no method"})
	case len(id) == 0:
		return nil
	}
	result, e := m.dispatch(*msg.Method, msg.Params)
	if e != nil {
		return mcpRefuse(id, e)
	}
	return &mcpOut{JSONRPC: "2.0", ID: id, Result: result}
}

// dispatch is one request's result. A request that names its protocol
// version is served by the newest revision's rules, and any other by the
// handshake era's, whether or not a handshake came first.
func (m *mcpServer) dispatch(method string, params json.RawMessage) (map[string]any, *mcpError) {
	var p struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &mcpError{Code: mcpInvalidParams, Message: "params is no object"}
		}
	}
	version, modern := p.Meta[mcpMetaVersion]
	if !modern {
		return m.dispatchLegacy(method, params)
	}
	if e := mcpCheckMeta(version, p.Meta[mcpMetaCaps]); e != nil {
		return nil, e
	}
	m.named(p.Meta[mcpMetaClient])
	var res map[string]any
	switch method {
	case "server/discover":
		res = map[string]any{"supportedVersions": []string{mcpModern}, "capabilities": mcpCapabilities(), "instructions": mcpInstructions}
	case "tools/list":
		res = map[string]any{"tools": mcpTools()}
	case "tools/call":
		called, e := m.call(params)
		if e != nil {
			return nil, e
		}
		res = called
	default:
		return nil, mcpUnknown(method)
	}
	if method != "tools/call" {
		res["ttlMs"], res["cacheScope"] = mcpListTTLMS, "public" // the same for everyone
	}
	res["resultType"] = "complete"
	res["_meta"] = map[string]any{mcpMetaServer: mcpServerInfo()}
	return res, nil
}

// dispatchLegacy is dispatch for the revisions with a handshake.
func (m *mcpServer) dispatchLegacy(method string, params json.RawMessage) (map[string]any, *mcpError) {
	switch method {
	case "initialize":
		var p struct {
			ProtocolVersion string          `json:"protocolVersion"`
			ClientInfo      json.RawMessage `json:"clientInfo"`
		}
		if err := json.Unmarshal(params, &p); err != nil || p.ProtocolVersion == "" {
			return nil, &mcpError{Code: mcpInvalidParams, Message: "initialize names no protocolVersion"}
		}
		m.named(p.ClientInfo)
		version := mcpLegacy
		if slices.Contains(mcpLegacyVersions(), p.ProtocolVersion) {
			version = p.ProtocolVersion
		}
		return map[string]any{"protocolVersion": version, "capabilities": mcpCapabilities(),
			"serverInfo": mcpServerInfo(), "instructions": mcpInstructions}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": mcpTools()}, nil
	case "tools/call":
		return m.call(params)
	case "server/discover":
		return nil, &mcpError{Code: mcpInvalidParams, Message: "server/discover needs " + mcpMetaVersion + " in params._meta"}
	}
	return nil, mcpUnknown(method)
}

// mcpCheckMeta refuses a version the server does not speak, with the ones
// it does, and a request that does not declare its client's capabilities.
func mcpCheckMeta(version, caps json.RawMessage) *mcpError {
	var v string
	if json.Unmarshal(version, &v) != nil {
		return &mcpError{Code: mcpInvalidParams, Message: mcpMetaVersion + " is no string"}
	}
	if v != mcpModern {
		return &mcpError{Code: mcpBadVersion, Message: "Unsupported protocol version",
			Data: map[string]any{"supported": []string{mcpModern}, "requested": v}}
	}
	if len(caps) == 0 || caps[0] != '{' {
		return &mcpError{Code: mcpInvalidParams, Message: "params._meta has no " + mcpMetaCaps}
	}
	return nil
}

// named keeps the client's name for itself; one that does not read is none.
func (m *mcpServer) named(info json.RawMessage) {
	var c mcpClient
	if json.Unmarshal(info, &c) == nil {
		m.client = c
	}
}

func mcpUnknown(method string) *mcpError {
	return &mcpError{Code: mcpNoMethod, Message: fmt.Sprintf("no method %q", method)}
}

func mcpCapabilities() map[string]any { return map[string]any{"tools": map[string]any{}} }

func mcpServerInfo() map[string]any {
	return map[string]any{"name": "rashomon", "version": buildVersion()}
}
