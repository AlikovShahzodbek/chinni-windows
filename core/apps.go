package core

import (
	"errors"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Programs is the section of installed programs. What one leaves behind is offered only after its own uninstaller has run.
const Programs = "apps"

var (
	ErrInstalled = errors.New("Dastur hali örnatilgan")
	ErrNoApps    = errors.New("Örnatilgan dasturlar röyxatini olib bölmadi")
)

// App is one installed program, as it registered itself in Windows.
type App struct {
	// ID is the name of its key in the registry, with the part of the registry in front.
	ID        string `json:"id"`
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Version   string `json:"version"`
	Size      int64  `json:"size"`
	// Since is the day it was installed, 20250131, where that is known.
	Since string `json:"since"`
	// Shared: other programs may stop working without it.
	Shared bool `json:"shared"`
	// Removable: its uninstaller is one this app can start.
	Removable bool `json:"removable"`

	Folder  string `json:"-"`
	Icon    string `json:"-"`
	Command string `json:"-"`
	MSI     bool   `json:"-"`
}

var (
	// Edge is here too: this app's own window is drawn by it.
	shared    = regexp.MustCompile(`(?i)redistributable|runtime|\.net\b|webview|driver|directx|vulkan|\bsdk\b|visual c\+\+|драйвер|^microsoft edge$`)
	guid      = regexp.MustCompile(`\{[0-9A-Fa-f]{8}(-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}\}`)
	brackets  = regexp.MustCompile(`\([^)]*\)`)
	versionAt = regexp.MustCompile(`(?i)[\s_-]*(\bversion\b|\bv?\d+(\.\d+)+|\d+(\.\d+)+).*$`)
	bits      = regexp.MustCompile(`(?i)\b(x64|x86|amd64|arm64|64-bit|32-bit|win64|win32)\b`)
	company   = regexp.MustCompile(`(?i)[\s,]+(inc|llc|ltd|limited|gmbh|corp|corporation|co|company|s\.r\.o|srl|bv|b\.v|ag|ab|oy|ооо|llp|pty|foundation)\.?$`)
)

// Apps lists the installed programs, the biggest first. Nothing is changed.
func Apps(w Workspace, progress Progress) ([]App, error) {
	list, ok := w.Installed()
	if !ok {
		return nil, ErrNoApps
	}
	for i := range list {
		a := &list[i]
		progress(a.Name, 0)
		a.Shared = shared.MatchString(a.Name)
		_, _, a.Removable = a.Uninstaller()
		if a.Size == 0 && w.ownFolder(a.Folder) {
			// Some have a hundred thousand files: read many folders at once, and show that it moves.
			a.Size = Map(a.Folder, func(path string, _ int64) { progress(path, 0) }).Size
		}
		progress(a.Name, a.Size)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Size != list[j].Size {
			return list[i].Size > list[j].Size
		}
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
	return list, nil
}

// ownFolder is false for a folder that is plainly not of one program alone. Some register the whole disk as their place.
func (w Workspace) ownFolder(folder string) bool {
	if !filepath.IsAbs(folder) || strings.HasPrefix(folder, `\\`) || Inside(folder, filepath.Join(w.Drive, "Windows")) {
		return false
	}
	names, ok := below(folder, filepath.VolumeName(folder)+string(filepath.Separator))
	return ok && len(names) > 1 && !Same(folder, w.Home) && !Inside(w.Home, folder) && !Inside(w.Local, folder) && !Inside(w.Roaming, folder)
}

// Uninstaller gives what to start. ok is false when that is not a plain program on this PC: such an app is left to Windows.
func (a App) Uninstaller() (file, args string, ok bool) {
	c := strings.TrimSpace(a.Command)
	if a.MSI || strings.HasPrefix(strings.ToLower(filepath.Base(strings.Trim(strings.SplitN(c, " ", 2)[0], `"`))), "msiexec") {
		// Many register "change" (/I) here; /X always takes away.
		id := guid.FindString(a.ID)
		if id == "" {
			id = guid.FindString(c)
		}
		return "msiexec.exe", "/x " + id, id != ""
	}
	if rest, quoted := strings.CutPrefix(c, `"`); quoted {
		file, args, ok = strings.Cut(rest, `"`)
	} else {
		// Without quotes only the disk can tell where the name of the file ends.
		low := strings.ToLower(c)
		for at := 0; ; {
			i := strings.Index(low[at:], ".exe")
			if i < 0 {
				break
			}
			at += i + 4
			if (at == len(c) || c[at] == ' ') && isFile(c[:at]) {
				file, args, ok = c[:at], c[at:], true
				break
			}
		}
	}
	if !ok || !filepath.IsAbs(file) || strings.HasPrefix(file, `\\`) || !strings.EqualFold(filepath.Ext(file), ".exe") || !isFile(file) {
		return "", "", false
	}
	return file, strings.TrimSpace(args), true
}

func isFile(path string) bool { e, err := Stat(path); return err == nil && !e.Dir }

// plain leaves only what tells one name from another: "Foo Bar 2.1 (x64)" and "foo-bar" are the same.
func plain(name string) string {
	name = bits.ReplaceAllString(brackets.ReplaceAllString(name, " "), " ")
	if short := versionAt.ReplaceAllString(name, ""); strings.TrimSpace(short) != "" {
		name = short
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#' {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

// common names say nothing about whose folder it is, or belong to many programs at once.
var common = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`app apps application applications bin build cache client common commonfiles company config core crashdumps crashreports current data
		default desktop dist driver drivers files game games helper history icon install installer launcher lib local locallow logs main media music office package packages packagecache
		pictures player plugins program programs programdata programfiles programfilesx86 public release resources roaming runtime server service setup shared shell software start startup store system system32 temp
		tmp tool tools unins unins000 uninst uninstall uninstaller update updater user users version video videos win windows windowsapps
		microsoft google mozilla adobe apple intel nvidia nvidiacorporation amd realtek oracle java sun python pip npm npmcache node yarn nuget docker android jetbrains github git
		chinni connecteddevicesplatform d3dscache comms virtualstore publishers elevateddiagnostics identitynexusintegration placeholdertilelogofolder inetcache peerdistrepub`) {
		m[n] = true
	}
	return m
}()

func (a App) vendor() string {
	p := strings.TrimSpace(a.Publisher)
	for company.MatchString(p) {
		p = company.ReplaceAllString(p, "")
	}
	return plain(p)
}

// names are the plain names a folder of this program may bear.
func (a App) names() map[string]bool {
	out := map[string]bool{}
	add := func(n string) {
		if n = plain(n); len([]rune(n)) > 2 && !common[n] {
			out[n] = true
		}
	}
	add(a.Name)
	if a.Folder != "" {
		add(filepath.Base(a.Folder))
	}
	if a.exe() != "" {
		add(strings.TrimSuffix(a.exe(), ".exe"))
	}
	return out
}

// exe is the name of its main file in small letters, where its icon tells it.
func (a App) exe() string {
	f := strings.ToLower(a.Icon)
	if i := strings.LastIndex(f, ","); i > 0 {
		f = f[:i]
	}
	f = strings.Trim(strings.TrimSpace(f), `"`)
	f = f[strings.LastIndexAny(f, `\/`)+1:]
	if n := strings.TrimSuffix(f, ".exe"); n == f || common[plain(n)] || strings.HasPrefix(n, "unins") {
		return ""
	}
	return f
}

// Open tells whether the program is running, as far as its main file is known.
func (a App) Open(w Workspace) (open, known bool) {
	r := w.Running()
	return r[a.exe()], r != nil
}

// remains are the folders where programs keep things of one person. Program Files and ProgramData need an administrator and are not touched.
func (w Workspace) remains() []string {
	return []string{filepath.Join(w.Local, "Programs"), w.Local, w.Roaming, filepath.Join(w.Home, "AppData", "LocalLow")}
}

// leftBy tells whether a folder was left by this program and by nobody else: directly in one of the folders above
// under the name of the program, or one deeper in the folder of its maker. rest are the programs that are still installed.
func (w Workspace) leftBy(a App, rest []App, path string) (base string, ok bool) {
	var names []string
	for _, r := range w.remains() {
		if n, in := below(path, r); in {
			base, names = r, n
			break
		}
	}
	mine, vendor := a.names(), a.vendor()
	switch len(names) {
	case 1:
		n := plain(names[0])
		if common[n] || !(mine[n] || mine[strings.TrimSuffix(n, "updater")]) {
			return "", false
		}
		for _, o := range rest {
			if o.vendor() == n {
				return "", false
			}
		}
	case 2:
		n := plain(names[1])
		// Windows itself lives in the folder of Microsoft.
		if vendor == "" || vendor == "microsoft" || plain(names[0]) != vendor || common[n] || len([]rune(n)) < 3 {
			return "", false
		}
		if !mine[n] && !mine[vendor+n] {
			return "", false
		}
	default:
		return "", false
	}
	last := plain(names[len(names)-1])
	for _, o := range rest {
		theirs := o.names()
		if theirs[last] || theirs[strings.TrimSuffix(last, "updater")] || (len(names) == 2 && o.vendor() == vendor && theirs[vendor+last]) {
			return "", false
		}
		if o.Folder != "" && (Same(o.Folder, path) || Inside(o.Folder, path) || Inside(path, o.Folder)) {
			return "", false
		}
	}
	return base, true
}

// without gives the other programs; it is an error while the program itself is still there.
func (w Workspace) without(a App) ([]App, error) {
	list, ok := w.Installed()
	if !ok {
		return nil, ErrNoApps
	}
	for _, o := range list {
		if o.ID == a.ID {
			return nil, ErrInstalled
		}
	}
	return list, nil
}

// Gone tells whether the program is no longer registered. When that cannot be known it is not gone.
func Gone(w Workspace, a App) bool { _, err := w.without(a); return err == nil }

// Leftovers finds what an uninstalled program left in the folders of this person. Nothing is changed.
func Leftovers(w Workspace, a App) ([]Item, error) {
	rest, err := w.without(a)
	if err != nil {
		return nil, err
	}
	var out []Item
	add := func(path string) bool {
		if _, ok := w.leftBy(a, rest, path); !ok || Same(path, w.Own()) {
			return false
		}
		m, err := MeasureTree(path)
		if err != nil {
			return true
		}
		it := Item{ID: "left:" + strings.ToLower(path), Section: Programs, Name: filepath.Base(path), Note: "~" + strings.TrimPrefix(path, w.Home), Size: m.Size,
			LastUsed: m.Newest, Verdict: Review, Ticked: true, Path: path, Pieces: []Piece{{Path: path, Size: m.Size, Modified: m.Newest}}, place: left, app: &a}
		// The profile of a browser: passwords and bookmarks that may be nowhere else.
		if Exists(filepath.Join(path, "User Data")) || Exists(filepath.Join(path, "Profiles")) {
			it.Ticked, it.Note = false, "Parol va xatçöplar şu yerda bölişi mumkin. "+it.Note
		}
		out = append(out, it)
		return true
	}
	seen := func(e Entry) bool { return e.Dir && !e.Link && !e.Cloud }
	for _, r := range w.remains() {
		list, _ := List(r)
		for _, e := range list {
			path := filepath.Join(r, e.Name)
			if !seen(e) || add(path) || plain(e.Name) != a.vendor() {
				continue
			}
			deeper, _ := List(path)
			for _, d := range deeper {
				if seen(d) {
					add(filepath.Join(path, d.Name))
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out, nil
}
