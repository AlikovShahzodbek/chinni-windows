package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreOfWindowsIsCountedOnce(t *testing.T) {
	p := newPC(t)
	for range 20 {
		os.RemoveAll(filepath.Join(p.w.Drive, "Windows"))
		used := p.put(filepath.Join(p.w.Drive, "Windows", "System32", "a.dll"), 30*mb, 5)
		p.put(filepath.Join(p.w.Drive, "Windows", "WinSxS", "eski", "b.dll"), 12*mb, 5)
		if err := os.Link(used, filepath.Join(p.w.Drive, "Windows", "WinSxS", "a.dll")); err != nil {
			t.Skip(err)
		}
		// Two names outside the store are still two rows: which of them is the spare one, nobody can tell.
		tree, r := Survey(p.w, false, nil, nil)
		win := tree.At([]string{"Windows"})
		if win == nil || win.Size != 42*mb || tree.Size != 42*mb || r.Sizes["windows"] != 42*mb {
			t.Fatalf("%+v %+v %v", tree, win, r.Sizes)
		}
		if a, b := tree.At([]string{"Windows", "System32"}), tree.At([]string{"Windows", "WinSxS"}); a.Size != 30*mb || b == nil || b.Size != 12*mb {
			t.Fatalf("%+v %+v", a, b)
		}
	}
}

func TestNewWayOfCountingIsNotAChange(t *testing.T) {
	now := time.Now()
	d := Diary{Days: map[string]*Page{}, Owners: map[string]Owner{}, Last: &Reading{When: now.AddDate(0, 0, -1), Sizes: map[string]int64{"windows": 40e9, "npm": 1e9}}}
	d.Note(Reading{Way: 1, When: now, Sizes: map[string]int64{"windows": 25e9, "npm": 2e9}})
	page := d.Days[now.Format(dateForm)]
	if page == nil || page.Changes["windows"] != 0 || page.Changes["npm"] != 1e9 || d.Last.Sizes["windows"] != 25e9 {
		t.Fatalf("%+v %+v", page, d.Last)
	}
	d.Note(Reading{Way: 1, When: now.AddDate(0, 0, 1), Sizes: map[string]int64{"windows": 26e9, "npm": 2e9}})
	if d.Days[now.AddDate(0, 0, 1).Format(dateForm)].Changes["windows"] != 1e9 {
		t.Fatal("later changes are lost")
	}
}
