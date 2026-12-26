package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// quiet keeps the black window of a console program from flashing.
func quiet(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func gitProgram() string {
	if p, err := exec.LookPath("git.exe"); err == nil && filepath.IsAbs(p) {
		return p
	}
	for _, p := range []string{filepath.Join(os.Getenv("ProgramFiles"), "Git", "cmd", "git.exe"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Git", "cmd", "git.exe")} {
		if filepath.IsAbs(p) && Exists(p) {
			return p
		}
	}
	return ""
}
