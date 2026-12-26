package slow

import (
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32    = windows.NewLazySystemDLL("kernel32.dll")
	systemTimes = kernel32.NewProc("GetSystemTimes")
	memory      = kernel32.NewProc("GlobalMemoryStatusEx")
	power       = kernel32.NewProc("GetSystemPowerStatus")
	tick        = kernel32.NewProc("GetTickCount64")
)

// Windows counts time in tenths of a microsecond.
func span(n int64) time.Duration { return time.Duration(n * 100) }

func (r *Reading) times() error {
	var idle, kernel, user int64
	// The time of the kernel has the idle time in it.
	if ok, _, err := systemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); ok == 0 {
		return err
	}
	r.All, r.Busy = span(kernel+user), span(kernel+user-idle)
	return nil
}

// Look reads the counters of Windows. No rights are needed for it.
func Look(drive string) (Reading, error) {
	r := Reading{At: time.Now()}
	if err := r.times(); err != nil {
		return r, err
	}
	m := struct {
		size, load                                                         uint32
		total, free, pageTotal, pageFree, ownTotal, ownFree, ownFreeExtend uint64
	}{}
	m.size = uint32(unsafe.Sizeof(m))
	if ok, _, err := memory.Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return r, err
	}
	r.MemTotal, r.MemFree = int64(m.total), int64(m.free)
	var s struct {
		line, flag, percent, saver byte
		left, full                 uint32
	}
	if ok, _, _ := power.Call(uintptr(unsafe.Pointer(&s))); ok != 0 {
		r.Saver = s.saver == 1
	}
	if up, _, _ := tick.Call(); up != 0 {
		r.Up = time.Duration(up) * time.Millisecond
	}
	if p, err := windows.UTF16PtrFromString(drive); err == nil {
		var free, total, all uint64
		if windows.GetDiskFreeSpaceEx(p, &free, &total, &all) == nil {
			r.SpaceTotal, r.SpaceFree = int64(total), int64(free)
		}
	}
	r.DiskIdle, r.DiskClock = disk(drive)
	return r, r.tasks()
}

// disk gives the time the disk has rested, and its clock. Both are zero where the disk does not count.
func disk(drive string) (idle, clock time.Duration) {
	for _, name := range []string{`\\.\` + filepath.VolumeName(drive), `\\.\PhysicalDrive0`} {
		p, err := windows.UTF16PtrFromString(name)
		if err != nil {
			continue
		}
		// Asked without any access: that is enough for the counters.
		h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue
		}
		var d struct {
			read, written, readTime, writeTime, idle int64
			reads, writes, queue, split              uint32
			clock                                    int64
			number                                   uint32
			manager                                  [8]uint16
		}
		const diskPerformance = 0x70020
		var n uint32
		err = windows.DeviceIoControl(h, diskPerformance, nil, 0, (*byte)(unsafe.Pointer(&d)), uint32(unsafe.Sizeof(d)), &n, nil)
		windows.CloseHandle(h)
		if err == nil && d.clock > 0 {
			return span(d.idle), span(d.clock)
		}
	}
	return 0, 0
}

func (r *Reading) tasks() error {
	size := uint32(1 << 20)
	for {
		// Whole eights, so that the numbers in it stand where they should.
		room := make([]int64, size/8)
		var need uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&room[0]), size, &need)
		if err == windows.STATUS_INFO_LENGTH_MISMATCH && size < 256<<20 {
			size = max(2*size, (need+1<<16)&^7)
			continue
		}
		if err != nil {
			return err
		}
		at := unsafe.Pointer(&room[0])
		for {
			p := (*windows.SYSTEM_PROCESS_INFORMATION)(at)
			// Number zero is the rest of the processor, not a program.
			if p.UniqueProcessID != 0 {
				r.Tasks = append(r.Tasks, Task{ID: int64(p.UniqueProcessID), Began: p.CreateTime, Name: p.ImageName.String(), CPU: span(p.UserTime + p.KernelTime), Memory: p.WorkingSetPrivateSize, IO: p.ReadTransferCount + p.WriteTransferCount})
			}
			if p.NextEntryOffset == 0 {
				return nil
			}
			at = unsafe.Add(at, p.NextEntryOffset)
		}
	}
}
