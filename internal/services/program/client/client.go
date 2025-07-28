/*
 * HXE - Host-based Process Execution Engine
 * Copyright (C) 2025 rangertaha@gmail.com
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

package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/rangertaha/hxe/internal/log"
	"github.com/rs/zerolog"
)

// Client is a client used internally to manage services
type Client struct {
	nc  *nats.Conn
	log zerolog.Logger
}

func New(nc *nats.Conn) *Client {
	return &Client{nc: nc, log: log.With().Logger()}
}

// List all services
func (c *Client) List() (resp *Response, err error) {
	return c.request("list", []byte("{}"))
}

// Get a service
func (c *Client) Get(id []byte) (resp *Response, err error) {
	if id, err = mkIdRequest(id); err != nil {
		return nil, err
	}
	return c.request("get", id)
}

// Create a service
func (c *Client) Create(file []byte) (resp *Response, err error) {
	return c.request("create", file)
}

// Update a service
func (c *Client) Update(file []byte) (resp *Response, err error) {
	return c.request("update", file)
}

// Delete a service
func (c *Client) Delete(id []byte) (resp *Response, err error) {
	if id, err = mkIdRequest(id); err != nil {
		return nil, err
	}
	return c.request("delete", id)
}

// Start a service
func (c *Client) Start(id []byte) (resp *Response, err error) {
	if id, err = mkIdRequest(id); err != nil {
		return nil, err
	}
	return c.request("start", id)
}

// Stop a service
func (c *Client) Stop(id []byte) (resp *Response, err error) {
	if id, err = mkIdRequest(id); err != nil {
		return nil, err
	}
	return c.request("stop", id)
}

// Restart a service
func (c *Client) Restart(id []byte) (resp *Response, err error) {
	if id, err = mkIdRequest(id); err != nil {
		return nil, err
	}
	return c.request("restart", id)
}

func (c *Client) request(method string, file []byte) (resp *Response, err error) {
	c.log.Debug().Msgf("requesting program.%s: %s", method, string(file))
	msg, err := c.nc.Request(fmt.Sprintf("program.%s", method), file, 5*time.Second)
	if err != nil {
		errMsg := fmt.Sprintf("%s: failed to request program.%s", c.nc.ConnectedUrl(), method)
		c.log.Error().Err(err).Str("url", c.nc.ConnectedUrl()).Msg(errMsg)
		return nil, errors.New(errMsg)
	}
	c.log.Debug().Msgf("programs.%s response: %s", method, string(msg.Data))

	resp = &Response{}
	err = json.Unmarshal(msg.Data, resp)
	if err != nil {
		errMsg := fmt.Sprintf("failed to unmarshal programs.%s response", method)
		c.log.Error().Err(err).Msg(errMsg)
		return nil, errors.New(errMsg)
	}
	return resp, nil
}
