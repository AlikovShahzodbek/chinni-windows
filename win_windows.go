package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"chinni/core"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
)

func text(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

func tell(message string) {
	_, _ = windows.MessageBox(0, text(message), text("Çinni"), windows.MB_OK|windows.MB_ICONINFORMATION)
}

func start(program string, args ...string) { _ = exec.Command(program, args...).Start() }

// browser finds one that can show a page as a window of its own. Edge comes with Windows.
func browser() string {
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
			k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			v, _, err := k.GetStringValue("")
			k.Close()
			v = strings.Trim(v, `"`)
			if _, e := os.Stat(v); err == nil && filepath.IsAbs(v) && e == nil {
				return v
			}
		}
	}
	return ""
}

func openWindow(w core.Workspace, url string) error {
	if b := browser(); b != "" {
		return exec.Command(b, "--app="+url, "--user-data-dir="+filepath.Join(w.Own(), "Oyna"), "--window-size=1180,800",
			"--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync", "--disable-background-mode", "--disk-cache-size=1048576").Start()
	}
	return shellOpen(url, "")
}

func shellOpen(what, args string) error {
	var a *uint16
	if args != "" {
		a = text(args)
	}
	return windows.ShellExecute(0, text("open"), text(what), a, nil, windows.SW_SHOWNORMAL)
}

func openTool(what string) error {
	switch what {
	case "bin":
		return shellOpen("explorer.exe", "shell:RecycleBinFolder")
	case "cleanup":
		if dir, err := windows.GetSystemDirectory(); err == nil {
			// As administrator it lists the system's own files too. The person ticks and confirms there.
			err = windows.ShellExecute(0, text("runas"), text(filepath.Join(dir, "cleanmgr.exe")), text("/d "+strings.TrimSuffix(os.Getenv("SystemDrive"), `\`)), nil, windows.SW_SHOWNORMAL)
			if err == nil || errors.Is(err, windows.ERROR_CANCELLED) {
				return nil
			}
		}
		return shellOpen("ms-settings:storagesense", "")
	case "storage":
		return shellOpen("ms-settings:storagesense", "")
	case "taskbar":
		return shellOpen("ms-settings:taskbar", "")
	case "apps":
		return shellOpen("ms-settings:appsfeatures", "")
	case "startup":
		return shellOpen("ms-settings:startupapps", "")
	}
	return errors.New(what)
}

// reveal opens Explorer with the file marked in it.
func reveal(path string) error {
	c := exec.Command("explorer.exe")
	// Explorer reads its line in its own way, and a file name cannot hold a quote.
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	return c.Start()
}

const runKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`

func watchLine() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return `"` + exe + `" --watch`
}

func isWatching() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Chinni")
	return err == nil && strings.EqualFold(v, watchLine())
}

func setWatch(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("Chinni"); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	if watchLine() == "" {
		return errors.New("exe")
	}
	return k.SetStringValue("Chinni", watchLine())
}

func binSize(drive string) int64 {
	info := struct {
		size  uint32
		bytes int64
		count int64
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	r, _, _ := shell32.NewProc("SHQueryRecycleBinW").Call(uintptr(unsafe.Pointer(text(drive))), uintptr(unsafe.Pointer(&info)))
	if r != 0 {
		return 0
	}
	return info.bytes
}

// iconData is NOTIFYICONDATAW.
type iconData struct {
	size             uint32
	window           windows.HWND
	id, flags        uint32
	message          uint32
	icon             windows.Handle
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	timeout          uint32
	title            [64]uint16
	infoFlags        uint32
	guid             windows.GUID
	balloonIcon      windows.Handle
}

type windowClass struct {
	size, style        uint32
	proc               uintptr
	extra, windowExtra int32
	instance           windows.Handle
	icon, cursor, back windows.Handle
	menu, name         *uint16
	small              windows.Handle
}

// notify shows a message in the corner and waits. It tells whether it was pressed, and how far it came:
// 0 Windows showed it, 2 Windows took it but kept it quiet, 3 no window, 4 Windows refused it.
func notify(title, message string) (bool, int) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const (
		callback             = 0x8001
		pressed, left, clock = 0x0405, 0x0404, 0x0113
		shown                = 0x0402
		mouseUp              = 0x0202
	)
	yes, state := false, 2
	quit := user32.NewProc("PostQuitMessage")
	other := user32.NewProc("DefWindowProcW")
	class := windowClass{name: text("ChinniXabar"), proc: windows.NewCallback(func(h windows.HWND, m uint32, wp, lp uintptr) uintptr {
		switch {
		case m == callback && uint32(lp) == shown:
			state = 0
			return 0
		case m == callback && (uint32(lp) == pressed || uint32(lp) == mouseUp):
			yes = true
			quit.Call(0)
			return 0
		case m == callback && uint32(lp) == left, m == clock:
			quit.Call(0)
			return 0
		}
		r, _, _ := other.Call(uintptr(h), uintptr(m), wp, lp)
		return r
	})}
	class.size = uint32(unsafe.Sizeof(class))
	var self windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &self)
	class.instance = self
	user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
	h, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(class.name)), 0, 0, 0, 0, 0, 0, 0, uintptr(self), 0)
	if h == 0 {
		return false, 3
	}
	d := iconData{window: windows.HWND(h), id: 1, flags: 1 | 2 | 4 | 16, message: callback, infoFlags: 4 | 0x20}
	d.size = uint32(unsafe.Sizeof(d))
	// The icon of the program, by its name in winres.json.
	img, _, _ := user32.NewProc("LoadImageW").Call(uintptr(self), uintptr(unsafe.Pointer(text("APP"))), 1, 0, 0, 0x40)
	d.icon, d.balloonIcon = windows.Handle(img), windows.Handle(img)
	if img == 0 {
		d.infoFlags = 1
	}
	fill := func(to []uint16, s string) { u, _ := windows.UTF16FromString(s); copy(to[:len(to)-1], u) }
	fill(d.tip[:], "Çinni")
	fill(d.title[:], title)
	fill(d.info[:], message)
	set := shell32.NewProc("Shell_NotifyIconW")
	if ok, _, _ := set.Call(0, uintptr(unsafe.Pointer(&d))); ok == 0 {
		// Windows refuses the whole message over a picture of the wrong size.
		d.infoFlags = 1
		if ok, _, _ := set.Call(0, uintptr(unsafe.Pointer(&d))); ok == 0 {
			return false, 4
		}
	}
	defer set.Call(2, uintptr(unsafe.Pointer(&d)))
	wait := 2 * time.Minute
	if os.Getenv("CHINNI_TRIAL") != "" {
		wait = 5 * time.Second
	}
	user32.NewProc("SetTimer").Call(h, 1, uintptr(wait.Milliseconds()), 0)
	get, send := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	var m [8]uint64
	for {
		r, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return yes, state
		}
		send.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// executeInfo is SHELLEXECUTEINFOW.
type executeInfo struct {
	size, mask            uint32
	window                windows.HWND
	verb, file, args, dir *uint16
	show                  int32
	instance              windows.Handle
	list                  uintptr
	class                 *uint16
	classKey              windows.Handle
	hotKey                uint32
	icon, process         windows.Handle
}

var errRefused = errors.New("Administrator ruxsati berilmadi")

// execute starts a program and gives its process, zero when Windows does not hand one over.
func execute(verb, file, args string, show int32) (windows.Handle, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	i := executeInfo{mask: 0x40 | 0x100, verb: text(verb), file: text(file), args: text(args), dir: text(filepath.Dir(file)), show: show}
	i.size = uint32(unsafe.Sizeof(i))
	if ok, _, err := shell32.NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&i))); ok == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return 0, errRefused
		}
		return 0, errors.New("Işga tuşmadi")
	}
	return i.process, nil
}

