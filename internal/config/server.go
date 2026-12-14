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
}
