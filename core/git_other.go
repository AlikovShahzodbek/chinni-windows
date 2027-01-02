//go:build !windows

package core

import (
	"os/exec"
	"syscall"
	"time"
)

func quiet(*exec.Cmd) {}

func ended(pid uint32, _ time.Time) bool { return syscall.Kill(int(pid), 0) == syscall.ESRCH }

func gitProgram() string {
	p, _ := exec.LookPath("git")
	return p
}
