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

/*
Copyright © 2025 Rangertaha <rangertaha@gmail.com>
*/
package internal

import (
	"fmt"
	"regexp"
	"runtime/debug"
)

const NAME = "hxe"

// Release builds set these with -ldflags "-X". Other builds fall back to
// the commit and time Go records from the git checkout.
var (
	VERSION  = "0.2.0-dev"
	COMMIT   = ""
	COMPILED = ""
)

// semver matches the version format NATS services require.
var semver = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

// SemVer is VERSION if it is a valid semantic version, else "0.0.0-dev".
func SemVer() string {
	if semver.MatchString(VERSION) {
		return VERSION
	}
	return "0.0.0-dev"
}

func init() {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision" && COMMIT == "":
			COMMIT = s.Value[:min(7, len(s.Value))]
		case s.Key == "vcs.time" && COMPILED == "":
			COMPILED = s.Value[:min(10, len(s.Value))]
		}
	}
}

const BANNER = `   
  _   _          
 | | | |_  _____ 
 | |_| \ \/ / _ \
 |  _  |>  <  __/
 |_| |_/_/\_\___|
                         
 Host eXecution Engine
______________________________________________
COMMIT:  %s
AUTHOR:  Rangertaha
VERSION: v%s
DATE:    %s

`

func Banner() string {
	return fmt.Sprintf(BANNER, COMMIT, VERSION, COMPILED)
}

func PrintBanner() {
	fmt.Print(Banner())
}
