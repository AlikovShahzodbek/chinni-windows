package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	findFirstEx      = kernel32.NewProc("FindFirstFileExW")
	getCompressed    = kernel32.NewProc("GetCompressedFileSizeW")
	attrRecallOnOpen = uint32(0x40000)
	attrRecallOnData = uint32(0x400000)
)

// long lifts the limit of 260 letters.
func long(path string) string {
	p := filepath.Clean(path)
	if len(p) < 3 || strings.HasPrefix(p, `\\`) {
		return p
	}
	return `\\?\` + p
}

func entry(folder string, d *windows.Win32finddata) Entry {
	a := d.FileAttributes
	e := Entry{
		Name:     windows.UTF16ToString(d.FileName[:]),
		Dir:      a&windows.FILE_ATTRIBUTE_DIRECTORY != 0,
		System:   a&windows.FILE_ATTRIBUTE_SYSTEM != 0,
		Cloud:    a&(attrRecallOnOpen|attrRecallOnData|windows.FILE_ATTRIBUTE_OFFLINE) != 0,
		Size:     int64(d.FileSizeHigh)<<32 | int64(d.FileSizeLow),
		Modified: time.Unix(0, d.LastWriteTime.Nanoseconds()),
		Accessed: time.Unix(0, d.LastAccessTime.Nanoseconds()),
		Created:  time.Unix(0, d.CreationTime.Nanoseconds()),
	}
	if a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		// The mark of OneDrive and its like stands on ordinary files and folders; every other mark leads elsewhere.
		if d.Reserved0&0xFFFF0FFF == 0x9000001A {
			e.Cloud = true
		} else {
			e.Link = true
		}
	}
	// Asking costs a call for each file, and a small one can only be wrong by a little.
	if !e.Dir && !e.Link && (e.Cloud || e.Size >= 64<<10) && (e.Cloud || a&(windows.FILE_ATTRIBUTE_COMPRESSED|windows.FILE_ATTRIBUTE_SPARSE_FILE) != 0) {
		// What it really takes on the disk, not what it says.
		if p, err := windows.UTF16PtrFromString(long(filepath.Join(folder, e.Name))); err == nil {
			var high uint32
			low, _, errno := getCompressed.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&high)))
			if uint32(low) != 0xFFFFFFFF || errno == windows.ERROR_SUCCESS {
				e.Size = int64(high)<<32 | int64(uint32(low))
			}
		}
	}
	return e
}

// List reads one folder without opening the files in it. What it could read is returned even with an error.
func List(folder string) ([]Entry, error) {
	p, err := windows.UTF16PtrFromString(strings.TrimSuffix(long(folder), `\`) + `\*`)
	if err != nil {
		return nil, err
	}
	// The structure in x/sys is two letters shorter than what Windows writes.
	var room struct {
		data windows.Win32finddata
		_    [4]uint16
	}
	d := &room.data
	// 1: without the short names. 2: in big portions.
	r, _, err := findFirstEx.Call(uintptr(unsafe.Pointer(p)), 1, uintptr(unsafe.Pointer(&room)), 0, 0, 2)
	h := windows.Handle(r)
	if h == windows.InvalidHandle {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return nil, nil
		}
		return nil, err
	}
	defer windows.FindClose(h)
	var out []Entry
	for {
		if e := entry(folder, d); e.Name != "." && e.Name != ".." {
			out = append(out, e)
		}
		if err := windows.FindNextFile(h, d); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				return out, nil
			}
			return out, err
		}
	}
}

// Stat looks at one file or folder itself, never at where it leads.
func Stat(path string) (Entry, error) {
	path = filepath.Clean(path)
	if strings.ContainsAny(filepath.Base(path), "*?") {
		return Entry{}, os.ErrNotExist
	}
	p, err := windows.UTF16PtrFromString(long(path))
	if err != nil {
		return Entry{}, err
	}
	var d windows.Win32finddata
	h, err := windows.FindFirstFile(p, &d)
	if err != nil {
		return Entry{}, err
	}
	windows.FindClose(h)
	return entry(filepath.Dir(path), &d), nil
}

// move renames within one disk. Windows refuses when any file inside is open, which is just what is wanted.
func move(from, to string) error {
	a, err := windows.UTF16PtrFromString(long(from))
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(long(to))
	if err != nil {
		return err
	}
	// No flags: nothing is replaced and nothing is copied to another disk.
	return windows.MoveFileEx(a, b, 0)
}

func remove(path string) error { return os.Remove(long(path)) }

// Space gives the size of the disk and what is free on it.
func Space(path string) (total, free int64) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0
	}
	var mine, all, left uint64
	if windows.GetDiskFreeSpaceEx(p, &mine, &all, &left) != nil {
		return 0, 0
	}
	return int64(all), int64(mine)
}

// Running lists the programs that are open, by file name in small letters. nil when Windows does not tell.
func Running() map[string]bool {
	h, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(h)
	out := map[string]bool{}
	pe := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(h, &pe); err == nil; err = windows.Process32Next(h, &pe) {
		out[strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))] = true
	}
	return out
}

// longName turns C:\Users\SHAHZO~1 into its full form.
func longName(path string) string {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return path
	}
	buf := make([]uint16, 32768)
	n, err := windows.GetLongPathName(p, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		return path
	}
	return windows.UTF16ToString(buf[:n])
}

// fileID is which file it is, whatever its name, and how many names it has.
type fileID struct {
	volume, high, low uint32
	names             uint32
}

func openRead(path string) (*os.File, fileID, error) {
	f, err := os.Open(long(path))
	if err != nil {
		return nil, fileID{}, err
	}
	var i windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &i); err != nil {
		f.Close()
		return nil, fileID{}, err
	}
	return f, fileID{i.VolumeSerialNumber, i.FileIndexHigh, i.FileIndexLow, i.NumberOfLinks}, nil
}

// otherDisks lists the built-in disks besides the one with Windows. Flash drives and network folders are left alone.
func otherDisks(drive string) []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []string
	for i := range 26 {
		root := string(rune('A'+i)) + `:\`
		if mask&(1<<i) != 0 && !Same(root, drive) && windows.GetDriveType(text16(root)) == windows.DRIVE_FIXED {
			out = append(out, root)
		}
	}
	return out
}

func text16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
