// Package core finds what can be cleaned on a Windows PC and moves it away safely. It knows nothing of the window.
package core

import (
	"path/filepath"
	"strings"
	"time"
)

// Entry is one name in a folder, as the disk lists it.
type Entry struct {
	Name string
	Dir  bool
	// Link is a junction, a symbolic link or anything else that leads elsewhere. It is never followed and never offered.
	Link bool
	// Cloud belongs to OneDrive or a like service: deleting it here deletes it everywhere.
	Cloud bool
	// System is marked by Windows as its own.
	System   bool
	Size     int64
	Modified time.Time
	Accessed time.Time
	// Created is when it came to this disk.
	Created time.Time
	// Length is how much there is to read. Size may be less, when Windows keeps the file packed.
	Length int64
	// Attr is what of the marks of Windows is to be given back: read-only, hidden and archive.
	Attr uint32
	// Number is what the disk knows the file by. Two names with one number are one file. Zero when it is not known.
	Number uint64
	// Sealed: encrypted by Windows for one person.
	Sealed bool
}

// Same tells whether two paths name the same place. Windows does not tell capital letters apart.
func Same(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

// Inside tells whether path lies somewhere below folder.
func Inside(path, folder string) bool {
	_, ok := below(path, folder)
	return ok
}

// below gives the names that lead from folder to path.
func below(path, folder string) ([]string, bool) {
	p, f := filepath.Clean(path), filepath.Clean(folder)
	if !strings.HasSuffix(f, string(filepath.Separator)) {
		f += string(filepath.Separator)
	}
	if len(p) <= len(f) || !strings.EqualFold(p[:len(f)], f) {
		return nil, false
	}
	return strings.Split(p[len(f):], string(filepath.Separator)), true
}

// Measure is what a file or folder takes and when something in it last changed.
type Measure struct {
	Size   int64
	Newest time.Time
	// Partial: some folder in it could not be read.
	Partial bool
}

// MeasureTree adds up a file or folder. Links are not followed.
func MeasureTree(path string) (Measure, error) {
	e, err := Stat(path)
	if err != nil {
		return Measure{}, err
	}
	m := Measure{Size: e.Size, Newest: e.Modified}
	if e.Dir {
		m.Size = 0
		if !e.Link {
			m.add(path)
		}
	}
	return m, nil
}

func (m *Measure) add(folder string) {
	list, err := List(folder)
	if err != nil {
		m.Partial = true
	}
	for _, e := range list {
		if e.Modified.After(m.Newest) {
			m.Newest = e.Modified
		}
		switch {
		case e.Link:
		case e.Dir:
			m.add(filepath.Join(folder, e.Name))
		default:
			m.Size += e.Size
		}
	}
}
