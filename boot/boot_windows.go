package boot

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	current  = `SOFTWARE\Microsoft\Windows\CurrentVersion\`
	approved = current + `Explorer\StartupApproved\`
	model    = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\`
)

func wide(u []uint16) string { return string(utf16.Decode(u)) }

// source is one of the lists Windows goes through at sign-in.
type source struct {
	id   string
	root registry.Key
	view uint32
	// run is the key with the lines, folder the folder with the shortcuts: one of the two.
	run, folder string
	marks       string
	admin       bool
}

func sources() []source {
	mine, _ := windows.KnownFolderPath(windows.FOLDERID_Startup, 0)
	all, _ := windows.KnownFolderPath(windows.FOLDERID_CommonStartup, 0)
	return []source{
		{id: "men", root: registry.CURRENT_USER, run: current + "Run", marks: approved + "Run"},
		{id: "pc", root: registry.LOCAL_MACHINE, view: registry.WOW64_64KEY, run: current + "Run", marks: approved + "Run", admin: true},
		{id: "pc32", root: registry.LOCAL_MACHINE, view: registry.WOW64_32KEY, run: current + "Run", marks: approved + "Run32", admin: true},
		{id: "papka", root: registry.CURRENT_USER, folder: mine, marks: approved + "StartupFolder"},
		{id: "pcpapka", root: registry.LOCAL_MACHINE, folder: all, marks: approved + "StartupFolder", admin: true},
	}
}

func isFile(path string) bool { i, err := os.Stat(path); return err == nil && !i.IsDir() }

// names gives what stands in the list, with the line or the file behind it.
func (s source) names() map[string]string {
	out := map[string]string{}
	if s.run == "" {
		if s.folder == "" {
			return out
		}
		list, _ := os.ReadDir(s.folder)
		for _, e := range list {
			if !e.IsDir() && !strings.EqualFold(e.Name(), "desktop.ini") {
				out[e.Name()] = filepath.Join(s.folder, e.Name())
			}
		}
		return out
	}
	k, err := registry.OpenKey(s.root, s.run, registry.QUERY_VALUE|s.view)
	if err != nil {
		return out
	}
	defer k.Close()
	values, _ := k.ReadValueNames(-1)
	for _, n := range values {
		v, kind, err := k.GetStringValue(n)
		if err != nil || n == "" || strings.TrimSpace(v) == "" {
			continue
		}
		if kind == registry.EXPAND_SZ {
			if e, err := registry.ExpandString(v); err == nil {
				v = e
			}
		}
		out[n] = v
	}
	return out
}

func (s source) mark(name string) []byte {
	// The marks of 32-bit programs are kept in the 64-bit half as well.
	k, err := registry.OpenKey(s.root, s.marks, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return nil
	}
	defer k.Close()
	b, _, err := k.GetBinaryValue(name)
	if err != nil {
		return nil
	}
	return b
}

// title is what a program calls itself in its own file.
func title(file string) string {
	size, err := windows.GetFileVersionInfoSize(file, nil)
	if err != nil || size == 0 {
		return ""
	}
	data := make([]byte, size)
	if windows.GetFileVersionInfo(file, 0, size, unsafe.Pointer(&data[0])) != nil {
		return ""
	}
	var codes *[2]uint16
	var n uint32
	if windows.VerQueryValue(unsafe.Pointer(&data[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&codes), &n) != nil || n < 4 {
		return ""
	}
	digits := func(v uint16) string { return hex.EncodeToString([]byte{byte(v >> 8), byte(v)}) }
	var p *uint16
	if windows.VerQueryValue(unsafe.Pointer(&data[0]), `\StringFileInfo\`+digits(codes[0])+digits(codes[1])+`\FileDescription`, unsafe.Pointer(&p), &n) != nil || n == 0 {
		return ""
	}
	return windows.UTF16PtrToString(p)
}

// List reads all of it. Nothing is changed. memory is what each open program takes, by file name in small letters;
// own tells which entries belong to this app and are switched elsewhere.
func List(memory map[string]int64, own func(name string) bool) []Starter {
	out := []Starter{}
	for _, s := range sources() {
		for name, line := range s.names() {
			if own(name) {
				continue
			}
			r := Starter{ID: s.id + ":" + name, On: marked(s.mark(name)), Admin: s.admin}
			key := name
			if s.folder != "" {
				key = strings.TrimSuffix(name, filepath.Ext(name))
				r.Path = line
				if strings.EqualFold(filepath.Ext(name), ".lnk") {
					data, _ := os.ReadFile(line)
					r.Path = shortcut(data)
				}
			} else {
				r.Path = program(line, isFile)
			}
			if !filepath.IsAbs(r.Path) {
				if p, err := windows.FullPath(r.Path); err == nil && isFile(p) {
					r.Path = p
				}
			}
			r.Dead = filepath.IsAbs(r.Path) && missing(r.Path)
			r.describe(title(r.Path), key)
			r.Memory = memory[strings.ToLower(filepath.Base(r.Path))]
			out = append(out, r)
		}
	}
	return arrange(append(out, packaged(own)...))
}

// missing only when Windows plainly says so: a disk that is not plugged in tells nothing.
func missing(path string) bool {
	_, err := os.Stat(path)
	return os.IsNotExist(err) && isFolder(filepath.VolumeName(path)+`\`)
}

func isFolder(path string) bool { i, err := os.Stat(path); return err == nil && i.IsDir() }

// packaged are the apps from the Store. Each keeps its own switch: 0 and 1 off, 2 on, 3 and 4 decided by an organization.
func packaged(own func(string) bool) []Starter {
	var out []Starter
	titles := packages()
	root := model + "SystemAppData"
	each(root, func(family string) {
		name, here := titles[strings.ToLower(family)]
		if !here {
			return
		}
		each(root+`\`+family, func(task string) {
			k, err := registry.OpenKey(registry.CURRENT_USER, root+`\`+family+`\`+task, registry.QUERY_VALUE)
			if err != nil {
				return
			}
			defer k.Close()
			v, _, err := k.GetIntegerValue("State")
			if err != nil || v > 4 || own(task) {
				return
			}
			r := Starter{ID: "store:" + family + `\` + task, On: v == 2 || v == 4, Fixed: v > 2}
			r.describe(name, family)
			out = append(out, r)
		})
	})
	return out
}

func each(path string, do func(string)) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return
	}
	names, _ := k.ReadSubKeyNames(-1)
	k.Close()
	for _, n := range names {
		do(n)
	}
}

// packages gives the apps of this person that are installed now: family name in small letters to what people call it.
func packages() map[string]string {
	out := map[string]string{}
	root := model + `Repository\Packages`
	each(root, func(full string) {
		// Name_version_processor_resource_publisher
		p := strings.Split(full, "_")
		if len(p) != 5 {
			return
		}
		family := strings.ToLower(p[0] + "_" + p[4])
		name := ""
		if k, err := registry.OpenKey(registry.CURRENT_USER, root+`\`+full, registry.QUERY_VALUE); err == nil {
			name, _, _ = k.GetStringValue("DisplayName")
			k.Close()
		}
		if strings.HasPrefix(name, "@") {
			name = indirect(name)
		}
		if name == "" {
			name = p[0][strings.Index(p[0], ".")+1:]
		}
		if out[family] == "" {
			out[family] = name
		}
	})
	return out
}

var loadIndirect = windows.NewLazySystemDLL("shlwapi.dll").NewProc("SHLoadIndirectString")

func indirect(s string) string {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 512)
	if r, _, _ := loadIndirect.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// Set switches one of the listed programs. elevated runs reg.exe of Windows with the given line after Windows has asked the person;
// it is needed only for what starts for everybody on the PC.
func Set(id string, on bool, elevated func(args string) error) error {
	kind, name, _ := strings.Cut(id, ":")
	if kind == "store" {
		return setPackaged(name, on)
	}
	for _, s := range sources() {
		if s.id != kind {
			continue
		}
		// Only what stands in the list now, never a name that merely came from the window.
		if _, ok := s.names()[name]; !ok {
			return ErrGone
		}
		m := mark(on, time.Now())
		if !s.admin {
			k, _, err := registry.CreateKey(s.root, s.marks, registry.SET_VALUE|registry.WOW64_64KEY)
			if err != nil {
				return ErrStayed
			}
			defer k.Close()
			if k.SetBinaryValue(name, m) != nil {
				return ErrStayed
			}
		} else {
			if strings.ContainsAny(name, "\"\r\n") || strings.HasSuffix(name, `\`) {
				return ErrName
			}
			if err := elevated(`add "HKLM\` + s.marks + `" /v "` + name + `" /t REG_BINARY /d ` + hex.EncodeToString(m) + ` /f /reg:64`); err != nil {
				return err
			}
		}
		if marked(s.mark(name)) != on {
			return ErrStayed
		}
		return nil
	}
	return ErrGone
}

func setPackaged(name string, on bool) error {
	family, task, ok := strings.Cut(name, `\`)
	if !ok || strings.Contains(task, `\`) || packages()[strings.ToLower(family)] == "" {
		return ErrGone
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, model+`SystemAppData\`+name, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return ErrGone
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("State")
	if err != nil {
		return ErrGone
	}
	if v > 2 {
		return ErrPolicy
	}
	next := uint32(1)
	if on {
		next = 2
	}
	if k.SetDWordValue("State", next) != nil {
		return ErrStayed
	}
	return nil
}
