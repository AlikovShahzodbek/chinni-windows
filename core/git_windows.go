package core

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// quiet keeps the black window of a console program from flashing.
func quiet(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// ended tells whether the process with this number, which was there at that time, is gone. Windows gives numbers out again:
// a process that began later is another one. In doubt it is still there.
func ended(pid uint32, at time.Time) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	const running = 259
	var code uint32
	if windows.GetExitCodeProcess(h, &code) == nil && code != running {
		return true
	}
	var began, exit, kernel, user windows.Filetime
	return windows.GetProcessTimes(h, &began, &exit, &kernel, &user) == nil && time.Unix(0, began.Nanoseconds()).After(at.Add(time.Minute))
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
