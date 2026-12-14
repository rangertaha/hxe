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
	"os"
	"strings"

	"github.com/rangertaha/hxe/internal/services/program/models"
)

// Server is the "server" block: where the embedded NATS server listens.
type Server struct {
	Name     string `hcl:"name,label"`
	Host     string `hcl:"host,optional"`
	Port     int    `hcl:"port,optional"`
	Debug    bool   `hcl:"debug,optional"`
	Username string `hcl:"username,optional"`
	Password string `hcl:"password,optional"`
	Token    string `hcl:"token,optional"`
	// Metrics is the address Prometheus metrics are served on, e.g.
	// "127.0.0.1:9143". "off" disables it.
	Metrics string `hcl:"metrics,optional"`
	// Node names this server in a cluster. Defaults to the host name.
	Node string `hcl:"node,optional"`
	// Cluster joins this server to other hxe servers.
	Cluster *Cluster `hcl:"cluster,block"`
}

// Cluster is the "cluster" block in "server": the NATS route listener and
// the other servers to connect to.
type Cluster struct {
	Name   string   `hcl:"name,optional"` // the same on every server, default "hxe"
	Host   string   `hcl:"host,optional"` // default: the server's host
	Port   int      `hcl:"port,optional"` // default 6222
	Routes []string `hcl:"routes,optional"`
	// Routes between servers log in with these, if set.
	Username string `hcl:"username,optional"`
	Password string `hcl:"password,optional"`
}

// DefaultClusterPort is the route port when the cluster block has none.
const DefaultClusterPort = 6222

// NodeName is the node name: Node, or the host name with characters other
// than letters, digits, "-" and "_" replaced by "-".
func (s *Server) NodeName() string {
	if s.Node != "" {
		return s.Node
	}
	host, err := os.Hostname()
	if err != nil || host == "" {
		return "hxe"
	}
	return strings.Map(func(r rune) rune {
		if models.NodeRune(r) {
			return r
		}
		return '-'
	}, host)
}
