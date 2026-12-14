//go:build unix

package shim

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"syscall"

	"github.com/rangertaha/hxe/internal/services/program/models"
)

// sysProcAttr puts the program in its own process group, so stopping it
// also stops its children, and switches user/group when asked to.
func sysProcAttr(prog *models.Program) (*syscall.SysProcAttr, error) {
	attr := &syscall.SysProcAttr{Setpgid: true}
	if prog.User == "" && prog.Group == "" {
		return attr, nil
	}

	cred := &syscall.Credential{Uid: uint32(os.Getuid()), Gid: uint32(os.Getgid())}
	if prog.User != "" {
		u, err := user.Lookup(prog.User)
		if err != nil {
			return nil, fmt.Errorf("user %q: %w", prog.User, err)
		}
		uid, _ := strconv.ParseUint(u.Uid, 10, 32)
		gid, _ := strconv.ParseUint(u.Gid, 10, 32)
		cred.Uid, cred.Gid = uint32(uid), uint32(gid)
	}
	if prog.Group != "" {
		g, err := user.LookupGroup(prog.Group)
		if err != nil {
			return nil, fmt.Errorf("group %q: %w", prog.Group, err)
		}
		gid, _ := strconv.ParseUint(g.Gid, 10, 32)
		cred.Gid = uint32(gid)
	}

	if cred.Uid == uint32(os.Getuid()) && cred.Gid == uint32(os.Getgid()) {
		return attr, nil
	}
	if os.Getuid() != 0 {
		return nil, fmt.Errorf("running %s as %s:%s needs root", prog.Name, prog.User, prog.Group)
	}
	cred.NoSetGroups = true
	attr.Credential = cred
	return attr, nil
}

func terminate(cmd *exec.Cmd) error {
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
}

func kill(cmd *exec.Cmd) error {
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// groupAlive reports whether any process is left in the program's group.
func groupAlive(cmd *exec.Cmd) bool {
	return syscall.Kill(-cmd.Process.Pid, 0) == nil
}

// detached puts the shim in its own session, so it outlives the server and
// does not get the server's terminal signals.
func detached() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

// alive reports whether a process with this PID exists.
func alive(pid int) bool {
	return pid > 0 && syscall.Kill(pid, 0) == nil
}

// privateDir checks that dir is a directory owned by this user that no one
// else can open, so another user can't plant or read sockets in it.
func privateDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.IsDir() || !ok || int(st.Uid) != os.Getuid() || fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s must be a directory owned by uid %d with mode 0700", dir, os.Getuid())
	}
	return nil
}
