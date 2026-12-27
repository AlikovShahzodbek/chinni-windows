package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Shrinking has to work for somebody who is not an administrator. The test puts its rights down for that.
func TestShrinkingNeedsNoAdministrator(t *testing.T) {
	dir := t.TempDir()
	disk, script := filepath.Join(dir, "a.vhdx"), filepath.Join(dir, "s.txt")
	os.WriteFile(script, []byte(`create vdisk file="`+disk+`" maximum=500 type=expandable`), 0o600)
	if out, err := exec.Command("diskpart", "/s", script).CombinedOutput(); err != nil || !isFile(disk) {
		t.Skipf("no diskpart: %s", out)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var mine, less windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &mine); err != nil {
		t.Fatal(err)
	}
	defer mine.Close()
	api := windows.NewLazySystemDLL("advapi32.dll")
	// 1: without the privileges. 4: as an ordinary user.
	if ok, _, err := api.NewProc("CreateRestrictedToken").Call(uintptr(mine), 1|4, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&less))); ok == 0 {
		t.Fatal(err)
	}
	defer less.Close()
	if ok, _, err := api.NewProc("ImpersonateLoggedOnUser").Call(uintptr(less)); ok == 0 {
		t.Fatal(err)
	}
	defer windows.RevertToSelf()
	if f, err := os.OpenFile(`\\.\PhysicalDrive0`, os.O_RDWR, 0); err == nil {
		f.Close()
		t.Fatal("still an administrator")
	}
	if err := compact(disk, func(float64) {}); err != nil {
		t.Fatal(err)
	}
}
