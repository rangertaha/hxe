package models

import (
	"github.com/rangertaha/hxe/internal/db"
	"github.com/rangertaha/hxe/internal/log"
	"gorm.io/gorm"
)

type Program struct {
	ID      uint           `json:"id" gorm:"primaryKey" hcl:"id,optional"`
	UUID    string         `json:"uuid" gorm:"column:uuid" hcl:"uuid,optional"`
	Created int64          `json:"created" gorm:"autoCreateTime" hcl:"created,optional"`
	Updated int64          `json:"updated" gorm:"autoUpdateTime" hcl:"updated,optional"`
	Deleted gorm.DeletedAt `json:"deleted" gorm:"index"`

	// Basic Info
	Name string `json:"name" gorm:"index,unique;column:name" hcl:"name,label"`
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

type Crud struct {
	db *gorm.DB
}

func NewCrud(db *gorm.DB) *Crud {
	return &Crud{db: db}
}

func (c *Crud) Create(prog *Program) (*Program, *Status) {
	status := StatusOK
	results := db.DB.FirstOrCreate(&prog, Program{Name: prog.Name}).Preload("Processes")
	if results.Error != nil {
		status = StatusReadFailed
		log.Warn().Err(results.Error).Msg("failed to create program")
	}

	return prog, status
}

func (c *Crud) Update(prog *Program) (*Program, *Status) {
	status := StatusOK
	if prog.ID == 0 {
		return nil, StatusBadRequest
	}

	results := db.DB.Save(&prog).Preload("Processes")
	if results.Error != nil {
		status = StatusReadFailed
		log.Warn().Err(results.Error).Msg("failed to update program")
	}

	return prog, status
}

func (c *Crud) Delete(prog *Program) (*Program, *Status) {
	status := StatusOK
	if prog.ID == 0 {
		return nil, StatusBadRequest
	}

	results := db.DB.Delete(&prog, "id = ?", prog.ID)
	if results.Error != nil {
		log.Warn().Err(results.Error).Msg("failed to delete program")
		status = StatusReadFailed
	}

	return prog, status
}

func (c *Crud) List(prog *Program, tags ...map[string]string) ([]*Program, *Status) {
	status := StatusOK
	progs := []*Program{}
	results := db.DB.Find(&progs).Preload("Processes")
	if results.Error != nil {
		status = StatusReadFailed
	}
	return progs, status
}

func (c *Crud) Get(prog *Program, tags ...map[string]string) (*Program, *Status) {
	status := StatusOK
	if prog.ID == 0 {
		return nil, StatusBadRequest
	}

	if prog.ID != 0 {
		results := db.DB.Find(&prog, "id = ?", prog.ID).Preload("Processes")
		if results.Error != nil {
			status = StatusReadFailed
		}
	}
	return prog, status
}

func (c *Crud) Start(prog *Program) (*Program, *Status) {
	prog, status := c.Get(prog)
	if status.Code > 201 {
		return nil, status
	}
	// Update status
	prog.Autostart = true
	c.db.Save(&prog)

	return prog, status
}

func (c *Crud) Stop(prog *Program) (*Program, *Status) {
	prog, status := c.Get(prog)
	if status.Code > 201 {
		return nil, status
	}
	// Update status
	prog.Autostart = false
	c.db.Save(&prog)

	return prog, status
}

func (c *Crud) Restart(prog *Program) (*Program, *Status) {
	prog, status := c.Get(prog)
	if status.Code > 201 {
		return nil, status
	}
	prog.Autostart = true
	c.db.Save(&prog)
	// Update status

	return prog, status
}
