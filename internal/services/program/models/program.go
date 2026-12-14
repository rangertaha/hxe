package models

import "gorm.io/gorm"

// Process states reported in Program.Status
const (
	StateStopped  = "stopped"
	StateStarting = "starting"
	StateRunning  = "running"
	StateExited   = "exited"
	StateFailed   = "failed"
)

type Program struct {
	ID      uint           `json:"id" gorm:"primaryKey" hcl:"id,optional"`
	UUID    string         `json:"uuid" gorm:"column:uuid" hcl:"uuid,optional"`
	Created int64          `json:"created" gorm:"autoCreateTime" hcl:"created,optional"`
	Updated int64          `json:"updated" gorm:"autoUpdateTime" hcl:"updated,optional"`
	Deleted gorm.DeletedAt `json:"deleted" gorm:"index"`

	// Node is the server the program is on. Set by the client, not stored.
	Node string `json:"node,omitempty" gorm:"-"`

	// Basic Info
	Name string `json:"name" gorm:"uniqueIndex;column:name" hcl:"name,label"`
	Desc string `json:"desc" gorm:"column:description" hcl:"description,optional"`

	// Runtime configurations
	Dir   string            `json:"pwd" gorm:"column:pwd" hcl:"pwd,optional"`
	Path  string            `json:"path" gorm:"column:path" hcl:"path,optional"`
	User  string            `json:"user" gorm:"column:user" hcl:"user,optional"`
	Group string            `json:"group" gorm:"column:group" hcl:"group,optional"`
	Args  []string          `json:"args" gorm:"column:args;serializer:json" hcl:"args,optional"`
	Env   map[string]string `json:"env" gorm:"column:env;serializer:json" hcl:"env,optional"`

	PreExec  string `json:"preExec" gorm:"column:preExec" hcl:"preExec,optional"`
	Exec     string `json:"exec" gorm:"column:cmdExec" hcl:"exec"`
	PostExec string `json:"postExec" gorm:"column:postExec" hcl:"postExec,optional"`

	Autostart bool `json:"autostart" hcl:"autostart,optional"`
	Retries   int  `json:"retries" hcl:"retries,optional"`
	Enabled   bool `json:"enabled" hcl:"enabled,optional"`

	// Runtime state, filled in by the server and never stored
	Status   string   `json:"status,omitempty" gorm:"-"`
	PID      int      `json:"pid,omitempty" gorm:"-"`
	Restarts int      `json:"restarts,omitempty" gorm:"-"`
	ExitCode int      `json:"exitCode,omitempty" gorm:"-"`
	Metrics  *Metrics `json:"metrics,omitempty" gorm:"-"`

	Processes []Process `json:"processes" gorm:"foreignKey:ProgramID"`
}

type Process struct {
	PID     uint           `json:"pid" gorm:"primaryKey"`
	UUID    string         `json:"uuid" gorm:"column:uuid"`
	Created int64          `json:"created" gorm:"autoCreateTime"`
	Updated int64          `json:"updated" gorm:"autoUpdateTime"`
	Deleted gorm.DeletedAt `json:"deleted" gorm:"index"`

	ProgramID uint    `json:"programId" gorm:"column:progid"`
	Status    string  `json:"status" gorm:"column:status"`
	Program   Program `json:"program" gorm:"column:program;serializer:json"`
}
