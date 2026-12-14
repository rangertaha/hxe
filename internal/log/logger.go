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

// Package log holds the process-wide logger. It writes to stderr so stdout
// stays free for command output and for the MCP stdio transport. The level
// is zerolog's global level, set with SetGlobalLevel.
package log

import (
	"io"
	"os"
	"time"

	"github.com/mattn/go-isatty"
	"github.com/rs/zerolog"
)

// Logger is the global logger.
var Logger = newLogger(os.Stderr, false)

func init() {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
}

func newLogger(w io.Writer, caller bool) zerolog.Logger {
	// No color codes when logging to a file or the journal.
	color := false
	if f, ok := w.(*os.File); ok {
		color = isatty.IsTerminal(f.Fd())
	}
	out := zerolog.ConsoleWriter{Out: w, NoColor: !color, TimeFormat: time.DateTime}
	ctx := zerolog.New(out).With().Timestamp()
	if caller {
		ctx = ctx.Caller()
	}
	return ctx.Logger()
}

// SetGlobalLevel sets the minimum level logged. Debug and trace also add
// the caller to each message.
func SetGlobalLevel(level zerolog.Level) {
	zerolog.SetGlobalLevel(level)
	Logger = newLogger(os.Stderr, level <= zerolog.DebugLevel)
}

// With creates a child logger with the field added to its context.
func With() zerolog.Context { return Logger.With() }

// Debug starts a new message with debug level.
func Debug() *zerolog.Event { return Logger.Debug() }

// Info starts a new message with info level.
func Info() *zerolog.Event { return Logger.Info() }

// Warn starts a new message with warn level.
func Warn() *zerolog.Event { return Logger.Warn() }

// Error starts a new message with error level.
func Error() *zerolog.Event { return Logger.Error() }

// MsgLogger adapts the global logger to the NATS server's logger interface.
func MsgLogger() *SimpleLogger {
	return &SimpleLogger{logger: Logger.With().Str("component", "nats").Logger()}
}

// SimpleLogger implements the NATS server's Logger interface.
type SimpleLogger struct {
	logger zerolog.Logger
}

func (n *SimpleLogger) Noticef(format string, v ...any) { n.logger.Info().Msgf(format, v...) }
func (n *SimpleLogger) Warnf(format string, v ...any)   { n.logger.Warn().Msgf(format, v...) }
func (n *SimpleLogger) Fatalf(format string, v ...any)  { n.logger.Fatal().Msgf(format, v...) }
func (n *SimpleLogger) Errorf(format string, v ...any)  { n.logger.Error().Msgf(format, v...) }
func (n *SimpleLogger) Debugf(format string, v ...any)  { n.logger.Debug().Msgf(format, v...) }
func (n *SimpleLogger) Tracef(format string, v ...any)  { n.logger.Trace().Msgf(format, v...) }
