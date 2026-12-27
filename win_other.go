//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"chinni/core"
)

// Only for tests away from Windows.

var errNone = errors.New("faqat Windows uçun")

func tell(text string)                        { fmt.Fprintln(os.Stderr, text) }
func openWindow(core.Workspace, string) error { return errNone }
func openTool(string) error                   { return errNone }
func reveal(string) error                     { return errNone }
func start(string, ...string)                 {}

func isWatching() bool          { return false }
func setWatch(bool) error       { return errNone }
func hasTray() bool             { return false }
func setTray(bool) error        { return errNone }
func trayAt() string            { return "" }
func keepTray()                 {}
func renewTray()                {}
func tray(core.Workspace, bool) {}
func binSize(string) int64      { return 0 }

func onBattery() bool { return false }
func calm(bool)       {}

func runTool(string) error     { return errNone }
func elevatedReg(string) error { return errNone }

// The pretend uninstaller empties the pretend list.
func runUninstaller(_, _ string, _, _ func() bool) error {
	time.Sleep(2 * time.Second)
	return os.WriteFile(os.Getenv("CHINNI_APPS"), []byte("[]"), 0o600)
}

func notify(title, text string) (bool, int) { fmt.Println(title + "\n" + text); return false, 0 }
