//go:build !windows

package core

import "os"

// Only for tests away from Windows: "squeezing" halves the file.

func registered() []distro   { return nil }
func dense(string) bool      { return false }
func trim(string)            {}
func stopLinux()             {}
func stopDocker()            {}
func alone(path string) bool { return isFile(path) }

func compact(path string, note func(float64)) error {
	e, err := Stat(path)
	if err != nil {
		return ErrSqueeze
	}
	note(.5)
	return os.Truncate(path, e.Length/2)
}
