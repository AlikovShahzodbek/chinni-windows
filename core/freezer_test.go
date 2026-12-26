package core

import (
	"archive/zip"
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func still(string, int64) {}

// aged makes an old project with all kinds of things in it.
func (p *pc) aged(root string) map[string]string {
	p.Helper()
	noise := make([]byte, 3*mb)
	rand.New(rand.NewSource(3)).Read(noise)
	files := map[string][]byte{"package.json": []byte(`{"name":"eski"}`), "böş.txt": nil, "src/ğoya/Файл.js": bytes.Repeat([]byte("salom dunyo\n"), 5_000_000),
		"img/a.png": noise, ".git/HEAD": []byte("ref: refs/heads/main\n"), "node_modules/x/.hidden": []byte("1")}
	for n, data := range files {
		f := filepath.Join(root, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			p.Fatal(err)
		}
		if err := os.WriteFile(f, data, 0o644); err != nil {
			p.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(root, "böş papka", "içi"), 0o755)
	filepath.Walk(root, func(f string, _ os.FileInfo, _ error) error {
		p.age(f, 100)
		then := time.Now().AddDate(0, 0, -100)
		return os.Chtimes(f, then, then)
	})
	return p.content(root)
}

// content is everything in a folder: names, bytes and the times of the files.
func (p *pc) content(root string) map[string]string {
	p.Helper()
	out := map[string]string{}
	err := filepath.Walk(root, func(f string, i os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		n, _ := filepath.Rel(root, f)
		if i.IsDir() {
			out[n] = "/"
			return nil
		}
		data, err := os.ReadFile(f)
		out[n] = i.ModTime().UTC().Format("2006-01-02T15:04:05.000000") + string(data)
		return err
	})
	if err != nil {
		p.Fatal(err)
	}
	return out
}

func (p *pc) same(root string, want map[string]string) {
	p.Helper()
	got := p.content(root)
	if len(got) != len(want) {
		p.Fatalf("%d things, not %d", len(got), len(want))
	}
	for n, v := range want {
		if got[n] != v {
			p.Fatalf("differs: %s", n)
		}
	}
}

func (p *pc) coldOne() Cold {
	p.Helper()
	list := Projects(p.w, still)
	if len(list) != 1 || list[0].Why != "" {
		p.Fatalf("%+v", list)
	}
	return list[0]
}

func (p *pc) freeze() (Bundle, Ice) {
	p.Helper()
	b, i, err := Freeze(p.w, p.coldOne(), still)
	if err != nil {
		p.Fatal(err)
	}
	return b, i
}

func TestFreezeAndThaw(t *testing.T) {
	for _, where := range []string{"home", "D", "C"} {
		t.Run(where, func(t *testing.T) {
			p := newPC(t)
			d := p.disk()
			root := map[string]string{"home": filepath.Join(p.w.Home, "Documents", "eski"), "D": filepath.Join(d, "ishlar", "eski"), "C": filepath.Join(p.w.Drive, "dev", "eski")}[where]
			want := p.aged(root)
			c := p.coldOne()
			b, i, err := Freeze(p.w, c, still)
			if err != nil || there(root) || b.Ice == "" || i.Packed > c.Size/5 {
				t.Fatal(err, b, i)
			}
			if where == "D" && !Inside(i.folder, d) {
				t.Fatal("moved to another disk")
			}
			if l := Frozen(p.w); len(l) != 1 || l[0].From != root || l[0].Back {
				t.Fatalf("%+v", l)
			}
			if err := Erase(p.w, b.ID, nil); err != nil || len(Waiting(p.w)) != 0 {
				t.Fatal(err)
			}
			at, err := Thaw(p.w, Frozen(p.w)[0], still)
			if err != nil || at != root {
				t.Fatal(at, err)
			}
			p.same(root, want)
			if len(Frozen(p.w)) != 0 || len(Waiting(p.w)) != 1 {
				t.Fatal("the zip should be in the basket")
			}
			if err := PutBack(p.w, Waiting(p.w)[0].ID); err != nil || len(Frozen(p.w)) != 1 {
				t.Fatal("the zip should come back", err)
			}
		})
	}
}

func TestDamagedIceKeepsTheOriginal(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "ish", "eski")
	want := p.aged(root)
	b, i := p.freeze()
	data, _ := os.ReadFile(i.File())
	for _, bad := range []func(){
		func() { d := bytes.Clone(data); d[len(d)/2] ^= 1; os.WriteFile(i.File(), d, 0o644) },
		func() { os.WriteFile(i.File(), data[:len(data)-100], 0o644) },
		func() { os.Remove(i.File()) },
	} {
		bad()
		if err := Erase(p.w, b.ID, nil); err != ErrIce {
			t.Fatal(err)
		}
		if there(i.File()) {
			if _, err := Thaw(p.w, i, still); err == nil || there(root) {
				t.Fatal("thawed from a damaged zip")
			}
		}
	}
	list, _ := List(filepath.Dir(root))
	if len(list) != 0 {
		t.Fatal("left behind", list)
	}
	if err := PutBack(p.w, b.ID); err != nil {
		t.Fatal(err)
	}
	p.same(root, want)
}

func TestChangedOriginalStaysInTheBasket(t *testing.T) {
	p := newPC(t)
	p.aged(filepath.Join(p.w.Home, "eski"))
	b, _ := p.freeze()
	folder, _ := p.w.find(b.ID)
	os.WriteFile(filepath.Join(folder, "0", "yangi.txt"), []byte("1"), 0o644)
	if err := Erase(p.w, b.ID, nil); err != ErrIce {
		t.Fatal(err)
	}
}

// Whatever happens while it is packed, the project is left as it was and nothing else remains.
func TestChangeWhileFreezing(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "eski")
	p.aged(root)
	c := p.coldOne()
	steps := int64(0)
	Freeze(p.w, c, func(_ string, n int64) { steps++ })
	for _, i := range Frozen(p.w) {
		Tidy(p.w)
		if _, err := Thaw(p.w, i, still); err != nil {
			t.Fatal(err)
		}
	}
	for _, at := range []int64{1, steps / 4, steps / 2, steps - 1} {
		k := int64(0)
		b, _, err := Freeze(p.w, c, func(string, int64) {
			if k++; k == at {
				os.WriteFile(filepath.Join(root, "package.json"), []byte(strings.Repeat("x", int(at)+20)), 0o644)
			}
		})
		if err == nil {
			t.Fatal("not noticed at", at, b)
		}
		if data, err := os.ReadFile(filepath.Join(root, "package.json")); err != nil || len(data) != int(at)+20 {
			t.Fatal("the change is lost", err)
		}
		if len(Frozen(p.w)) != 0 {
			t.Fatal("ice left")
		}
	}
}

