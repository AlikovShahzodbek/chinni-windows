//go:build !windows

package core

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Only for tests away from Windows.

func toEntry(i os.FileInfo) Entry {
	var number uint64
	if s, ok := i.Sys().(*syscall.Stat_t); ok {
		number = s.Ino
	}
	return Entry{Number: number, Name: i.Name(), Dir: i.IsDir(), Link: i.Mode()&os.ModeSymlink != 0, Size: i.Size(), Modified: i.ModTime(), Accessed: i.ModTime(), Created: i.ModTime(), Length: i.Size()}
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

func Quick(folder string) ([]Entry, error) { return List(folder) }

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

// dress gives a thawed file its times.
func dress(path string, f Fact) error {
	t := time.Unix(0, f.Modified)
	return os.Chtimes(path, t, t)
}

func hasStreams(string) bool { return false }

func long(path string) string { return path }

func openCold(path string) (io.ReaderAt, int64, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, nil, err
	}
	i, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, nil, err
	}
	return f, i.Size(), func() { f.Close() }, nil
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
