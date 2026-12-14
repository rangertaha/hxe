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
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsimple"
	"github.com/rangertaha/hxe/internal"
	"github.com/urfave/cli/v3"
)

const (
	AGENT_CONFIG_FILE = "agent.hcl"
	AGENT_DB_FILE     = "agent.db"
)

//go:embed agent.hcl
var DefaultAgentConfig []byte

type (
	// AgentConfig is the server's configuration (agent.hcl).
	AgentConfig struct {
		ID      string `hcl:"id,optional"`
		Debug   bool   `hcl:"debug,optional"`
		Version string `hcl:"version,optional"`
		Banner  bool   `hcl:"banner,optional"`
		// Data is where the database and program state are kept. A relative
		// path is relative to the config file. Defaults to the config file's
		// directory.
		Data string `hcl:"data,optional"`

		Server   Server     `hcl:"server,block"`
		Services []*Service `hcl:"service,block"`

		configFile string
		configDir  string
	}

	// Service is a "service" block. Config holds the rest of the block for
	// the service to decode.
	Service struct {
		ID        string   `hcl:"id,label"`
		Directory string   `hcl:"directory,optional"`
		Config    hcl.Body `hcl:"config,remain"`
	}
)

// NewAgentConfig builds the config by applying options in order.
func NewAgentConfig(options ...func(*AgentConfig) error) (*AgentConfig, error) {
	c := &AgentConfig{
		Banner:  true,
		Version: internal.VERSION,
	}
	for _, opt := range options {
		if err := opt(c); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// AgentCliOpts loads the file given with --config, or the default one.
func AgentCliOpts(ctx context.Context, cmd *cli.Command) func(c *AgentConfig) error {
	return func(c *AgentConfig) error {
		if file := cmd.String("config"); file != "" {
			return AgentFileOpts(file)(c)
		}
		return AgentDefaultOpts()(c)
	}
}

// AgentFileOpts loads the agent config from path. Data (database, logs) is
// kept next to the config file unless data is set.
func AgentFileOpts(path string) func(*AgentConfig) error {
	return func(c *AgentConfig) error {
		if path == "" {
			return fmt.Errorf("config file path is required")
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		c.configFile = abs
		c.configDir = filepath.Dir(abs)
		return c.decode()
	}
}

// AgentDefaultOpts loads agent.hcl from the user config directory, writing
// the default config there on first run.
func AgentDefaultOpts() func(*AgentConfig) error {
	return func(c *AgentConfig) error {
		dir, err := UserDir()
		if err != nil {
			return err
		}
		c.configDir = dir
		c.configFile = filepath.Join(dir, AGENT_CONFIG_FILE)
		if err := createFileIfNotExists(c.configFile, DefaultAgentConfig); err != nil {
			return fmt.Errorf("error creating config file: %w", err)
		}
		return c.decode()
	}
}

func (c *AgentConfig) decode() error {
	if err := hclsimple.DecodeFile(c.configFile, CtxFunctions, c); err != nil {
		return fmt.Errorf("error parsing config file: %w", err)
	}
	return nil
}

// Dir is the directory holding the agent's data.
func (c *AgentConfig) Dir() string {
	if c.Data == "" {
		return c.configDir
	}
	if filepath.IsAbs(c.Data) {
		return c.Data
	}
	return filepath.Join(c.configDir, c.Data)
}

// DatabaseFile is the path of the agent's SQLite database.
func (c *AgentConfig) DatabaseFile() string {
	return filepath.Join(c.Dir(), AGENT_DB_FILE)
}

// UserDir is the default hxe config directory, e.g. ~/.config/hxe.
func UserDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("error getting user config directory: %w", err)
	}
	return filepath.Join(dir, CONFIG_DIR), nil
}