// The app may be cut off at any step: a panic leaves the disk as a power cut would.
func TestCutOff(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "eski")
	want := p.aged(root)
	c := p.coldOne()
	cut := func(at int, do func(Progress)) (reached bool) {
		defer func() { reached = recover() != nil }()
		n := 0
		do(func(string, int64) {
			if n++; n == at {
				panic("cut")
			}
		})
		return
	}
	for _, at := range []int{1, 5, 20, 100, 300} {
		if !cut(at, func(pr Progress) { Freeze(p.w, c, pr) }) {
			break
		}
		p.same(root, want)
		Tidy(p.w)
		if list, _ := List(filepath.Join(p.w.Home, freezerName)); len(list) != 0 || len(Waiting(p.w)) != 0 {
			t.Fatal("not tidied", at, list)
		}
	}
	if there(root) {
		p.freeze()
	}
	i := Frozen(p.w)[0]
	for _, b := range Waiting(p.w) {
		if err := Erase(p.w, b.ID, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, at := range []int{1, 5, 100, 300} {
		if !cut(at, func(pr Progress) { Thaw(p.w, i, pr) }) {
			break
		}
		Tidy(p.w)
		if list, _ := List(p.w.Home); len(Frozen(p.w)) != 1 || there(root) {
			t.Fatal("ice lost", at, list)
		} else {
			for _, e := range list {
				if strings.HasPrefix(e.Name, thawPrefix) {
					t.Fatal("not tidied", e.Name)
				}
			}
		}
	}
	if !there(root) {
		if _, err := Thaw(p.w, i, still); err != nil {
			t.Fatal(err)
		}
	}
	p.same(root, want)
}

func TestThawReplacesNothing(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "eski")
	want := p.aged(root)
	b, _ := p.freeze()
	os.MkdirAll(root, 0o755)
	os.WriteFile(filepath.Join(root, "boshqa"), []byte("1"), 0o644)
	i := Frozen(p.w)[0]
	if _, err := Retire(p.w, i, still); !i.Back || err != ErrNotSame {
		t.Fatal(err)
	}
	at, err := Thaw(p.w, i, still)
	if err != nil || at != root+" 2" || !there(filepath.Join(root, "boshqa")) {
		t.Fatal(at, err)
	}
	p.same(at, want)
	// The zip is gone on purpose and the project is back, so the old original is an ordinary thing of the basket.
	if err := Erase(p.w, b.ID, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPutBackThenRetire(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "eski")
	want := p.aged(root)
	b, _ := p.freeze()
	if err := PutBack(p.w, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := Retire(p.w, Frozen(p.w)[0], still); err != nil || len(Frozen(p.w)) != 0 {
		t.Fatal(err)
	}
	p.same(root, want)
}

func TestWhatIsNotFrozen(t *testing.T) {
	p := newPC(t)
	big := func(path string, days float64) { p.put(path, 60*mb, days) }
	sign := func(path string) { p.put(path, 10, 100) }
	home := p.w.Home
	big(filepath.Join(home, "yangi", "a"), 3)
	os.WriteFile(filepath.Join(home, "yangi", "go.mod"), nil, 0o644)
	big(filepath.Join(home, "oyin", "a"), 100)
	sign(filepath.Join(home, "oyin", "package.json"))
	sign(filepath.Join(home, "oyin", "Oyin.exe"))
	big(filepath.Join(p.w.Drive, "Program Files", "x", "a"), 100)
	sign(filepath.Join(p.w.Drive, "Program Files", "x", "package.json"))
	big(filepath.Join(home, ".vscode", "x", "a"), 100)
	sign(filepath.Join(home, ".vscode", "x", "package.json"))
	big(filepath.Join(home, "Documents", "a"), 100)
	sign(filepath.Join(home, "Documents", "requirements.txt"))
	if l := Projects(p.w, still); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	big(filepath.Join(home, "nusxali", "a"), 100)
	sign(filepath.Join(home, "nusxali", "go.mod"))
	sign(filepath.Join(home, "nusxali", ".git", "worktrees", "w", "HEAD"))
	if l := Projects(p.w, still); len(l) != 1 || l[0].Why != ErrWorktree.Error() {
		t.Fatalf("%+v", l)
	}
	c := Projects(p.w, still)[0]
	if _, _, err := Freeze(p.w, c, still); err != ErrWorktree || !there(c.Path) {
		t.Fatal(err)
	}
	c.Path = filepath.Join(p.w.Local, "Google")
	if _, _, err := Freeze(p.w, c, still); err != ErrOutside {
		t.Fatal(err)
	}
}

func TestLinksAreNotFrozen(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "eski")
	p.aged(root)
	if os.Symlink(filepath.Join(root, "img"), filepath.Join(root, "havola")) != nil {
		t.Skip("no links here")
	}
	p.age(filepath.Join(root), 100)
	if l := Projects(p.w, still); len(l) > 0 && l[0].Why == "" {
		t.Fatalf("%+v", l)
	}
	if _, _, err := Freeze(p.w, Cold{Path: root, Size: mb}, still); err != ErrLinks {
		t.Fatal(err)
	}
}

// Somebody else's zip put in the freezer must not write outside the project.
func TestForeignIce(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "eski")
	p.aged(root)
	_, i := p.freeze()
	for _, bad := range []string{"../../x", "a/../../x", "C:/x", "a\\..\\x", "/x"} {
		f, _ := os.Create(i.File())
		z := zip.NewWriter(f)
		w, _ := z.Create("eski/" + bad)
		w.Write(nil)
		w, _ = z.Create(iceList)
		w.Write([]byte(`{"ice":{"name":"eski","from":` + quote(root) + `},"files":[{"path":` + quote(bad) + `}]}`))
		z.Close()
		f.Close()
		if _, err := Thaw(p.w, i, still); err == nil || there(root) {
			t.Fatal(bad)
		}
	}
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"` }

func TestFreezerIsClosedToCleaning(t *testing.T) {
	p := newPC(t)
	f := p.put(filepath.Join(p.w.Home, freezerName, "a", iceFile), 200*mb, 400)
	for _, it := range Scan(p.w, nil) {
		if Same(it.Path, f) {
			t.Fatal("offered as a large file")
		}
	}
	if _, ok := p.w.copyRoot(f); ok {
		t.Fatal("offered as a copy")
	}
}
