// Package shim runs one program under a small supervisor process that is
// independent of the hxe server.
//
// The server starts a shim per program (the hxe binary with HXE_SHIM set to
// the program's state directory). The shim runs in its own session, so it
// and the program keep running when the server exits or crashes. It owns
// the program: preExec/postExec hooks, the restart policy, stdin, output
// and resource metrics. It listens on a unix socket (see SocketPath)
// and records its state in state.json; a restarted server finds the socket
// and reattaches.
//
// The protocol is newline-delimited JSON: the client sends one Request per
// connection and reads Events until the shim closes the connection, or, for
// "subscribe", for as long as it likes.
package shim

import (
	"time"

	"github.com/rangertaha/hxe/internal/services/program/models"
)

// EnvShim names the environment variable that turns the hxe binary into a
// shim. Its value is the state directory.
const EnvShim = "HXE_SHIM"

// Files in a shim's state directory
const (
	SpecFile   = "spec.json"
	StateFile  = "state.json"
	OutputFile = "output.json" // buffered output, written when the shim finishes
	SocketFile = "shim.sock"
	LogFile    = "shim.log"
)

// Spec is what the server hands to a new shim.
type Spec struct {
	Program     models.Program `json:"program"`
	LogFile     string         `json:"logFile"`
	BufferLines int            `json:"bufferLines"`
	StopTimeout time.Duration  `json:"stopTimeout"`
	// StatusInterval is how often subscribers get a status event with
	// fresh metrics, so the server never has to ask.
	StatusInterval time.Duration `json:"statusInterval"`
}

// Ops
const (
	OpStatus    = "status"    // reply: one EventStatus
	OpStop      = "stop"      // stop the program; reply: EventStatus once stopped
	OpInput     = "input"     // write Data to stdin; reply: EventOK
	OpTail      = "tail"      // reply: EventLines
	OpSubscribe = "subscribe" // replay lines after After, then stream EventLine and EventStatus
)

type Request struct {
	Op    string `json:"op"`
	Data  string `json:"data,omitempty"`
	Lines int    `json:"lines,omitempty"`
	After uint64 `json:"after,omitempty"`
}

// Event types
const (
	EventStatus = "status"
	EventLine   = "line"
	EventLines  = "lines"
	EventOK     = "ok"
	EventError  = "error"
)

// Event is a reply or a streamed event. An EventLines from a subscription
// may also carry a Status, which applies after its lines.
type Event struct {
	Type   string        `json:"type"`
	Error  string        `json:"error,omitempty"`
	Status *Status       `json:"status,omitempty"`
	Line   *models.Line  `json:"line,omitempty"`
	Lines  []models.Line `json:"lines,omitempty"`
}

// Status is the shim's view of its program. It is also what state.json
// holds.
type Status struct {
	State    string         `json:"state"`
	PID      int            `json:"pid,omitempty"`
	ShimPID  int            `json:"shimPid"`
	Restarts int            `json:"restarts"`
	ExitCode int            `json:"exitCode"`
	Error    string         `json:"error,omitempty"`
	Final    bool           `json:"final"` // the shim is done and exits
	Metrics  models.Metrics `json:"metrics"`
}
