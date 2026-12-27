package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"chinni/core"
	"chinni/slow"
	"chinni/til"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The icon beside the clock. A press opens a small panel that says why the computer is slow. It is drawn with
// what Windows itself has: a browser window would be one more load on a computer that is slow already.

const (
	panelClass = "ChinniPanel"
	trayValue  = "Chinni panel"

	wmDestroy, wmActivate, wmPaint, wmClose = 0x02, 0x06, 0x0F, 0x10
	wmErase, wmKey, wmCommand, wmTimer      = 0x14, 0x100, 0x111, 0x113
	wmMouse, wmUp, wmRightUp, wmLeave       = 0x200, 0x202, 0x205, 0x2A3
	wmTray                                  = 0x8001

	slowLook, quickLook = 20_000, 2_000
	panelWide           = 344
)

var (
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi = windows.NewLazySystemDLL("dwmapi.dll")
	called = map[string]*windows.LazyProc{}
)

// ui calls a function of Windows by its name. Only the thread of the panel does.
func ui(dll *windows.LazyDLL, name string, args ...uintptr) uintptr {
	p := called[name]
	if p == nil {
		p = dll.NewProc(name)
		called[name] = p
	}
	if p.Find() != nil {
		return 0
	}
	r, _, _ := p.Call(args...)
	return r
}

type rect struct{ left, top, right, bottom int32 }

func (r rect) has(x, y int32) bool { return x >= r.left && x < r.right && y >= r.top && y < r.bottom }

type panel struct {
	w       core.Workspace
	h       uintptr
	icon    iconData
	last    slow.Reading
	load    slow.Load
	verdict slow.Verdict
	ready   bool
	open    bool
	closed  time.Time
	dpi     int32
	hover   int
	tracked bool
	buttons [2]rect
	fonts   [4]uintptr
	fontDPI int32
	again   uint32
	keep    bool
	added   bool
}

func trayLine() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return `"` + exe + `" --tray`
}

func hasTray() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(trayValue)
	return err == nil && strings.EqualFold(v, trayLine())
}

func findPanel() uintptr {
	h, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(text(panelClass))), 0)
	return h
}

// setTray puts the icon beside the clock, now and at every start, or takes it away.
func setTray(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	// One that is closing, or that another copy of the program has put there, must be gone before the new one comes.
	if h := findPanel(); h != 0 {
		user32.NewProc("PostMessageW").Call(h, wmClose, 0, 0)
		within(2*time.Second, func() bool { return findPanel() == 0 })
	}
	if !on {
		if err := k.DeleteValue(trayValue); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := k.SetStringValue(trayValue, trayLine()); err != nil {
		return err
	}
	start(exe, "--tray", "--new")
	if within(6*time.Second, iconStands) {
		within(2*time.Second, promote)
	}
	return nil
}

func within(most time.Duration, done func() bool) bool {
	for end := time.Now().Add(most); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if done() {
			return true
		}
	}
	return done()
}

// keepTray brings the icon back when it was switched on but is not running.
func keepTray() {
	if exe, err := os.Executable(); err == nil && hasTray() && findPanel() == 0 {
		start(exe, "--tray")
	}
}

// renewTray lets the version that has just been put in take over the icon.
func renewTray() {
	h := findPanel()
	if h == 0 {
		return
	}
	user32.NewProc("PostMessageW").Call(h, wmClose, 0, 0)
	within(3*time.Second, func() bool { return findPanel() == 0 })
	keepTray()
}

// iconStands asks Windows itself whether it has the icon, beside the clock or under the arrow.
func iconStands() bool {
	h := findPanel()
	if h == 0 {
		return false
	}
	who := struct {
		size   uint32
		window uintptr
		id     uint32
		guid   windows.GUID
	}{window: h, id: 1}
	who.size = uint32(unsafe.Sizeof(who))
	var at rect
	r, _, _ := shell32.NewProc("Shell_NotifyIconGetRect").Call(uintptr(unsafe.Pointer(&who)), uintptr(unsafe.Pointer(&at)))
	return r == 0
}

