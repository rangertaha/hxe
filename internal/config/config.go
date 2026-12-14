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
	"fmt"
	"os"
	"path/filepath"

	"github.com/rangertaha/hxe/internal/log"
)

// CONFIG_DIR is the name of hxe's directory under the user config directory.
const CONFIG_DIR = "hxe"

// createFileIfNotExists writes a default config file on first run. The
// file is private because users add passwords and tokens to it. The notice
// goes to the log (stderr): stdout may be the MCP stdio transport.
func createFileIfNotExists(filename string, contents []byte) error {
	_, err := os.Stat(filename)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			return fmt.Errorf("failed to create directory: %w", err)
		}
		if err := os.WriteFile(filename, contents, 0o600); err != nil {
			return fmt.Errorf("failed to create file: %w", err)
		}
		log.Info().Str("file", filename).Msg("created default config")
	} else if err != nil {
		return fmt.Errorf("error checking file: %w", err)
	}

	return nil
}
