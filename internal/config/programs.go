/*
 * HXE - Host-based Process Execution Engine
 * Copyright (C) 2025 Rangertaha <rangertaha@gmail.com>
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package config

import (
	"path/filepath"

	"fmt"

	"github.com/hashicorp/hcl/v2/hclsimple"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

// ProgramConfig is a file of "program" blocks.
type ProgramConfig struct {
	Programs []*models.Program `hcl:"program,block"`
}

// LoadProgramConfig reads the programs defined in an HCL file.
func LoadProgramConfig(filename string) ([]*models.Program, error) {
	p := &ProgramConfig{}
	// Load config
	if err := hclsimple.DecodeFile(filename, CtxFunctions, p); err != nil {
		return nil, fmt.Errorf("error parsing config file: %w", err)
	}

	if p.Programs == nil {
		return nil, fmt.Errorf("no programs found in config file")
	}

	// A relative pwd is relative to the file.
	base, err := filepath.Abs(filepath.Dir(filename))
	if err != nil {
		return nil, err
	}
	for _, prog := range p.Programs {
		if prog.Dir != "" && !filepath.IsAbs(prog.Dir) {
			prog.Dir = filepath.Join(base, prog.Dir)
		}
	}
	return p.Programs, nil
}
