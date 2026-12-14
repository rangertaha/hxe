//go:build !unix

package shim

import (
	"os/exec"
	"syscall"

	"github.com/rangertaha/hxe/internal/services/program/models"
)

func sysProcAttr(*models.Program) (*syscall.SysProcAttr, error) { return nil, nil }

func terminate(cmd *exec.Cmd) error { return cmd.Process.Kill() }

func kill(cmd *exec.Cmd) error { return cmd.Process.Kill() }

func groupAlive(*exec.Cmd) bool { return false }

func detached() *syscall.SysProcAttr { return nil }

func alive(pid int) bool { return false }

func privateDir(string) error { return nil }
