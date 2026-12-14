package models

import (
	"path/filepath"
	"strings"

	"errors"
	"fmt"

	"github.com/rangertaha/hxe/internal/log"
	"gorm.io/gorm"
)

// Store keeps program definitions in the database.
type Store struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

// Migrate creates or updates the tables.
func (c *Store) Migrate() error {
	if err := c.db.AutoMigrate(&Program{}, &Process{}); err != nil {
		return fmt.Errorf("migrating program tables: %w", err)
	}
	return nil
}

// find looks a program up by ID, or by name when the ID is zero.
func (c *Store) find(prog *Program) (*Program, *Status) {
	if prog == nil || (prog.ID == 0 && prog.Name == "") {
		return nil, StatusBadRequest
	}

	query := c.db
	if prog.ID != 0 {
		query = query.Where("id = ?", prog.ID)
	} else {
		query = query.Where("name = ?", prog.Name)
	}

	found := &Program{}
	if err := query.First(found).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, StatusNotFound
		}
		log.Warn().Err(err).Msg("failed to read program")
		return nil, StatusReadFailed
	}
	return found, StatusOK
}

// checkDir rejects a relative pwd: shims run with "/" as their working
// directory, so it would not mean what the client meant.
func checkDir(prog *Program) *Status {
	if prog != nil && prog.Dir != "" && !filepath.IsAbs(prog.Dir) {
		return Errorf(400, "pwd must be an absolute path, got %q", prog.Dir)
	}
	return nil
}

// Create adds a program. If one with the same name exists it is returned
// unchanged with StatusExists.
func (c *Store) Create(prog *Program) (*Program, *Status) {
	if prog == nil || prog.Name == "" || prog.Exec == "" {
		return nil, Errorf(400, "program name and exec are required")
	}
	if st := checkDir(prog); st != nil {
		return nil, st
	}
	if strings.Contains(prog.Name, ":") {
		// node:name refers to a program on another cluster node.
		return nil, Errorf(400, "program name %q can't contain \":\"", prog.Name)
	}

	if existing, status := c.find(&Program{Name: prog.Name}); status.OK() {
		return existing, StatusExists
	}

	prog.ID = 0
	if err := c.db.Create(prog).Error; err != nil {
		log.Warn().Err(err).Msg("failed to create program")
		return nil, StatusCreateFailed
	}
	return prog, StatusCreated
}

// Update replaces a program's definition. The program is matched by ID,
// or by name when no ID is given.
func (c *Store) Update(prog *Program) (*Program, *Status) {
	if st := checkDir(prog); st != nil {
		return nil, st
	}
	existing, status := c.find(prog)
	if !status.OK() {
		return nil, status
	}

	prog.ID = existing.ID
	prog.Created = existing.Created
	if err := c.db.Omit("Processes").Save(prog).Error; err != nil {
		log.Warn().Err(err).Msg("failed to update program")
		return nil, StatusUpdateFailed
	}
	return prog, StatusOK
}

func (c *Store) Delete(prog *Program) (*Program, *Status) {
	existing, status := c.find(prog)
	if !status.OK() {
		return nil, status
	}

	if err := c.db.Unscoped().Delete(&Program{}, existing.ID).Error; err != nil {
		log.Warn().Err(err).Msg("failed to delete program")
		return nil, StatusDeleteFailed
	}
	return existing, StatusOK
}

func (c *Store) List(_ *Program) ([]*Program, *Status) {
	progs := []*Program{}
	if err := c.db.Order("id").Find(&progs).Error; err != nil {
		log.Warn().Err(err).Msg("failed to list programs")
		return nil, StatusReadFailed
	}
	return progs, StatusOK
}

func (c *Store) Get(prog *Program) (*Program, *Status) {
	return c.find(prog)
}
