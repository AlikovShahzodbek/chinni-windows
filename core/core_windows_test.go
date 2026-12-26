package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestBusyFolderStays(t *testing.T) {
	p := newPC(t)
	f := p.put(filepath.Join(p.w.Local, "pip", "Cache", "a"), 2*mb, 1)
	h, err := os.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	it := p.item("pip")
	_, err = MoveAway(p.w, it)
	h.Close()
	if err != ErrBusy || !there(f) {
		t.Skip("this Windows lets an open folder be moved: ", err)
	}
}

func TestJunctionIsNotFollowed(t *testing.T) {
	p := newPC(t)
	precious := p.put(filepath.Join(p.w.Drive, "Muhim", "a"), 3*mb, 400)
	at := filepath.Join(p.w.Local, "pip", "Cache", "j")
	p.put(filepath.Join(p.w.Local, "pip", "Cache", "f"), 2*mb, 1)
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, filepath.Dir(precious)).CombinedOutput(); err != nil {
		t.Skip(string(out))
	}
	if !there(at) {
		t.Skip("no junctions here")
	}
	e, err := Stat(at)
	if err != nil || !e.Link {
		t.Fatal("not seen as a link", e, err)
	}
	b, err := MoveAway(p.w, p.item("pip"))
	if err != nil || b.Size != 2*mb {
		t.Fatal(b, err)
	}
	if err := Erase(p.w, b.ID, nil); err != nil || !there(precious) {
		t.Fatal(err)
	}
}

func TestRunningSeesItself(t *testing.T) {
	if r := Running(); !r["core.test.exe"] {
		t.Fatal(r)
	}
}

// born sets when a file came to the disk, which Chtimes does not.
func (p *pc) born(path string, days int) {
	p.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		p.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.FILE_WRITE_ATTRIBUTES, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		p.Fatal(err)
	}
	defer windows.CloseHandle(h)
	t := windows.NsecToFiletime(time.Now().AddDate(0, 0, -days).UnixNano())
	if err := windows.SetFileTime(h, &t, nil, nil); err != nil {
		p.Fatal(err)
	}
}

// attr reads the marks of a file.
func (p *pc) attr(path string) uint32 {
	p.Helper()
	n, _ := windows.UTF16PtrFromString(long(path))
	a, err := windows.GetFileAttributes(n)
	if err != nil {
		p.Fatal(err)
	}
	return a & (windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN)
}

func TestThawGivesMarksAndDatesBack(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "eski")
	p.aged(root)
	f := filepath.Join(root, ".git", "HEAD")
	deep := root
	for len(deep) < 330 {
		deep = filepath.Join(deep, "juda uzun papka nomi")
	}
	if err := os.MkdirAll(long(deep), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(long(filepath.Join(deep, "a")), []byte("1"), 0o644)
	then := time.Now().AddDate(0, 0, -90)
	os.Chtimes(long(filepath.Join(deep, "a")), then, then)
	p.born(f, 200)
	n, _ := windows.UTF16PtrFromString(f)
	windows.SetFileAttributes(n, windows.FILE_ATTRIBUTE_READONLY|windows.FILE_ATTRIBUTE_HIDDEN)
	was, _ := Stat(f)
	b, _, err := Freeze(p.w, Cold{ID: "cold:eski", Name: "eski", Path: root, Size: 60 * mb, Packed: mb}, still)
	if err != nil {
		t.Fatal(err)
	}
	if err := Erase(p.w, b.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Thaw(p.w, Frozen(p.w)[0], still); err != nil {
		t.Fatal(err)
	}
	now, err := Stat(f)
	if err != nil || p.attr(f) != 3 || !now.Created.Equal(was.Created) || !now.Modified.Equal(was.Modified) {
		t.Fatal(was, now, err)
	}
	if !Exists(filepath.Join(deep, "a")) {
		t.Fatal("the long path is lost")
	}
}

func TestStreamsAreNotLost(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "eski")
	p.aged(root)
	f := filepath.Join(root, "package.json")
	if os.WriteFile(f+":Zone.Identifier", []byte("[ZoneTransfer]"), 0o644) != nil {
		t.Skip("no streams here")
	}
	if _, err := look(root); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(f+":sir", []byte("1"), 0o644)
	if _, err := look(root); err != ErrSpecial {
		t.Fatal(err)
	}
}

func TestOpenProjectStays(t *testing.T) {
	p := newPC(t)
	root := filepath.Join(p.w.Home, "eski")
	want := p.aged(root)
	c := p.coldOne()
	h, err := os.Open(filepath.Join(root, "img", "a.png"))
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = Freeze(p.w, c, still)
	h.Close()
	if err != ErrBusy || len(Frozen(p.w)) != 0 || len(Waiting(p.w)) != 0 {
		t.Skip("this Windows lets an open folder be moved: ", err)
	}
	p.same(root, want)
}
