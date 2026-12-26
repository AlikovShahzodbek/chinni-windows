//go:build !windows

package core

import (
	"os"
	"path/filepath"
	"syscall"
)

// Only for tests away from Windows.

func toEntry(i os.FileInfo) Entry {
	return Entry{Name: i.Name(), Dir: i.IsDir(), Link: i.Mode()&os.ModeSymlink != 0, Size: i.Size(), Modified: i.ModTime(), Accessed: i.ModTime(), Created: i.ModTime()}
}

func List(folder string) ([]Entry, error) {
	d, err := os.ReadDir(folder)
	var out []Entry
	for _, e := range d {
		if i, err := e.Info(); err == nil {
			out = append(out, toEntry(i))
		}
	}
	return out, err
}

func Stat(path string) (Entry, error) {
	i, err := os.Lstat(path)
	if err != nil {
		return Entry{}, err
	}
	return toEntry(i), nil
}

func move(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return os.ErrExist
	}
	return os.Rename(filepath.Clean(from), filepath.Clean(to))
}

func remove(path string) error { return os.Remove(path) }

func Space(path string) (total, free int64) {
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) != nil {
		return 0, 0
	}
	return int64(s.Blocks) * s.Bsize, int64(s.Bavail) * s.Bsize
}

func Running() map[string]bool { return map[string]bool{} }

func longName(p string) string { return p }

type fileID struct {
	volume, node uint64
	names        uint64
}

func openRead(path string) (*os.File, fileID, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fileID{}, err
	}
	var s syscall.Stat_t
	if err := syscall.Fstat(int(f.Fd()), &s); err != nil {
		f.Close()
		return nil, fileID{}, err
	}
	return f, fileID{uint64(s.Dev), s.Ino, uint64(s.Nlink)}, nil
}

func otherDisks(string) []string { return nil }
