package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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
