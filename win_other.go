//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"

	"chinni/core"
)

// Only for tests away from Windows.

var errNone = errors.New("faqat Windows uçun")

func tell(text string)                        { fmt.Fprintln(os.Stderr, text) }
func openWindow(core.Workspace, string) error { return errNone }
func openTool(string) error                   { return errNone }
func reveal(string) error                     { return errNone }
func start(string, ...string)                 {}

func isWatching() bool     { return false }
func setWatch(bool) error  { return errNone }
func binSize(string) int64 { return 0 }

func runTool(string) error { return errNone }

func notify(title, text string) (bool, int) { fmt.Println(title + "\n" + text); return false, 0 }
