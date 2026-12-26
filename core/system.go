package core

import (
	"path/filepath"
)

// Hint is something big that only Windows itself or its own program should clear. This app shows it and opens the right window.
type Hint struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note"`
	Size int64  `json:"size"`
	// Action is one of the few windows the app knows how to open.
	Action string `json:"action"`
	Label  string `json:"label"`
	// Run is a tool of Windows that the app starts, with the consent Windows asks for, and waits for.
	Run string `json:"run,omitempty"`
	// Command is for the person to copy; the app never runs it.
	Command string `json:"command,omitempty"`
}

const (
	inSettings = "Sozlamalarda oçiş"
	inCleanup  = "Windows tozalagiçini oçiş"
)

// Hints looks for them. bin is the size of the Recycle Bin.
func Hints(w Workspace, bin int64) []Hint {
	out := []Hint{}
	size := func(p string) int64 { m, _ := MeasureTree(p); return m.Size }
	add := func(h Hint, least int64) {
		if h.Size >= least {
			out = append(out, h)
		}
	}
	d := func(n ...string) string { return filepath.Join(append([]string{w.Drive}, n...)...) }
	add(Hint{ID: "bin", Name: "Windows Savati", Note: "Oldin öçirgan fayllaringiz şu yerda joy egallab turibdi", Size: bin, Action: "bin", Label: "Savatni oçiş"}, smallest)
	add(Hint{ID: "old", Name: "Eski Windows (Windows.old)", Note: "Yangilanişdan oldingi Windows. Röyxatda “Previous Windows installation(s)” (“Предыдущие установки Windows”) ni belgilang. Öçirilsa, eskisiga qaytib bölmaydi", Size: size(d("Windows.old")), Action: "cleanup", Label: inCleanup}, smallest)
	add(Hint{ID: "update", Name: "Windows yangilaniş fayllari", Note: "Röyxatda “Windows Update Cleanup” (“Очистка обновлений Windows”) va “Delivery Optimization Files” (“Файлы оптимизации доставки”) ni belgilang",
		Size: size(d("Windows", "SoftwareDistribution", "Download")) + size(d("$WINDOWS.~BT")) + size(d("$Windows.~WS")), Action: "cleanup", Label: inCleanup}, 200_000_000)
	// Its size cannot be told: most of WinSxS is the same files as the rest of Windows, under a second name.
	if Exists(d("Windows", "WinSxS")) {
		add(Hint{ID: "parts", Name: "Windows qismlarining eski versiyalari (WinSxS)", Note: "Yangilanişlardan keyin qolgan eski qismlarni Windowsning öz vositasi (DISM) öçiradi. Qança joy böşaşi oldindan maʼlum emas", Run: "parts", Label: "Tozalatiş…"}, 0)
	}
	if e, err := Stat(d("hiberfil.sys")); err == nil {
		add(Hint{ID: "sleep", Name: "Gibernatsiya fayli (hiberfil.sys)", Note: "Öçirilsa, gibernatsiya va tez yoqiliş işlamaydi. Terminalni administrator sifatida oçib, şu buyruqni bering:",
			Size: e.Size, Command: "powercfg /h off"}, 1_000_000_000)
	}
	var disks int64
	docker := size(filepath.Join(w.Local, "Docker", "wsl"))
	packages := filepath.Join(w.Local, "Packages")
	list, _ := List(packages)
	for _, e := range list {
		if v, err := Stat(filepath.Join(packages, e.Name, "LocalState", "ext4.vhdx")); err == nil {
			disks += v.Size
		}
	}
	wsl := filepath.Join(w.Local, "wsl")
	list, _ = List(wsl)
	for _, e := range list {
		if v, err := Stat(filepath.Join(wsl, e.Name, "ext4.vhdx")); err == nil {
			disks += v.Size
		}
	}
	add(Hint{ID: "docker", Name: "Docker diski", Note: "Işlatilmayotgan obraz va keşni Dockerning özi tozalaydi. Volume ichidagi maʼlumotga tegmaydi:", Size: docker, Command: "docker system prune"}, 1_000_000_000)
	add(Hint{ID: "wsl", Name: "WSL (Linux) diski", Note: "Içida Linuxdagi fayllaringiz bor. Keraksizini Linux içidan öçiring", Size: disks}, 1_000_000_000)
	add(Hint{ID: "apps", Name: "Microsoft Store ilovalari", Note: "“Dasturlar” bölimida körinmaydi. Işlatmaydiganlarini Windows sozlamalaridan öçiring", Action: "apps", Label: inSettings}, 0)
	return out
}
