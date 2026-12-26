//go:build !windows

package core

import "os/exec"

func quiet(*exec.Cmd) {}

func gitProgram() string {
	p, _ := exec.LookPath("git")
	return p
}
