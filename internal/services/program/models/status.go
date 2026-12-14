package models

import "fmt"

// Common status codes and messages
var (
	StatusOK             = &Status{Code: 200, Message: "OK"}
	StatusCreated        = &Status{Code: 201, Message: "created"}
	StatusBadRequest     = &Status{Code: 400, Message: "invalid request"}
	StatusNotFound       = &Status{Code: 404, Message: "not found"}
	StatusExists         = &Status{Code: 409, Message: "already exists"}
	StatusInternalError  = &Status{Code: 500, Message: "internal error"}
	StatusNotImplemented = &Status{Code: 501, Message: "not implemented"}

	StatusCreateFailed = &Status{Code: 500, Message: "failed to create"}
	StatusReadFailed   = &Status{Code: 500, Message: "failed to retrieve"}
	StatusUpdateFailed = &Status{Code: 500, Message: "failed to update"}
	StatusDeleteFailed = &Status{Code: 500, Message: "failed to delete"}
)

type Status struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Status) String() string {
	return fmt.Sprintf("Status: %d, Message: %s", s.Code, s.Message)
}

// OK reports whether the status is a success code.
func (s *Status) OK() bool {
	return s != nil && s.Code >= 200 && s.Code < 300
}

// Errorf returns a status with the given code and a custom message.
func Errorf(code int, format string, args ...any) *Status {
	return &Status{Code: code, Message: fmt.Sprintf(format, args...)}
}
