package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	virtdisk    = windows.NewLazySystemDLL("virtdisk.dll")
	openDisk    = virtdisk.NewProc("OpenVirtualDisk")
	compactDisk = virtdisk.NewProc("CompactVirtualDisk")
	diskShare   = virtdisk.NewProc("GetVirtualDiskOperationProgress")
)

func registered() []distro {
	const all = `Software\Microsoft\Windows\CurrentVersion\Lxss`
	k, err := registry.OpenKey(registry.CURRENT_USER, all, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	var out []distro
	for _, n := range names {
		k, err := registry.OpenKey(registry.CURRENT_USER, all+`\`+n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		d := distro{}
		d.name, _, _ = k.GetStringValue("DistributionName")
		d.folder, _, _ = k.GetStringValue("BasePath")
		if d.file, _, err = k.GetStringValue("VhdFileName"); err != nil || d.file == "" {
			d.file = "ext4.vhdx"
		}
		// The first kind of WSL has no disk of its own.
		version, _, err := k.GetIntegerValue("Version")
		k.Close()
		if d.name != "" && d.folder != "" && filepath.Base(d.file) == d.file && (err != nil || version != 1) {
			out = append(out, d)
		}
	}
	return out
}

// dense: Windows refuses to shrink such a file.
func dense(path string) bool {
	p, err := windows.UTF16PtrFromString(long(path))
	if err != nil {
		return true
	}
	a, err := windows.GetFileAttributes(p)
	return err != nil || a&(windows.FILE_ATTRIBUTE_SPARSE_FILE|windows.FILE_ATTRIBUTE_COMPRESSED|windows.FILE_ATTRIBUTE_ENCRYPTED) != 0
}

func quietly(most time.Duration, file string, args ...string) {
	ctx, stop := context.WithTimeout(context.Background(), most)
	defer stop()
	c := exec.CommandContext(ctx, file, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	// A child that lives on must not hold this up.
	c.WaitDelay = 2 * time.Second
	_ = c.Run()
}

func wsl() string {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return ""
	}
	if f := filepath.Join(dir, "wsl.exe"); isFile(f) {
		return f
	}
	return ""
}

// trim asks the system inside to tell the disk which blocks it no longer uses. Where that fails, less comes free.
func trim(name string) {
	if f := wsl(); f != "" {
		quietly(10*time.Minute, f, "-d", name, "-u", "root", "-e", "sh", "-c",
			`PATH=$PATH:/sbin:/usr/sbin; grep ' ext4 rw' /proc/mounts | sort -u -k1,1 | while read a m b; do fstrim "$m"; done; sync`)
	}
}

func stopLinux() {
	if f := wsl(); f != "" {
		quietly(time.Minute, f, "--shutdown")
	}
}

func stopDocker() {
	f := filepath.Join(os.Getenv("ProgramFiles"), "Docker", "Docker", "resources", "bin", "docker.exe")
	if isFile(f) {
		quietly(2*time.Minute, f, "desktop", "stop")
	}
}

// alone tells whether nobody else has the file open.
func alone(path string) bool {
	p, err := windows.UTF16PtrFromString(long(path))
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false
	}
	windows.CloseHandle(h)
	return true
}

// compact lets Windows itself shrink the file, by the function behind "compact vdisk". The disk is not attached, so no administrator
// is needed. It may be broken off at any moment without harm to what is inside.
func compact(path string, note func(share float64)) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ErrSqueeze
	}
	kind := struct {
		device uint32
		vendor windows.GUID
	}{3, windows.GUID{Data1: 0xEC984AEC, Data2: 0xA0F9, Data3: 0x47E9, Data4: [8]byte{0x90, 0x1F, 0x71, 0x41, 0x5A, 0x66, 0x34, 0x5B}}}
	const metaops = 0x00200000
	var h windows.Handle
	if openDisk.Find() != nil {
		return ErrSqueeze
	}
	if r, _, _ := openDisk.Call(uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(p)), metaops, 0, 0, uintptr(unsafe.Pointer(&h))); r != 0 {
		if windows.Errno(r) == windows.ERROR_SHARING_VIOLATION {
			return ErrLinux
		}
		return ErrSqueeze
	}
	defer windows.CloseHandle(h)
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return ErrSqueeze
	}
	defer windows.CloseHandle(event)
	// Windows writes into these until the end.
	work := &struct {
		over  windows.Overlapped
		how   [2]uint32
		state struct {
			status    uint32
			now, goal uint64
		}
	}{over: windows.Overlapped{HEvent: event}, how: [2]uint32{1, 0}}
	r, _, _ := compactDisk.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&work.how)), uintptr(unsafe.Pointer(&work.over)))
	for windows.Errno(r) == windows.ERROR_IO_PENDING {
		_, _ = windows.WaitForSingleObject(event, 500)
		if r, _, _ := diskShare.Call(uintptr(h), uintptr(unsafe.Pointer(&work.over)), uintptr(unsafe.Pointer(&work.state))); r != 0 {
			return ErrSqueeze
		}
		if work.state.goal > 0 {
			note(min(1, float64(work.state.now)/float64(work.state.goal)))
		}
		r = uintptr(work.state.status)
	}
	if r != 0 {
		return ErrSqueeze
	}
	return nil
}
