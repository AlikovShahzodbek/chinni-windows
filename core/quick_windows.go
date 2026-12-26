package core

import (
	"errors"
	"os"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// idBothDirInfo is FILE_ID_BOTH_DIR_INFO. The name follows it.
type idBothDirInfo struct {
	next, index                          uint32
	created, accessed, modified, changed int64
	length, taken                        int64
	attributes, nameBytes, tag           uint32
	shortBytes                           byte
	_                                    byte
	short                                [12]uint16
	_                                    uint16
	id                                   int64
	name                                 [1]uint16
}

const (
	folderBlock = 128 << 10
	idBoth      = 10
	idBothFirst = 11
)

var blocks = sync.Pool{New: func() any { b := make([]int64, folderBlock/8); return &b }}

func fromTicks(t int64) time.Time {
	// From 1601 to 1970, in tenths of a microsecond.
	const gap = 116444736000000000
	return time.Unix((t-gap)/1e7, (t-gap)%1e7*100)
}

// Quick reads one folder for the map: many files in one call, and with each the number the disk knows it by.
// Where the disk has no such numbers, it is read as always.
func Quick(folder string) ([]Entry, error) {
	p, err := windows.UTF16PtrFromString(long(folder))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return nil, err
		}
		return List(folder)
	}
	defer windows.CloseHandle(h)
	block := blocks.Get().(*[]int64)
	defer blocks.Put(block)
	var out []Entry
	for class := uint32(idBothFirst); ; class = idBoth {
		err := windows.GetFileInformationByHandleEx(h, class, (*byte)(unsafe.Pointer(&(*block)[0])), folderBlock)
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) || (err != nil && errors.Is(err, windows.ERROR_FILE_NOT_FOUND)) {
			return out, nil
		}
		if err != nil {
			if class == idBothFirst {
				return List(folder)
			}
			return out, err
		}
		at := unsafe.Pointer(&(*block)[0])
		for {
			d := (*idBothDirInfo)(at)
			name := string(utf16.Decode(unsafe.Slice(&d.name[0], d.nameBytes/2)))
			if name != "." && name != ".." {
				out = append(out, d.entry(name))
			}
			if d.next == 0 {
				break
			}
			at = unsafe.Add(at, d.next)
		}
	}
}

func (d *idBothDirInfo) entry(name string) Entry {
	a := d.attributes
	e := Entry{Name: name, Dir: a&windows.FILE_ATTRIBUTE_DIRECTORY != 0, System: a&windows.FILE_ATTRIBUTE_SYSTEM != 0,
		Cloud: a&(attrRecallOnOpen|attrRecallOnData|windows.FILE_ATTRIBUTE_OFFLINE) != 0, Size: d.length, Length: d.length,
		Modified: fromTicks(d.modified), Accessed: fromTicks(d.accessed), Created: fromTicks(d.created), Attr: a & marks, Sealed: a&windows.FILE_ATTRIBUTE_ENCRYPTED != 0, Number: uint64(d.id)}
	if a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		if d.tag&0xFFFF0FFF == 0x9000001A {
			e.Cloud = true
		} else {
			e.Link = true
		}
	}
	// What it really takes on the disk stands right here.
	if !e.Dir && !e.Link && (e.Cloud || a&(windows.FILE_ATTRIBUTE_COMPRESSED|windows.FILE_ATTRIBUTE_SPARSE_FILE) != 0) {
		e.Size = min(d.length, d.taken)
	}
	return e
}
