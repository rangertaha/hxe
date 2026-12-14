package models

import (
	"errors"
	"strconv"
	"strings"
)

// Request is the message sent to every program.* endpoint.
type Request struct {
	Program *Program `json:"program"`
	Input   string   `json:"input,omitempty"`
	Lines   int      `json:"lines,omitempty"`
	After   uint64   `json:"after,omitempty"`
}

// Response is the reply from every program.* endpoint.
type Response struct {
	Status    *Status         `json:"status"`
	Programs  []*Program      `json:"programs,omitempty"`
	Lines     []Line          `json:"lines,omitempty"`
	Endpoints []EndpointStats `json:"endpoints,omitempty"`
}

// Err returns the status as an error when it is not a success.
func (r *Response) Err() error {
	if r.Status == nil || r.Status.OK() {
		return nil
	}
	return errors.New(r.Status.Message)
}

// Ref builds a program reference from a CLI argument: a numeric ID or a
// program name.
func Ref(arg string) (*Program, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return nil, errors.New("program ID or name is required")
	}
	if id, err := strconv.ParseUint(arg, 10, strconv.IntSize); err == nil {
		return &Program{ID: uint(id)}, nil
	}
	return &Program{Name: arg}, nil
}

// Request fields used by specific endpoints:
//   input: Input is written to the program's stdin.
//   tail:  Lines limits how many lines are returned, After skips lines up
//          to and including that sequence number.

// Line is one line of program output.
type Line struct {
	Seq    uint64 `json:"seq"`
	Time   int64  `json:"time"` // unix milliseconds
	Stream string `json:"stream"`
	Text   string `json:"text"`
}

// Output streams
const (
	Stdout = "stdout"
	Stderr = "stderr"
)

// NATS subjects. Every server serves its endpoints on
// hxe.<node>.program.<method> and publishes, for each program,
//
//	hxe.<node>.program.<id>.output   a JSON array of Lines per message
//	hxe.<node>.program.<id>.metrics  a Program with Status and Metrics, periodically
//	hxe.<node>.program.<id>.events   an Event per state change
//
// Use "*" as the node or ID to follow all of them.
func EndpointPrefix(node string) string     { return "hxe." + node + ".program" }
func OutputSubject(node, id string) string  { return streamSubject(node, id, "output") }
func MetricsSubject(node, id string) string { return streamSubject(node, id, "metrics") }
func EventSubject(node, id string) string   { return streamSubject(node, id, "events") }

func streamSubject(node, id, kind string) string {
	return "hxe." + node + ".program." + id + "." + kind
}

// SubjectNode returns the node of a subject built by the functions above.
func SubjectNode(subject string) string {
	node, _, _ := strings.Cut(strings.TrimPrefix(subject, "hxe."), ".")
	return node
}

// ValidNode reports whether name can be used as a node name: letters,
// digits, "-" and "_".
func ValidNode(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !NodeRune(r) {
			return false
		}
	}
	return true
}

// NodeRune reports whether r can be used in a node name.
func NodeRune(r rune) bool {
	return r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// IDString formats a program ID for the subject helpers.
func IDString(id uint) string { return strconv.FormatUint(uint64(id), 10) }

// Event is a program state change.
type Event struct {
	Node     string `json:"node,omitempty"` // set by the client
	Time     int64  `json:"time"`           // unix milliseconds
	Program  string `json:"program"`
	ID       uint   `json:"id"`
	State    string `json:"state"`
	PID      int    `json:"pid,omitempty"`
	ExitCode int    `json:"exitCode"`
	Restarts int    `json:"restarts"`
	Error    string `json:"error,omitempty"`
}

// Metrics describes a program's process.
type Metrics struct {
	StartedAt   int64   `json:"startedAt,omitempty"` // unix milliseconds
	UptimeMs    int64   `json:"uptimeMs"`
	CPUPercent  float64 `json:"cpuPercent"`
	CPUTimeMs   int64   `json:"cpuTimeMs"`
	RSSBytes    uint64  `json:"rssBytes"`
	Starts      int     `json:"starts"`
	StdoutBytes uint64  `json:"stdoutBytes"`
	StderrBytes uint64  `json:"stderrBytes"`
	StdinBytes  uint64  `json:"stdinBytes"`
	StartMs     float64 `json:"startMs"` // time spawn took, including preExec
}

// EndpointStats are request statistics for one program.* endpoint.
type EndpointStats struct {
	Name      string  `json:"name"`
	Requests  int     `json:"requests"`
	Errors    int     `json:"errors"`
	AvgMs     float64 `json:"avgMs"`
	MaxMs     float64 `json:"maxMs"`
	TotalMs   float64 `json:"totalMs"`
	LastError string  `json:"lastError,omitempty"`
}
