package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type pc struct {
	*testing.T
	w    Workspace
	open map[string]bool
}

func newPC(t *testing.T) *pc {
	p := &pc{T: t, open: map[string]bool{}}
	p.w = Sandbox(longName(t.TempDir()))
	p.w.Running = func() map[string]bool { return p.open }
	for _, f := range []string{p.w.Temp, p.w.Roaming} {
		if err := os.MkdirAll(f, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// put writes a file that says it is size long, last changed so many days ago, and its folders too.
func (p *pc) put(path string, size int64, days float64) string {
	p.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		p.Fatal(err)
	}
	p.age(path, days)
	return path
}

func (p *pc) age(path string, days float64) {
	then := time.Now().Add(-time.Duration(days * float64(day)))
	for f := path; Inside(f, p.w.Drive); f = filepath.Dir(f) {
		if err := os.Chtimes(f, then, then); err != nil {
			p.Fatal(err)
		}
	}
}

func (p *pc) item(id string) Item {
	p.Helper()
	for _, it := range Scan(p.w, nil) {
		if it.ID == id || strings.HasSuffix(it.ID, id) {
			return it
		}
	}
	p.Fatalf("not found: %s", id)
	return Item{}
}

func (p *pc) absent(id string) {
	p.Helper()
	for _, it := range Scan(p.w, nil) {
		if it.ID == id {
			p.Fatalf("should not be offered: %s %+v", id, it.Pieces)
		}
	}
}

func there(path string) bool { _, err := os.Lstat(path); return err == nil }

const mb = 1_000_000

func TestTempOnlyOld(t *testing.T) {
	p := newPC(t)
	old := p.put(filepath.Join(p.w.Temp, "eski", "a.tmp"), 2*mb, 10)
	fresh := p.put(filepath.Join(p.w.Temp, "yangi", "b.tmp"), 2*mb, 0)
	// An old folder with one new file in it is in use.
	mixed := p.put(filepath.Join(p.w.Temp, "aralash", "ichi", "c.tmp"), 2*mb, 10)
	os.WriteFile(filepath.Join(filepath.Dir(mixed), "new"), nil, 0o644)
	it := p.item("temp")
	if len(it.Pieces) != 1 || !it.Ticked {
		t.Fatalf("%+v", it)
	}
	b, err := MoveAway(p.w, it)
	if err != nil || b.Size != 2*mb {
		t.Fatal(b, err)
	}
	if there(old) || !there(fresh) || !there(mixed) {
		t.Fatal("wrong things moved")
	}
	if err := PutBack(p.w, b.ID); err != nil || !there(old) {
		t.Fatal("not put back", err)
	}
	if len(Waiting(p.w)) != 0 {
		t.Fatal("basket should be empty")
	}
}

func TestTempTouchedAfterScanStays(t *testing.T) {
	p := newPC(t)
	f := p.put(filepath.Join(p.w.Temp, "eski", "a.tmp"), 2*mb, 10)
	it := p.item("temp")
	p.age(f, 0)
	if _, err := MoveAway(p.w, it); err != ErrChanged || !there(f) {
		t.Fatal(err)
	}
}

func TestBrowserKeepsPersonalData(t *testing.T) {
	p := newPC(t)
	profile := filepath.Join(p.w.Local, "Google", "Chrome", "User Data", "Default")
	c := p.put(filepath.Join(profile, "Cache", "data_1"), 3*mb, 1)
	var mine []string
	for _, n := range []string{"Login Data", "History", "Bookmarks", "Cookies"} {
		mine = append(mine, p.put(filepath.Join(profile, n), 2*mb, 1))
	}
	b, err := MoveAway(p.w, p.item("chrome"))
	if err != nil || there(c) || b.Size != 3*mb {
		t.Fatal(b, err)
	}
	for _, f := range mine {
		if !there(f) {
			t.Fatal("lost", f)
		}
	}
}

func TestOpenAppIsAskedAgain(t *testing.T) {
	p := newPC(t)
	f := p.put(filepath.Join(p.w.Local, "Google", "Chrome", "User Data", "Default", "Cache", "x"), 3*mb, 1)
	it := p.item("chrome")
	if !it.Ticked {
		t.Fatal("should be ticked")
	}
	p.open["chrome.exe"] = true
	if _, err := MoveAway(p.w, it); err != ErrOpen || !there(f) {
		t.Fatal(err)
	}
	if it = p.item("chrome"); it.Ticked || it.Verdict != Review || !it.Open {
		t.Fatalf("%+v", it)
	}
	p.w.Running = func() map[string]bool { return nil }
	if _, err := MoveAway(p.w, it); err != ErrUnknown {
		t.Fatal(err)
	}
}

func TestEdgeIsToldByItsLock(t *testing.T) {
	p := newPC(t)
	data := filepath.Join(p.w.Local, "Microsoft", "Edge", "User Data")
	p.put(filepath.Join(data, "Default", "Cache", "x"), 3*mb, 1)
	p.open["msedge.exe"] = true
	it := p.item("edge")
	if !it.Ticked {
		t.Fatal("the window of this app must not count as the person's Edge")
	}
	p.put(filepath.Join(data, "lockfile"), 0, 0)
	if _, err := MoveAway(p.w, it); err != ErrOpen {
		t.Fatal(err)
	}
}

func TestGuardRefuses(t *testing.T) {
	p := newPC(t)
	w := p.w
	inside := p.put(filepath.Join(w.Local, "npm-cache", "_cacache", "deep", "f"), 10, 1)
	doc := p.put(filepath.Join(w.Home, "Documents", "ish.docx"), 10, 1)
	hidden := p.put(filepath.Join(w.Home, ".ssh", "id"), 10, 1)
	app := p.put(filepath.Join(w.Roaming, "Telegram Desktop", "tdata", "key_datas"), 10, 1)
	drive := p.put(filepath.Join(w.Home, "OneDrive", "a.iso"), 10, 1)
	own := p.put(filepath.Join(w.Basket(), "x"), 10, 1)
	sep := string(filepath.Separator)
	for _, c := range []struct {
		place, path string
		want        error
	}{
		{"npm", filepath.Join(w.Local, "npm-cache"), ErrOutside},
		{"npm", inside, ErrOutside},
		{"npm", w.Local, ErrOutside},
		{"npm", w.Home, ErrOutside},
		{"npm", doc, ErrOutside},
		{"npm", w.Local + sep + "npm-cache" + sep + "x" + sep + ".." + sep + "_cacache", ErrOutside},
		{"npm", filepath.Join("npm-cache", "_cacache"), ErrOutside},
		{"telegram", app, ErrOutside},
		{"nope", filepath.Join(w.Local, "npm-cache", "_cacache"), ErrOutside},
		{"dotcache", filepath.Join(w.Home, ".cache", "huggingface"), ErrOutside},
		{Large, hidden, ErrGuarded},
		{Large, app, ErrGuarded},
		{Large, drive, ErrGuarded},
		{Large, own, ErrGuarded},
		{Large, w.Home, ErrOutside},
		{Large, w.Drive, ErrOutside},
		{"npm", filepath.Join(w.Local, "npm-cache", "_cacache"), nil},
		{Large, doc, nil},
	} {
		if got := Check(w, Item{place: c.place}, Piece{Path: c.path}); got != c.want {
			t.Errorf("%s %s: %v, want %v", c.place, c.path, got, c.want)
		}
	}
	// A whole folder never goes as a large file.
	docs := filepath.Dir(doc)
	if _, err := MoveAway(w, Item{place: Large, Pieces: []Piece{{Path: docs}}}); err == nil || !there(docs) {
		t.Fatal("folder moved")
	}
}

func link(t *testing.T, target, at string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(at), 0o755)
	if err := os.Symlink(target, at); err != nil {
		t.Skip("no links here: ", err)
	}
	// Wine says yes and makes nothing.
	if !there(at) {
		t.Skip("no links here")
	}
}

func TestLinksAreNotFollowed(t *testing.T) {
	p := newPC(t)
	precious := p.put(filepath.Join(p.w.Drive, "Muhim", "diplom.docx"), 3*mb, 400)
	link(t, filepath.Dir(precious), filepath.Join(p.w.Local, "npm-cache", "_cacache"))
	p.absent("npm")
	if err := Check(p.w, Item{place: "npm"}, Piece{Path: filepath.Join(p.w.Local, "npm-cache", "_cacache")}); err != ErrGuarded {
		t.Fatal(err)
	}
	// On the way.
	p.put(filepath.Join(p.w.Drive, "Boshqa", "Cache", "f"), 3*mb, 400)
	link(t, filepath.Join(p.w.Drive, "Boshqa"), filepath.Join(p.w.Local, "pip"))
	p.absent("pip")
	if err := Check(p.w, Item{place: "pip"}, Piece{Path: filepath.Join(p.w.Local, "pip", "Cache")}); err != ErrGuarded {
		t.Fatal(err)
	}
	// Inside something that is erased for good.
	p.put(filepath.Join(p.w.Local, "Yarn", "Cache", "f"), 3*mb, 1)
	link(t, filepath.Dir(precious), filepath.Join(p.w.Local, "Yarn", "Cache", "havola"))
	b, err := MoveAway(p.w, p.item("yarn"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Erase(p.w, b.ID, nil); err != nil {
		t.Fatal(err)
	}
	if !there(precious) || there(filepath.Join(p.w.Basket(), b.ID)) {
		t.Fatal("the link was followed, or something stayed")
	}
}

func TestLargeFiles(t *testing.T) {
	p := newPC(t)
	setup := p.put(filepath.Join(p.w.Home, "Downloads", "setup.exe"), 6*mb, 60)
	p.put(filepath.Join(p.w.Home, "Downloads", "new.exe"), 6*mb, 1)
	p.put(filepath.Join(p.w.Home, "Documents", "tool.exe"), 6*mb, 60)
	film := filepath.Join(p.w.Home, "Videos", "film.mp4")
	p.put(film, 1, 1)
	if err := os.Truncate(film, LargeFrom); err != nil {
		t.Fatal(err)
	}
	p.age(film, 300)
	n := 0
	for _, it := range Scan(p.w, nil) {
		if it.Section == Large {
			n++
			if it.Ticked || it.Verdict != Review {
				t.Fatal("a file of the person's own must never be ticked")
			}
		}
	}
	if n != 2 {
		t.Fatal("found", n)
	}
	if it := p.item("film.mp4"); it.Group != largeOld {
		t.Fatal(it.Group)
	}
	it := p.item("setup.exe")
	os.WriteFile(setup, []byte("other"), 0o644)
	if _, err := MoveAway(p.w, it); err != ErrChanged {
		t.Fatal(err)
	}
}

func TestPutBackNeverReplaces(t *testing.T) {
	p := newPC(t)
	f := p.put(filepath.Join(p.w.Local, "pip", "Cache", "a"), 2*mb, 1)
	b, err := MoveAway(p.w, p.item("pip"))
	if err != nil {
		t.Fatal(err)
	}
	p.put(f, 5, 0)
	if err := PutBack(p.w, b.ID); err != ErrTaken {
		t.Fatal(err)
	}
	if len(Waiting(p.w)) != 1 {
		t.Fatal("lost from the basket")
	}
	if err := Erase(p.w, b.ID, nil); err != nil || !there(f) || len(Waiting(p.w)) != 0 {
		t.Fatal(err)
	}
}

func TestEraseStaysInBasket(t *testing.T) {
	p := newPC(t)
	f := p.put(filepath.Join(p.w.Home, "Documents", "a"), 5, 1)
	for _, id := range []string{"", ".", "..", "../..", "../../../../Documents", strings.Repeat("a", 24)} {
		if Erase(p.w, id, nil) == nil {
			t.Fatal("erased", id)
		}
	}
	// A description somebody has tampered with cannot lead out either.
	id := strings.Repeat("b", 24)
	folder := filepath.Join(p.w.Basket(), id)
	os.MkdirAll(folder, 0o755)
	save(folder, Bundle{ID: id, Moves: []Move{{From: f, To: "../../../../../../Documents"}, {From: f, To: ".."}}})
	if Erase(p.w, id, nil) == nil || !there(f) {
		t.Fatal("led out of the basket")
	}
}

func TestReadOnlyAndLongPathsAreErased(t *testing.T) {
	p := newPC(t)
	deep := filepath.Join(p.w.Local, "Yarn", "Cache")
	for range 12 {
		deep = filepath.Join(deep, strings.Repeat("uzun", 7))
	}
	if err := os.MkdirAll(long2(deep), 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(deep, "f")
	if err := os.WriteFile(long2(f), make([]byte, 2*mb), 0o444); err != nil {
		t.Fatal(err)
	}
	b, err := MoveAway(p.w, p.item("yarn"))
	if err != nil || b.Size != 2*mb {
		t.Fatal(b, err)
	}
	var freed int64
	if err := Erase(p.w, b.ID, func(n int64) { freed += n }); err != nil || freed != 2*mb {
		t.Fatal(err, freed)
	}
}

func TestInterruptedMoveIsStillFound(t *testing.T) {
	p := newPC(t)
	id := strings.Repeat("c", 24)
	folder := filepath.Join(p.w.Basket(), id)
	p.put(filepath.Join(folder, "0"), 7, 1)
	from := filepath.Join(p.w.Local, "Temp", "x")
	save(folder, Bundle{ID: id, Moves: []Move{{From: from, To: "0", Size: 7}, {From: from + "2", To: "1", Size: 9}}})
	all := Waiting(p.w)
	if len(all) != 1 || all[0].Size != 7 {
		t.Fatalf("%+v", all)
	}
	if err := PutBack(p.w, id); err != nil || !there(from) {
		t.Fatal(err)
	}
}

func TestMap(t *testing.T) {
	p := newPC(t)
	p.put(filepath.Join(p.w.Home, "Videos", "a.mp4"), 8*mb, 1)
	p.put(filepath.Join(p.w.Home, "Videos", "b.txt"), 1*mb, 1)
	m := Map(p.w.Drive, nil)
	if m.Size != 9*mb {
		t.Fatal(m.Size)
	}
	v := m.At([]string{"Users", "sinov", "Videos"})
	if v == nil || v.Size != 9*mb || len(v.Children) != 1 || v.Rest != mb {
		t.Fatalf("%+v", v)
	}
}

func TestShouldTell(t *testing.T) {
	now := time.Now()
	long := now.Add(-30 * day)
	for _, c := range []struct {
		free, safe int64
		last       time.Time
		want       bool
	}{{50, 9e9, long, false}, {15, 9e9, long, true}, {15, 5, long, false}, {5, 0, long, true}, {5, 9e9, now.Add(-day), false}} {
		if ShouldTell(100, c.free, c.safe, c.last, now) != c.want {
			t.Errorf("%+v", c)
		}
	}
}

func TestTableIsSound(t *testing.T) {
	ids := map[string]bool{}
	for _, p := range Places {
		if ids[p.ID] || p.ID == "" || p.ID == Large || p.Group == "" || p.Note == "" || len(p.Patterns) == 0 {
			t.Errorf("%+v", p)
		}
		ids[p.ID] = true
		for _, pat := range p.Patterns {
			if len(pat) < 3 || pat[1] != ':' || !strings.Contains("LRHT", pat[:1]) || strings.Contains(pat, "..") || strings.Contains(pat, `\`) {
				t.Errorf("%s: %s", p.ID, pat)
			}
			if pat == "L:*" || pat == "R:*" || pat == "H:*" {
				t.Errorf("too wide: %s", pat)
			}
		}
		for _, o := range p.Owners {
			if o != strings.ToLower(o) || !strings.HasSuffix(o, ".exe") {
				t.Errorf("%s: %s", p.ID, o)
			}
		}
	}
}

func long2(p string) string {
	if runtime.GOOS == "windows" {
		return `\\?\` + p
	}
	return p
}

func (p *pc) disk() string {
	d := p.w.Drive + "-D"
	if err := os.MkdirAll(d, 0o755); err != nil {
		p.Fatal(err)
	}
	p.w.Others = []string{d}
	return d
}

func (p *pc) copyOf(path string, fill byte, days float64) string {
	p.put(path, 2*mb, days)
	data := make([]byte, 2*mb)
	// Differs only in the middle, where no sample is taken.
	data[mb+7] = fill
	if err := os.WriteFile(path, data, 0o644); err != nil {
		p.Fatal(err)
	}
	then := time.Now().Add(-time.Duration(days * float64(day)))
	os.Chtimes(path, then, then)
	return path
}

func TestCopies(t *testing.T) {
	p := newPC(t)
	d := p.disk()
	keep := p.copyOf(filepath.Join(d, "Rasmlar", "a.jpg"), 1, 50)
	down := p.copyOf(filepath.Join(p.w.Home, "Downloads", "a (1).jpg"), 1, 90)
	third := p.copyOf(filepath.Join(d, "Boshqa", "b.jpg"), 1, 10)
	p.copyOf(filepath.Join(d, "Rasmlar", "other.jpg"), 2, 10)
	p.copyOf(filepath.Join(d, "Rasmlar", "a.dll"), 1, 10)
	p.copyOf(filepath.Join(d, "Program Files", "x", "a.jpg"), 1, 10)
	p.copyOf(filepath.Join(p.w.Local, "x", "a.jpg"), 1, 10)
	p.copyOf(filepath.Join(d, "loyiha", "img", "a.jpg"), 1, 10)
	p.put(filepath.Join(d, "loyiha", "package.json"), 5, 1)
	sets := ScanCopies(p.w, nil)
	if len(sets) != 1 || len(sets[0].Files) != 3 {
		t.Fatalf("%+v", sets)
	}
	f := sets[0].Files
	if f[0].Path != keep || f[2].Path != down {
		t.Fatal("wrong one to keep: ", f[0].Path, f[2].Path)
	}
	for _, it := range f {
		if it.Ticked || it.Verdict != Review {
			t.Fatal("ticked")
		}
	}
	// Asked for all three, the last one stays.
	a, err := MoveAway(p.w, f[2])
	if err != nil {
		t.Fatal(err)
	}
	b, err := MoveAway(p.w, f[1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := MoveAway(p.w, f[0]); err != ErrLast || !there(keep) {
		t.Fatal(err)
	}
	if !there(filepath.Join(d, foreignBasket, b.ID, "0")) || !there(filepath.Join(p.w.Basket(), a.ID, "0")) {
		t.Fatal("each disk has a basket of its own")
	}
	if len(Waiting(p.w)) != 2 {
		t.Fatal("waiting")
	}
	if err := PutBack(p.w, b.ID); err != nil || !there(third) {
		t.Fatal(err)
	}
	if err := Erase(p.w, a.ID, nil); err != nil || there(down) || len(Waiting(p.w)) != 0 {
		t.Fatal(err)
	}
}

func TestCopyChangedSinceScanStays(t *testing.T) {
	p := newPC(t)
	one := p.copyOf(filepath.Join(p.w.Home, "Videos", "a.mp4"), 1, 50)
	two := p.copyOf(filepath.Join(p.w.Home, "Videos", "b.mp4"), 1, 40)
	f := ScanCopies(p.w, nil)[0].Files
	// The other one has other bytes now, though its size and time are the same.
	p.copyOf(one, 9, 0)
	os.Chtimes(one, f[0].LastUsed, f[0].LastUsed)
	if _, err := MoveAway(p.w, f[1]); err != ErrLast || !there(two) {
		t.Fatal(err)
	}
	p.copyOf(two, 1, 0)
	if _, err := MoveAway(p.w, f[1]); err != ErrChanged {
		t.Fatal(err)
	}
}

func TestSecondNameIsNoCopy(t *testing.T) {
	p := newPC(t)
	one := p.copyOf(filepath.Join(p.w.Home, "Videos", "a.mp4"), 1, 50)
	if err := os.Link(one, filepath.Join(p.w.Home, "Videos", "b.mp4")); err != nil {
		t.Skip(err)
	}
	if s := ScanCopies(p.w, nil); len(s) != 0 {
		t.Fatalf("%+v", s)
	}
}

func TestWeek(t *testing.T) {
	now := time.Now()
	if !WeekIsOver(time.Time{}, now) || !WeekIsOver(now.Add(-8*day), now) || WeekIsOver(now.Add(-6*day), now) {
		t.Fatal()
	}
}