// runUninstaller starts the uninstaller of a program with its own window and questions, and waits until gone says so or the person has had enough.
// Many copy themselves aside and end at once, so the end of the process alone tells nothing.
func runUninstaller(file, args string, gone, stopped func() bool) error {
	if file == "msiexec.exe" {
		dir, err := windows.GetSystemDirectory()
		if err != nil {
			return err
		}
		file = filepath.Join(dir, file)
	}
	p, err := execute("open", file, args, windows.SW_SHOWNORMAL)
	if err != nil {
		return err
	}
	if p != 0 {
		defer windows.CloseHandle(p)
	}
	var ended time.Time
	for !stopped() {
		if gone() {
			// It may still be deleting its files.
			if p != 0 {
				_, _ = windows.WaitForSingleObject(p, 20_000)
			}
			time.Sleep(2 * time.Second)
			return nil
		}
		if ended.IsZero() {
			if p == 0 {
				ended = time.Now()
			} else if r, err := windows.WaitForSingleObject(p, 0); err != nil || r == windows.WAIT_OBJECT_0 {
				ended = time.Now()
			}
		} else {
			var code uint32
			failed := p != 0 && windows.GetExitCodeProcess(p, &code) == nil && code != 0
			if (failed && time.Since(ended) > 3*time.Second) || time.Since(ended) > 10*time.Minute {
				return nil
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}

// elevatedReg runs reg.exe of Windows as administrator, once the person has agreed.
func elevatedReg(args string) error {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	p, err := execute("runas", filepath.Join(dir, "reg.exe"), args, windows.SW_HIDE)
	if err != nil {
		return err
	}
	if p != 0 {
		defer windows.CloseHandle(p)
		_, _ = windows.WaitForSingleObject(p, 20_000)
	}
	return nil
}

// runTool starts one of the tools of Windows itself as administrator and waits for its end.
// The app never becomes administrator: Windows asks about its own signed program.
func runTool(what string) error {
	if what != "parts" {
		return errors.New(what)
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	// Without /ResetBase, which would make every installed update permanent.
	process, err := execute("runas", filepath.Join(dir, "Dism.exe"), "/Online /Cleanup-Image /StartComponentCleanup /NoRestart", windows.SW_HIDE)
	if err != nil {
		return err
	}
	if process == 0 {
		return errors.New("Windows vositasi oçilmadi")
	}
	defer windows.CloseHandle(process)
	if _, err := windows.WaitForSingleObject(process, windows.INFINITE); err != nil {
		return err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(process, &code); err != nil {
		return err
	}
	// 3010: done, the rest at the next start.
	if code != 0 && code != 3010 {
		return errors.New("Windows vositasi xato bilan tugadi (" + strconv.FormatUint(uint64(code), 10) + ")")
	}
	return nil
}

func onBattery() bool {
	var s struct {
		line, flag, percent, saver byte
		left, full                 uint32
	}
	r, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus").Call(uintptr(unsafe.Pointer(&s)))
	return r != 0 && s.line == 0
}

// calm puts this program behind all others for the processor and the disk.
func calm(on bool) {
	mode := uint32(windows.PROCESS_MODE_BACKGROUND_BEGIN)
	if !on {
		mode = windows.PROCESS_MODE_BACKGROUND_END
	}
	_ = windows.SetPriorityClass(windows.CurrentProcess(), mode)
}
