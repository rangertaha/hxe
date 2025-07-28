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
	"fmt"
	"os"
	"regexp"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/rangertaha/hxe/internal/log"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

// // Common status codes and messages
// var (
// 	StatusOK             = &Status{Code: 200, Message: "OK"}                  // Operation completed successfully
// 	StatusCreated        = &Status{Code: 201, Message: "Created"}             // Resource created successfully
// 	StatusBadRequest     = &Status{Code: 400, Message: "invalid request"}     // Invalid request parameters
// 	StatusUnauthorized   = &Status{Code: 401, Message: "unauthorized"}        // Authentication required
// 	StatusForbidden      = &Status{Code: 403, Message: "forbidden"}           // Permission denied
// 	StatusNotFound       = &Status{Code: 404, Message: "not found"}           // Resource not found
// 	StatusConflict       = &Status{Code: 409, Message: "conflict"}            // Resource conflict
// 	StatusInternalError  = &Status{Code: 500, Message: "internal error"}      // Internal server error
// 	StatusNotImplemented = &Status{Code: 501, Message: "not implemented"}     // Operation not implemented
// 	StatusUnavailable    = &Status{Code: 503, Message: "service unavailable"} // Service unavailable

// 	// CRUD operation status messages
// 	StatusCreateSuccess = &Status{Code: 201, Message: "created successfully"}
// 	StatusReadSuccess   = &Status{Code: 200, Message: "retrieved successfully"}
// 	StatusUpdateSuccess = &Status{Code: 200, Message: "updated successfully"}
// 	StatusDeleteSuccess = &Status{Code: 200, Message: "deleted successfully"}

// 	// preexistings
// 	StatusExists  = &Status{Code: 409, Message: "already exists"}
// 	StatusDeleted = &Status{Code: 404, Message: "already deleted"}

// 	StatusCreateFailed = &Status{Code: 500, Message: "failed to create"}
// 	StatusReadFailed   = &Status{Code: 500, Message: "failed to retrieve"}
// 	StatusUpdateFailed = &Status{Code: 500, Message: "failed to update"}
// 	StatusDeleteFailed = &Status{Code: 500, Message: "failed to delete"}

// 	// Processs status messages
// 	StatusRunning   = &Status{Code: 200, Message: "running"}
// 	StatusStopped   = &Status{Code: 200, Message: "stopped"}
// 	StatusFailed    = &Status{Code: 500, Message: "failed"}
// 	StatusKilled    = &Status{Code: 200, Message: "killed"}
// 	StatusRestarted = &Status{Code: 200, Message: "restarted"}
// )

// type Status struct {
// 	Code    int    `json:"code"`
// 	Message string `json:"message"`
// }

type Request struct {
	Program *models.Program `json:"program"`
}

type Response struct {
	Status   *models.Status    `json:"status"`
	Programs []*models.Program `json:"programs"`
}

// func (s *models.Status) String() string {
// 	return fmt.Sprintf("Status: %d, Message: %s", s.Code, s.Message)
// }

func (s *Response) printStatus() {
	if s.Status != nil {
		if log.IsDebug() {
			fmt.Println(s.Status.String())
		}
	}
}

// Print formats and prints the list of programs in a beautiful bubble tea table
func (s *Response) DetailPrint() {

	if len(s.Programs) == 0 {
		fmt.Println("No program found!")
	}

	for _, program := range s.Programs {
		if s.Programs != nil {
			t := table.NewWriter()
			t.Style().Options.SeparateRows = false
			t.SetOutputMirror(os.Stdout)
			t.AppendHeader(table.Row{"Propery", "Value"})
			t.AppendRows([]table.Row{
				{"ID", program.ID},
				{"Name", program.Name},
				{"Enabled", program.Enabled},
				{"Created", program.Created},
				{"Updated", program.Updated},
				{"Deteted", program.Deleted},
				{"Description", program.Desc},
				{"Directory", program.Dir},
				{"Path", program.Path},
				{"PreExec", program.PreExec},
				{"Exec", program.Exec},
				{"PostExec", program.PostExec},
				{"Args", program.Args},
				{"Autostart", program.Autostart},
				{"Retries", program.Retries},
				{"Processes", len(program.Processes)},
			})
			t.Render()
		}
	}

	s.printStatus()
}

// Print formats and prints the list of programs in a beautiful bubble tea table
func (s *Response) ListPrint() {
	if len(s.Programs) == 0 {
		fmt.Println("No programs found!")
		return
	}
	t := table.NewWriter()
	// t.SetAutoIndex(true)

	execTransformer := text.Transformer(func(val interface{}) string {
		var re = regexp.MustCompile(`/\w+/\w+/`)
		var str = fmt.Sprintf("%s", val)
		return text.Trim(re.ReplaceAllString(str, "/../"), 30)
	})
	descTransformer := text.Transformer(func(val interface{}) string {
		var str = fmt.Sprintf("%s", val)
		if len(str) > 30 {
			return str[:27] + "..."
		}
		return str
	})

	t.Style().Options.SeparateRows = false
	t.SetColumnConfigs([]table.ColumnConfig{
		{Number: 1, WidthMax: 5},                                // ID column
		{Number: 2, WidthMax: 20},                               // Name
		{Number: 3, WidthMax: 30, Transformer: descTransformer}, // Description
		{Number: 4, WidthMax: 30, Transformer: execTransformer}, // Exec
		{Number: 5, WidthMax: 5},                                // AutoStart
		{Number: 6, WidthMax: 5},                                // PS
		{Number: 6, WidthMax: 5},                                // Retries
		{Number: 7, WidthMax: 7},                                // Enabled
	})

	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(table.Row{"#", "Name", "Description", "Command", "Start", "PSs", "Retry", "Enabled"})
	for _, p := range s.Programs {
		t.AppendRows([]table.Row{
			{p.ID, p.Name, p.Desc, p.Exec, p.Autostart, len(p.Processes), p.Retries, p.Enabled},
		})
	}
	t.AppendSeparator()
	t.AppendFooter(table.Row{"TOTAL", len(s.Programs)})
	t.Render()

	s.printStatus()
}

// List all services

func mkIdRequest(id []byte) ([]byte, error) {
	if regexp.MustCompile(`^\d+$`).MatchString(string(id)) {
		return []byte(fmt.Sprintf("{\"program\": {\"id\": %s}}", id)), nil
	}
	return nil, fmt.Errorf("invalid id: %s", id)
}
