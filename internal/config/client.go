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
	"fmt"
	"path/filepath"
	"time"

	"github.com/hashicorp/hcl/v2/hclsimple"
	"github.com/nats-io/nats.go"

	_ "embed"

	"github.com/urfave/cli/v3"
)

const (
	DefaultPort        = 3143
	DefaultHost        = "127.0.0.1"
	DefaultTimeout     = 10 * time.Second
	CLIENT_CONFIG_FILE = "client.hcl"
)

//go:embed client.hcl
var DefaultClientConfig []byte

type (
	ClientConfig struct {
		Clients    []*Client `hcl:"client,block"`
		profile    string
		configFile string
		configDir  string
	}
	Client struct {
		Name     string        `hcl:"name,label"`
		UseIPC   bool          `hcl:"ipc,optional"`
		Host     string        `hcl:"host,optional"`
		Url      string        `hcl:"url,optional"`
		Port     int           `hcl:"port,optional"`
		Debug    bool          `hcl:"debug,optional"`
		Token    string        `hcl:"token,optional"`
		Password string        `hcl:"password,optional"`
		Username string        `hcl:"username,optional"`
		Timeout  time.Duration `hcl:"timeout,optional"`
	}
)

// New creates a new configuration
func NewClientConfig(options ...func(*ClientConfig) error) (client *Client, err error) {
	s := &ClientConfig{}

	// Apply config options
	for _, opt := range options {
		err := opt(s)
		if err != nil {
			return nil, err
		}
	}

	// Get the client configuration
	if client, err = s.Profile(); err != nil {
		return nil, fmt.Errorf("failed to load client: %w", err)
	}

	return client, nil
}

// ClientCliOpts applies command line flags. A flag only overrides the
// profile's setting when it is given.
func ClientCliOpts(ctx context.Context, cmd *cli.Command) func(c *ClientConfig) error {
	return func(c *ClientConfig) error {
		if file := cmd.String("config"); file != "" {
			c.Clients = nil
			if err := ClientFileOption(file)(c); err != nil {
				return err
			}
		}

		if cmd.IsSet("profile") {
			c.profile = cmd.String("profile")
		}

		for _, client := range c.Clients {
			if cmd.IsSet("url") {
				client.Url = cmd.String("url")
			}
			if cmd.IsSet("username") {
				client.Username = cmd.String("username")
			}
			if cmd.IsSet("password") {
				client.Password = cmd.String("password")
			}
			if cmd.IsSet("timeout") {
				client.Timeout = cmd.Duration("timeout")
			}
		}

		return nil
	}
}

func ClientFileOption(path string) func(*ClientConfig) (err error) {
	return func(c *ClientConfig) (err error) {
		if path == "" {
			return fmt.Errorf("config file path is required")
		}

		if err = hclsimple.DecodeFile(path, CtxFunctions, c); err != nil {
			return fmt.Errorf("error parsing config file: %w", err)
		}
		return nil
	}
}

func ClientDefaultOptions() func(*ClientConfig) (err error) {
	return func(c *ClientConfig) (err error) {
		if c.configDir == "" {
			if c.configDir, err = UserDir(); err != nil {
				return err
			}
			if c.configFile == "" {
				c.configFile = filepath.Join(c.configDir, CLIENT_CONFIG_FILE)
				if err := createFileIfNotExists(c.configFile, DefaultClientConfig); err != nil {
					return fmt.Errorf("error creating config file: %w", err)
				}
			}
		}

		if err = hclsimple.DecodeFile(c.configFile, CtxFunctions, c); err != nil {
			return fmt.Errorf("error parsing config file: %w", err)
		}

		return nil
	}
}

func ClientProfileOpts(profile string) func(*ClientConfig) (err error) {
	return func(c *ClientConfig) (err error) {
		if profile != "" {
			c.profile = profile
		}
		return nil
	}
}

func ClientConfigOpts(config *ClientConfig) func(*ClientConfig) (err error) {
	return func(c *ClientConfig) (err error) {
		if config != nil {
			c.Clients = config.Clients
		}
		return nil
	}
}

// Profile returns the client configuration for the specified profile name
func (c *ClientConfig) Profile(names ...string) (*Client, error) {
	if len(names) == 0 {
		names = append(names, c.profile)
	}

	// Return the first client that matches the profile name
	for _, name := range names {
		for _, client := range c.Clients {
			if client.Name == name {
				client.setDefaults()
				return client, nil
			}
		}
	}
	return nil, fmt.Errorf("client profile %q not found", names[0])
}

func (c *Client) setDefaults() {
	if c.Port == 0 {
		c.Port = DefaultPort
	}
	if c.Url == "" {
		host := c.Host
		if host == "" || host == "0.0.0.0" || c.UseIPC {
			host = "127.0.0.1"
		}
		c.Url = fmt.Sprintf("nats://%s:%d", host, c.Port)
	}
	if c.Timeout == 0 {
		c.Timeout = DefaultTimeout
	}
}

func (c *Client) Options() nats.Option {
	return func(o *nats.Options) error {
		o.Name = "hxe-client"
		o.Url = c.Url
		o.Servers = []string{c.Url}
		o.User = c.Username
		o.Password = c.Password
		o.Token = c.Token
		o.Timeout = c.Timeout
		o.FlusherTimeout = c.Timeout
		return nil
	}
}
