package core

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	day        = 24 * time.Hour
	smallest   = 1_000_000
	LargeFrom  = 100_000_000
	setupFrom  = 5_000_000
	oldAfter   = 180 * day
	oldSetup   = 30 * day
	closeFirst = "Ilova hozir oçiq, avval yoping"
	largeUsed  = "Yaqinda işlatilgan"
	largeOld   = "Yarim yildan beri tegilmagan"
	largeSetup = "Yuklanmalardagi eski örnatuvçilar"
)

type Piece struct {
	Path     string
	Size     int64
	Modified time.Time
}

// Item is one row a person can tick.
type Item struct {
	ID       string    `json:"id"`
	Section  string    `json:"section"`
	Group    string    `json:"group"`
	Name     string    `json:"name"`
	Note     string    `json:"note"`
	Size     int64     `json:"size"`
	LastUsed time.Time `json:"lastUsed"`
	Verdict  Verdict   `json:"verdict"`
	Ticked   bool      `json:"ticked"`
	Open     bool      `json:"open"`
	// Path is shown, and opened in Explorer.
	Path   string  `json:"path"`
	Pieces []Piece `json:"-"`
	place  string
	// twins are the other files of a set of copies.
	twins []Piece
	// app is the program that left it.
	app *App
	// ice is the zip that holds the same project.
	ice string
	// git is the .git of the project that a copy belongs to, found is what was told about the copy.
	git, found string
}

// Progress is told what is being read. It is called from several goroutines.
type Progress func(path string, found int64)

// readers keeps the number of folders read at once in check.
var readers = make(chan struct{}, 8)

// Scan looks through all places. Nothing is changed.
func Scan(w Workspace, progress Progress) []Item {
	if progress == nil {
		progress = func(string, int64) {}
	}
	running := w.Running()
	var mu sync.Mutex
	var wg sync.WaitGroup
	var out []Item
	add := func(items ...Item) {
		mu.Lock()
		out = append(out, items...)
		mu.Unlock()
	}
	for _, p := range Places {
		wg.Add(1)
		go func() {
			defer wg.Done()
			readers <- struct{}{}
			defer func() { <-readers }()
			add(scanPlace(w, p, running, progress)...)
		}()
	}
	wg.Add(1)
	go func() { defer wg.Done(); add(scanLarge(w, progress)...) }()
	wg.Wait()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Size != out[j].Size {
			return out[i].Size > out[j].Size
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func scanPlace(w Workspace, p Place, running map[string]bool, progress Progress) []Item {
	var items []Item
	all := Item{ID: p.ID, Section: p.Section, Group: p.Group, Name: p.Name, Note: p.Note, Verdict: p.Verdict, place: p.ID}
	open, known := p.isOpen(w, running)
	finish := func(it Item) {
		if it.Size < smallest {
			return
		}
		if open {
			it.Verdict, it.Note, it.Open = Review, closeFirst, true
		}
		it.Ticked = it.Verdict == Safe && known
		progress(it.Path, it.Size)
		items = append(items, it)
	}
	for _, f := range p.find(w) {
		if Same(f, w.Own()) {
			continue
		}
		progress(f, 0)
		m, err := MeasureTree(f)
		if err != nil || (p.Days > 0 && (m.Partial || time.Since(m.Newest) < time.Duration(p.Days)*day)) {
			continue
		}
		piece := Piece{Path: f, Size: m.Size, Modified: m.Newest}
		if p.Each {
			it := all
			it.ID, it.Name, it.Path = p.ID+":"+strings.ToLower(f), eachName(p, f), f
			it.Size, it.LastUsed, it.Pieces = m.Size, m.Newest, []Piece{piece}
			finish(it)
			continue
		}
		all.Size += m.Size
		all.Pieces = append(all.Pieces, piece)
		if m.Newest.After(all.LastUsed) {
			all.LastUsed = m.Newest
		}
	}
	if !p.Each && len(all.Pieces) > 0 {
		all.Path = filepath.Dir(all.Pieces[0].Path)
		if len(all.Pieces) == 1 {
			all.Path = all.Pieces[0].Path
		}
		if p.ID == "temp" {
			all.Path = w.Temp
		}
		finish(all)
	}
	return items
}

func eachName(p Place, path string) string {
	name := strings.TrimSuffix(filepath.Base(path), ".avd")
	// "models--Qwen--Qwen3-8B" is Qwen/Qwen3-8B.
	for _, head := range []string{"models--", "datasets--"} {
		if strings.HasPrefix(name, head) {
			return strings.ReplaceAll(strings.TrimPrefix(name, head), "--", "/")
		}
	}
	if p.ID == "lmstudio" {
		return filepath.Base(filepath.Dir(path)) + "/" + name
	}
	if p.Name == "" {
		return name
	}
	return p.Name + ": " + name
}

var setups = map[string]bool{".exe": true, ".msi": true, ".msix": true, ".msixbundle": true, ".appx": true, ".iso": true, ".img": true}

// closed are folders of the home folder whose files belong to a program or to the cloud.
func closed(name string) bool {
	n := strings.ToLower(name)
	return strings.HasPrefix(n, ".") || strings.HasPrefix(n, "$") || n == "appdata" || n == strings.ToLower(freezerName) || n == "node_modules" || n == "onedrive" || strings.HasPrefix(n, "onedrive -") ||
		n == "dropbox" || n == "icloud drive" || n == "iclouddrive" || n == "google drive" || n == "yandexdisk" || n == "yandex.disk"
}

func isSetup(names []string) bool {
	return len(names) > 1 && strings.EqualFold(names[0], "Downloads") && setups[strings.ToLower(filepath.Ext(names[len(names)-1]))]
}

func scanLarge(w Workspace, progress Progress) []Item {
	var items []Item
	var walk func(folder string)
	walk = func(folder string) {
		progress(folder, 0)
		list, _ := List(folder)
		for _, e := range list {
			path := filepath.Join(folder, e.Name)
			if e.Link || e.Cloud || e.System || closed(e.Name) {
				continue
			}
			if e.Dir {
				walk(path)
				continue
			}
			names, _ := below(path, w.Home)
			group := ""
			switch {
			case isSetup(names) && e.Size >= setupFrom && time.Since(e.Modified) > oldSetup:
				group = largeSetup
			case e.Size < LargeFrom:
				continue
			// The time of last reading is not kept on every PC, but where it is newer it is right.
			case time.Since(e.Modified) > oldAfter && time.Since(e.Accessed) > oldAfter:
				group = largeOld
			default:
				group = largeUsed
			}
			progress(path, e.Size)
			used := e.Modified
			if e.Accessed.After(used) {
				used = e.Accessed
			}
			items = append(items, Item{ID: "large:" + strings.ToLower(path), Section: Large, Group: group, Name: e.Name,
				Note: "~" + strings.TrimPrefix(folder, w.Home), Size: e.Size, LastUsed: used, Verdict: Review, Path: path,
				Pieces: []Piece{{Path: path, Size: e.Size, Modified: e.Modified}}, place: Large})
		}
	}
	readers <- struct{}{}
	defer func() { <-readers }()
	walk(w.Home)
	return items
}

// Exists is false only when Windows plainly says there is no such file.
func Exists(path string) bool {
	_, err := Stat(path)
	return err == nil || !os.IsNotExist(err)
}