// iconEntry is where Windows 11 remembers whether this program's icon stands beside the clock or under the arrow.
func iconEntry(access uint32) (registry.Key, bool) {
	const all = `Control Panel\NotifyIconSettings`
	exe, err := os.Executable()
	if err != nil {
		return 0, false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, all, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	for _, n := range names {
		e, err := registry.OpenKey(registry.CURRENT_USER, all+`\`+n, access)
		if err != nil {
			continue
		}
		v, _, err := e.GetStringValue("ExecutablePath")
		// The best known folders are written as {number}\rest.
		if _, rest, ok := strings.Cut(v, "}"); ok && strings.HasPrefix(v, "{") && len(rest) > 1 && len(exe) > len(rest) {
			v = exe[:len(exe)-len(rest)] + rest
		}
		if err == nil && strings.EqualFold(v, exe) {
			return e, true
		}
		e.Close()
	}
	return 0, false
}

// promote moves the icon out from under the arrow, where Windows 11 puts every new one. It is done only when the
// person switches the icon on: whoever hides it later keeps it hidden.
func promote() bool {
	e, ok := iconEntry(registry.QUERY_VALUE | registry.SET_VALUE)
	if !ok {
		return false
	}
	defer e.Close()
	return e.SetDWordValue("IsPromoted", 1) == nil
}

// trayAt: "shown" beside the clock, "hidden" under the arrow, "missing" when it is on but Windows has no such icon.
func trayAt() string {
	if !hasTray() {
		return ""
	}
	if !iconStands() {
		return "missing"
	}
	if e, ok := iconEntry(registry.QUERY_VALUE); ok {
		defer e.Close()
		if v, _, err := e.GetIntegerValue("IsPromoted"); err == nil && v == 1 {
			return "shown"
		}
	}
	return "hidden"
}

func dark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

// tray stays until it is told to go. It returns at once when there is one already. A new one says where it is.
func tray(w core.Workspace, fresh bool) {
	if findPanel() != 0 {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Sharp on every screen: each one has its own size of a point.
	if ui(user32, "SetProcessDpiAwarenessContext", ^uintptr(3)) == 0 {
		ui(user32, "SetProcessDPIAware")
	}
	p := &panel{w: w, dpi: 96, hover: -1}
	var self windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &self)
	class := windowClass{name: text(panelClass), instance: self, proc: windows.NewCallback(p.message)}
	class.size = uint32(unsafe.Sizeof(class))
	class.cursor = windows.Handle(ui(user32, "LoadCursorW", 0, 32512))
	class.style = 0x20000 // a shadow
	ui(user32, "RegisterClassExW", uintptr(unsafe.Pointer(&class)))
	p.again = uint32(ui(user32, "RegisterWindowMessageW", uintptr(unsafe.Pointer(text("TaskbarCreated")))))
	const popup, topmost, tool = 0x80000000, 8, 0x80
	p.h = ui(user32, "CreateWindowExW", topmost|tool, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(text("Çinni"))), popup, 0, 0, 10, 10, 0, 0, uintptr(self), 0)
	if p.h == 0 {
		return
	}
	round := uint32(2)
	ui(dwmapi, "DwmSetWindowAttribute", p.h, 33, uintptr(unsafe.Pointer(&round)), 4)
	p.icon = iconData{window: windows.HWND(p.h), id: 1, flags: 1 | 2 | 4, message: wmTray}
	p.icon.size = uint32(unsafe.Sizeof(p.icon))
	p.icon.icon = windows.Handle(ui(user32, "LoadImageW", uintptr(self), uintptr(unsafe.Pointer(text("APP"))), 1, ui(user32, "GetSystemMetrics", 49), ui(user32, "GetSystemMetrics", 50), 0))
	if p.icon.icon == 0 {
		// Without a picture the icon would stand there unseen.
		p.icon.icon = windows.Handle(ui(user32, "LoadIconW", 0, 32512))
	}
	p.put(0)
	if fresh && p.added {
		d := p.icon
		d.flags, d.infoFlags = d.flags|16, 1|0x10
		fill := func(to []uint16, s string) { u, _ := windows.UTF16FromString(s); copy(to[:len(to)-1], u) }
		fill(d.title[:], til.Say("Belgi yoqildi"))
		fill(d.info[:], til.Say("Soat yonida körinmasa, u yerdagi ^ belgisini bosing. Bosganda kompyuter nega sekinligini aytadi."))
		shell32.NewProc("Shell_NotifyIconW").Call(1, uintptr(unsafe.Pointer(&d)))
	}
	p.last, _ = slow.Look(w.Drive)
	ui(user32, "SetTimer", p.h, 1, 1500, 0)
	if os.Getenv("CHINNI_TRIAL") != "" {
		// For a test without a hand on the mouse: open by itself, write down what was seen, and go.
		p.keep = true
		ui(user32, "SetTimer", p.h, 2, 9000, 0)
		p.show()
	}
	var m [8]uint64
	for int32(ui(user32, "GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		ui(user32, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}

// put adds the icon (0), changes its words (1) or takes it away (2).
func (p *panel) put(what uintptr) {
	tip := til.Say("Çinni: {0}", p.verdict.Title)
	if !p.ready {
		tip = til.Say("Çinni: kompyuter nega sekin?")
	}
	p.icon.tip = [128]uint16{}
	u, _ := windows.UTF16FromString(tip)
	copy(p.icon.tip[:len(p.icon.tip)-1], u)
	ok, _, _ := shell32.NewProc("Shell_NotifyIconW").Call(what, uintptr(unsafe.Pointer(&p.icon)))
	if ok == 0 && what == 1 {
		p.put(0)
		return
	}
	p.added = ok != 0 && what != 2
}

func (p *panel) look() {
	// Right after signing in the bar may not be there yet.
	if !p.added {
		p.put(0)
	}
	now, err := slow.Look(p.w.Drive)
	if err != nil {
		return
	}
	// Two looks right after each other tell nothing.
	if now.At.Sub(p.last.At) < 300*time.Millisecond {
		return
	}
	was := p.verdict.Title
	// It may have been changed in the window meanwhile.
	til.Set(core.Remember(p.w).Language)
	p.load = slow.Between(p.last, now)
	p.verdict, p.last, p.ready = slow.Why(p.load), now, true
	if was != p.verdict.Title {
		p.put(1)
	}
	if p.keep {
		data, _ := json.Marshal(map[string]any{"load": p.load, "verdict": p.verdict})
		_ = os.WriteFile(filepath.Join(p.w.Own(), "sekin.json"), data, 0o600)
	}
	if p.open {
		p.place()
		ui(user32, "InvalidateRect", p.h, 0, 0)
	}
}

func (p *panel) show() {
	p.open = true
	p.look()
	p.place()
	ui(user32, "ShowWindow", p.h, 5)
	ui(user32, "SetForegroundWindow", p.h)
	ui(user32, "SetTimer", p.h, 1, quickLook, 0)
}

func (p *panel) hide() {
	if !p.open || p.keep {
		return
	}
	p.open, p.closed, p.hover = false, time.Now(), -1
	ui(user32, "ShowWindow", p.h, 0)
	ui(user32, "SetTimer", p.h, 1, slowLook, 0)
}

// place sets the panel above the clock, as high as its words need.
func (p *panel) place() {
	if d := int32(ui(user32, "GetDpiForWindow", p.h)); d > 0 {
		p.dpi = d
	}
	screen := ui(user32, "GetDC", p.h)
	high := p.draw(screen, false)
	ui(user32, "ReleaseDC", p.h, screen)
	var free rect
	ui(user32, "SystemParametersInfoW", 48, 0, uintptr(unsafe.Pointer(&free)), 0)
	wide, gap := p.px(panelWide), p.px(12)
	// Its top stays, or lies as high as needed, while its foot stands on the bar.
	ui(user32, "SetWindowPos", p.h, ^uintptr(0), uintptr(free.right-wide-gap), uintptr(free.bottom-high-gap), uintptr(wide), uintptr(high), 0x10)
}

func (p *panel) px(n int32) int32 { return n * p.dpi / 96 }

func (p *panel) press(button int) {
	switch button {
	case 0:
		if exe, err := os.Executable(); err == nil {
			start(exe)
		}
	case 1:
		_ = shellOpen("taskmgr.exe", "")
	}
	p.hide()
}

func (p *panel) menu() {
	m := ui(user32, "CreatePopupMenu")
	for i, s := range []string{"Kompyuter nega sekin?", "Çinnini oçiş", "Belgini yopiş"} {
		ui(user32, "AppendMenuW", m, 0, uintptr(i+1), uintptr(unsafe.Pointer(text(til.Say(s)))))
	}
	var at struct{ x, y int32 }
	ui(user32, "GetCursorPos", uintptr(unsafe.Pointer(&at)))
	ui(user32, "SetForegroundWindow", p.h)
	got := ui(user32, "TrackPopupMenu", m, 0x100|0x80|0x20, uintptr(at.x), uintptr(at.y), 0, p.h, 0)
	ui(user32, "DestroyMenu", m)
	switch got {
	case 1:
		p.show()
	case 2:
		p.press(0)
	case 3:
		ui(user32, "PostMessageW", p.h, wmClose, 0, 0)
	}
}

func (p *panel) message(h uintptr, m uint32, wp, lp uintptr) uintptr {
	if p.again != 0 && m == p.again {
		p.put(0)
		return 0
	}
	at := func() int {
		x, y := int32(int16(lp)), int32(int16(lp>>16))
		for i, b := range p.buttons {
			if b.has(x, y) {
				return i
			}
		}
		return -1
	}
	switch m {
	case wmTray:
		switch uint32(lp) {
		case wmUp:
			// The press itself has just closed it.
			if !p.open && time.Since(p.closed) > 400*time.Millisecond {
				p.show()
			}
		case wmRightUp:
			p.menu()
		}
		return 0
	case wmTimer:
		if wp == 2 {
			ui(user32, "DestroyWindow", h)
			return 0
		}
		p.look()
		if !p.open {
			ui(user32, "SetTimer", h, 1, slowLook, 0)
		}
		return 0
	case wmActivate:
		if wp&0xFFFF == 0 {
			p.hide()
		}
		return 0
	case wmKey:
		if wp == 27 {
			p.hide()
		}
		return 0
	case wmMouse:
		if now := at(); now != p.hover {
			p.hover = now
			ui(user32, "InvalidateRect", h, 0, 0)
		}
		if !p.tracked {
			t := struct {
				size, flags uint32
				h           uintptr
				time        uint32
			}{flags: 2, h: h}
			t.size = uint32(unsafe.Sizeof(t))
			p.tracked = ui(user32, "TrackMouseEvent", uintptr(unsafe.Pointer(&t))) != 0
		}
		return 0
	case wmLeave:
		p.hover, p.tracked = -1, false
		ui(user32, "InvalidateRect", h, 0, 0)
		return 0
	case wmUp:
		if i := at(); i >= 0 {
			p.press(i)
		}
		return 0
	case wmErase:
		return 1
	case wmPaint:
		var s struct {
			dc              uintptr
			erase           int32
			at              rect
			restore, update int32
			rest            [32]byte
		}
		dc := ui(user32, "BeginPaint", h, uintptr(unsafe.Pointer(&s)))
		var r rect
		ui(user32, "GetClientRect", h, uintptr(unsafe.Pointer(&r)))
		// Drawn aside first, so that it does not flicker.
		side := ui(gdi32, "CreateCompatibleDC", dc)
		picture := ui(gdi32, "CreateCompatibleBitmap", dc, uintptr(r.right), uintptr(r.bottom))
		old := ui(gdi32, "SelectObject", side, picture)
		p.draw(side, true)
		ui(gdi32, "BitBlt", dc, 0, 0, uintptr(r.right), uintptr(r.bottom), side, 0, 0, 0xCC0020)
		ui(gdi32, "SelectObject", side, old)
		ui(gdi32, "DeleteObject", picture)
		ui(gdi32, "DeleteDC", side)
		ui(user32, "EndPaint", h, uintptr(unsafe.Pointer(&s)))
		return 0
	case wmClose:
		ui(user32, "DestroyWindow", h)
		return 0
	case wmDestroy:
		p.put(2)
		ui(user32, "PostQuitMessage", 0)
		return 0
	}
	return ui(user32, "DefWindowProcW", h, uintptr(m), wp, lp)
}

type look struct {
	sheet, ink, soft, line, mark, warn, track, glaze, glazeOn, hover uint32
	// onGlaze is the writing on the first button.
	onGlaze uint32
}

func rgb(n uint32) uint32 { return n>>16 | n&0xFF00 | n&0xFF<<16 }

var lightLook = look{0xF7F9FC, 0x1B1B1B, 0x4F5663, 0xE1E5EC, 0x0067C0, 0xB3380A, 0xD5DBE5, 0x0067C0, 0x1A76C6, 0xE9EDF3, 0xFFFFFF}
var darkLook = look{0x273046, 0xFFFFFF, 0xC5CAD6, 0x37415A, 0x4CC2FF, 0xFFA07A, 0x3C4761, 0x4CC2FF, 0x47B1E8, 0x343E57, 0x00233A}

// draw paints the panel, or only measures it, and tells how high it is.
func (p *panel) draw(dc uintptr, paint bool) int32 {
	c := lightLook
	if dark() {
		c = darkLook
	}
	if p.fontDPI != p.dpi {
		for i, f := range [4]struct{ size, weight int32 }{{18, 600}, {13, 400}, {13, 600}, {12, 400}} {
			if p.fonts[i] != 0 {
				ui(gdi32, "DeleteObject", p.fonts[i])
			}
			p.fonts[i] = ui(gdi32, "CreateFontW", uintptr(-p.px(f.size)), 0, 0, 0, uintptr(f.weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(text("Segoe UI"))))
		}
		p.fontDPI = p.dpi
	}
	fill := func(r rect, color uint32) {
		if !paint {
			return
		}
		b := ui(gdi32, "CreateSolidBrush", uintptr(rgb(color)))
		ui(user32, "FillRect", dc, uintptr(unsafe.Pointer(&r)), b)
		ui(gdi32, "DeleteObject", b)
	}
	pill := func(r rect, color uint32, round int32) {
		if !paint {
			return
		}
		b := ui(gdi32, "CreateSolidBrush", uintptr(rgb(color)))
		old, pen := ui(gdi32, "SelectObject", dc, b), ui(gdi32, "SelectObject", dc, ui(gdi32, "GetStockObject", 8))
		ui(gdi32, "RoundRect", dc, uintptr(r.left), uintptr(r.top), uintptr(r.right+1), uintptr(r.bottom+1), uintptr(round), uintptr(round))
		ui(gdi32, "SelectObject", dc, old)
		ui(gdi32, "SelectObject", dc, pen)
		ui(gdi32, "DeleteObject", b)
	}
	ui(gdi32, "SetBkMode", dc, 1)
	const wrap, single, right, middle, center, dots, measure, plain = 0x10, 0x20, 2, 4, 1, 0x8000, 0x400, 0x800
	write := func(s string, r rect, font int, color uint32, how uintptr) int32 {
		old := ui(gdi32, "SelectObject", dc, p.fonts[font])
		defer ui(gdi32, "SelectObject", dc, old)
		u, _ := windows.UTF16FromString(s)
		size := r
		high := int32(ui(user32, "DrawTextW", dc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(&size)), how|plain|measure))
		if paint {
			ui(gdi32, "SetTextColor", dc, uintptr(rgb(color)))
			ui(user32, "DrawTextW", dc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(&r)), how|plain)
		}
		return high
	}
	wide, pad := p.px(panelWide), p.px(20)
	in := func(top, high int32) rect { return rect{pad, top, wide - pad, top + high} }
	fill(rect{0, 0, wide, p.px(2000)}, c.sheet)
	y := p.px(18)
	title, about := p.verdict.Title, p.verdict.Text
	if !p.ready {
		title, about = til.Say("Qaralmoqda"), til.Say("Bir soniya.")
	}
	y += write(title, in(y, p.px(200)), 0, c.ink, wrap) + p.px(4)
	y += write(about, in(y, p.px(200)), 1, c.soft, wrap) + p.px(14)
	meter := func(name, value string, share float64, short bool) {
		write(name, in(y, p.px(18)), 1, c.ink, single)
		write(value, in(y, p.px(18)), 1, c.soft, single|right)
		y += p.px(21)
		bar := in(y, p.px(5))
		pill(bar, c.track, p.px(5))
		if share > 0 {
			color := c.mark
			if short {
				color = c.warn
			}
			bar.right = bar.left + max(p.px(5), int32(float64(bar.right-bar.left)*min(1, share)))
			pill(bar, color, p.px(5))
		}
		y += p.px(15)
	}
	l := p.load
	meter(til.Say("Protsessor"), slow.Percent(l.CPU), l.CPU, l.CPU > .85)
	meter(til.Say("Xotira"), til.Say("{0} böş", slow.Size(l.MemFree)), l.Memory, p.verdict.Cause == "memory")
	meter(til.Say("Disk yuklamasi"), slow.Percent(l.Disk), l.Disk, l.Disk > .9)
	if l.SpaceTotal > 0 {
		meter(til.Say("{0} diskida joy", filepath.VolumeName(p.w.Drive)), til.Say("{0} böş", slow.Size(l.SpaceFree)), 1-float64(l.SpaceFree)/float64(l.SpaceTotal), p.verdict.Cause == "space")
	}
	if len(p.verdict.Top) > 0 {
		y += p.px(2)
		fill(rect{pad, y, wide - pad, y + max(1, p.px(1))}, c.line)
		y += p.px(12)
		for _, t := range p.verdict.Top {
			value := slow.Size(t.Memory)
			switch p.verdict.Cause {
			case "cpu", "saver":
				value = slow.Percent(t.CPU)
			case "disk":
				value = til.Say("{0}/s", slow.Size(t.IO))
			}
			if p.verdict.Cause == "fine" && p.verdict.Top[0].CPU > .3 {
				value = slow.Percent(t.CPU)
			}
			row := in(y, p.px(18))
			row.right -= p.px(80)
			write(slow.Called(t.Name), row, 1, c.ink, single|dots)
			write(value, in(y, p.px(18)), 1, c.soft, single|right)
			y += p.px(24)
		}
	}
	y += p.px(8)
	half := (wide - 2*pad - p.px(10)) / 2
	for i, name := range []string{"Çinnini oçiş", "Dispetçer"} {
		left := pad + int32(i)*(half+p.px(10))
		b := rect{left, y, left + half, y + p.px(36)}
		p.buttons[i] = b
		back, ink := c.glaze, c.onGlaze
		if i == 1 {
			back, ink = c.hover, c.ink
		}
		if p.hover == i {
			back = c.glazeOn
			if i == 1 {
				back = c.track
			}
		}
		pill(b, back, p.px(10))
		write(til.Say(name), b, 2, ink, single|center|middle)
	}
	return y + p.px(36) + p.px(18)
}
