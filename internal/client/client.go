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

// Package client connects to an hxe server and exposes its services.
package client

import (
	"fmt"

	"github.com/nats-io/nats.go"
	"github.com/rangertaha/hxe/internal/config"
	programs "github.com/rangertaha/hxe/internal/services/program/client"
)

// Client is a connection to an hxe server.
type Client struct {
	Config   *config.Client
	Programs *programs.Client
	conn     *nats.Conn
}

// New connects to the server described by the client profile.
func New(c *config.Client) (*Client, error) {
	conn, err := nats.Connect(c.Url, c.Options())
	if err != nil {
		return nil, fmt.Errorf("connecting to %s: %w", c.Url, err)
	}
	return &Client{
		Config:   c,
		Programs: programs.New(conn, c.Timeout),
		conn:     conn,
	}, nil
}

// Close closes the connection.
func (c *Client) Close() {
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
}
