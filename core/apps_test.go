package core

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func (p *pc) installs(list ...App) {
	p.w.Installed = func() ([]App, bool) { return list, true }
}

func (p *pc) left(a App) string {
	p.Helper()
	items, err := Leftovers(p.w, a)
	if err != nil {
		p.Fatal(err)
	}
	var out []string
	for _, it := range items {
		out = append(out, filepath.ToSlash(strings.TrimPrefix(it.Path, filepath.Join(p.w.Home, "AppData")+string(filepath.Separator))))
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func TestNamesOfOneProgramAreTheSame(t *testing.T) {
	for in, want := range map[string]string{
		"Foo Bar 2.10.1 (x64)": "foobar", "foo-bar": "foobar", "7-Zip 24.08 (x64 edition)": "7zip", "Notepad++ (64-bit x64)": "notepad++",
		"PyCharm2024.1": "pycharm", "Blender": "blender", "Дуолинго 1.0": "дуолинго", "1.2.3": "123", "Zoom Workplace (64-bit)": "zoomworkplace",
	} {
		if got := plain(in); got != want {
			t.Errorf("%q: %q, not %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"JetBrains s.r.o.": "jetbrains", "Google LLC": "google", "Discord Inc.": "discord", "Foo Co., Ltd.": "foo"} {
		if got := (App{Publisher: in}).vendor(); got != want {
			t.Errorf("%q: %q, not %q", in, got, want)
		}
	}
}

func TestOnlyFoldersOfTheProgramAreLeftovers(t *testing.T) {
	p := newPC(t)
	low := filepath.Join(p.w.Home, "AppData", "LocalLow")
	for _, f := range []string{
		filepath.Join(p.w.Local, "Slack", "x"), filepath.Join(p.w.Roaming, "slack", "x"), filepath.Join(p.w.Local, "slack-updater", "x"), filepath.Join(p.w.Local, "Programs", "slack", "x"),
		filepath.Join(low, "Slack Technologies", "Slack", "x"),
		// Not of it.
		filepath.Join(p.w.Local, "Slackware", "x"), filepath.Join(p.w.Local, "Microsoft", "Slack", "x"), filepath.Join(low, "Slack Technologies", "Other", "x"),
		filepath.Join(p.w.Home, "Documents", "Slack", "x"), filepath.Join(p.w.Local, "Deep", "Down", "Slack", "x"), filepath.Join(p.w.Local, "Chinni", "x"),
	} {
		p.put(f, 1000, 1)
	}
	p.installs(App{ID: "men:other", Name: "Something"})
	a := App{ID: "men:slack", Name: "Slack 4.41 (x64)", Publisher: "Slack Technologies Inc."}
	if got, want := p.left(a), "Local/Programs/slack Local/Slack Local/slack-updater LocalLow/Slack Technologies/Slack Roaming/slack"; got != want {
		t.Fatalf("%s", got)
	}
}

func TestWhatOtherProgramsUseIsNoLeftover(t *testing.T) {
	p := newPC(t)
	p.put(filepath.Join(p.w.Roaming, "Zoom", "x"), 1000, 1)
	p.put(filepath.Join(p.w.Local, "JetBrains", "PyCharm2023.3", "x"), 1000, 1)
	p.put(filepath.Join(p.w.Local, "Acme", "Paint", "x"), 1000, 1)
	p.put(filepath.Join(p.w.Local, "Tool", "x"), 1000, 1)
	zoom := App{ID: "men:z1", Name: "Zoom", Publisher: "Zoom"}
	pycharm := App{ID: "pc:p1", Name: "JetBrains PyCharm 2023.3", Publisher: "JetBrains s.r.o."}
	acme := App{ID: "pc:a", Name: "Acme", Publisher: "Acme Ltd"}

	// Alone they are found.
	p.installs()
	if got := p.left(zoom) + p.left(pycharm) + p.left(acme); got != "Roaming/ZoomLocal/JetBrains/PyCharm2023.3Local/Acme" {
		t.Fatal(got)
	}
	// A second program by the same name, a newer version, another program of the same maker, one that lives inside.
	p.installs(App{ID: "pc:z2", Name: "Zoom (64-bit)"}, App{ID: "pc:p2", Name: "PyCharm 2024.1", Publisher: "JetBrains s.r.o."}, App{ID: "pc:b", Name: "Paint", Publisher: "Acme Ltd"},
		App{ID: "pc:t", Name: "Else", Folder: filepath.Join(p.w.Local, "Tool", "bin2")})
	if got := p.left(zoom) + p.left(pycharm) + p.left(acme) + p.left(App{ID: "pc:x", Name: "Tool"}) + p.left(App{ID: "pc:x", Name: "Toolbox", Folder: `Tool`}); got != "" {
		t.Fatal(got)
	}
}

func TestSharedNamesAreNeverLeftovers(t *testing.T) {
	p := newPC(t)
	p.installs()
	for _, n := range []string{"Microsoft", "Google", "Temp", "Packages", "Programs", "npm", "Python", "Windows", "Mozilla", "Android"} {
		p.put(filepath.Join(p.w.Local, n, "x"), 1000, 1)
		if got := p.left(App{ID: "pc:x", Name: n, Publisher: n + " Inc.", Folder: filepath.Join(p.w.Local, n), Icon: n + ".exe"}); got != "" {
			t.Error(got)
		}
	}
	p.put(filepath.Join(p.w.Local, "Microsoft", "Credentials", "x"), 1000, 1)
	if got := p.left(App{ID: "pc:x", Name: "Microsoft Credentials", Publisher: "Microsoft Corporation"}); got != "" {
		t.Error(got)
	}
}

func TestLeftoversGoToTheBasketAndBack(t *testing.T) {
	p := newPC(t)
	f := p.put(filepath.Join(p.w.Roaming, "Slack", "x"), 1000, 1)
	a := App{ID: "men:slack", Name: "Slack", Icon: `"C:\x\slack.exe",0`}
	p.installs(a)
	if _, err := Leftovers(p.w, a); err != ErrInstalled {
		t.Fatal(err)
	}
	p.installs()
	items, err := Leftovers(p.w, a)
	if err != nil || len(items) != 1 || !items[0].Ticked {
		t.Fatal(items, err)
	}
	stays := func(want error) {
		t.Helper()
		if _, err := MoveAway(p.w, items[0]); err != want || !Exists(f) {
			t.Fatal(err)
		}
	}
	// Installed again since, the list cannot be read, open, somebody else's by now.
	p.installs(a)
	stays(ErrInstalled)
	p.w.Installed = func() ([]App, bool) { return nil, false }
	stays(ErrNoApps)
	p.installs(App{ID: "pc:2", Name: "slack"})
	stays(ErrOutside)
	p.installs()
	p.open["slack.exe"] = true
	stays(ErrOpen)
	delete(p.open, "slack.exe")
	b, err := MoveAway(p.w, items[0])
	if err != nil || Exists(f) || b.Name != "Slack qoldiği" {
		t.Fatal(b, err)
	}
	if err := PutBack(p.w, b.ID); err != nil || !Exists(f) {
		t.Fatal(err)
	}
	// Another path under the same row is refused.
	other := p.put(filepath.Join(p.w.Roaming, "Else", "x"), 1000, 1)
	bad := items[0]
	bad.Pieces = []Piece{{Path: filepath.Dir(other)}}
	if _, err := MoveAway(p.w, bad); err != ErrOutside || !Exists(other) {
		t.Fatal(err)
	}
}

func TestBrowserProfileIsNotTickedAndLinksAreNotOffered(t *testing.T) {
	p := newPC(t)
	p.installs()
	p.put(filepath.Join(p.w.Local, "Vivaldi", "User Data", "x"), 1000, 1)
	a := App{ID: "men:v", Name: "Vivaldi"}
	items, _ := Leftovers(p.w, a)
	if len(items) != 1 || items[0].Ticked {
		t.Fatal(items)
	}
	if os.Symlink(p.w.Home, filepath.Join(p.w.Roaming, "Vivaldi")) == nil {
		if items, _ := Leftovers(p.w, a); len(items) != 1 {
			t.Fatal(items)
		}
	}
}

func TestOnlyPlainUninstallersAreStarted(t *testing.T) {
	dir := longName(t.TempDir())
	exe := filepath.Join(dir, "My App", "unins000.exe")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, nil, 0o755)
	id := "{0123ABCD-0123-0123-0123-0123456789AB}"
	for _, c := range []struct {
		a          App
		file, args string
	}{
		{App{Command: `"` + exe + `" /a /b`}, exe, "/a /b"},
		{App{Command: exe}, exe, ""},
		{App{Command: exe + " --x"}, exe, "--x"},
		{App{Command: "MsiExec.exe /I" + id}, "msiexec.exe", "/x " + id},
		{App{ID: "pc:" + id, MSI: true}, "msiexec.exe", "/x " + id},
		{App{Command: "MsiExec.exe /I"}, "", ""},
		{App{Command: "rundll32.exe a.dll,b"}, "", ""},
		{App{Command: `\\server\x\a.exe`}, "", ""},
		{App{Command: `"` + filepath.Join(dir, "gone.exe") + `"`}, "", ""},
		{App{Command: `cmd /c del x`}, "", ""},
		{App{Command: ""}, "", ""},
	} {
		file, args, ok := c.a.Uninstaller()
		if !ok {
			file, args = "", ""
		}
		if file != c.file || args != c.args {
			t.Errorf("%q: %q %q", c.a.Command, file, args)
		}
	}
}

func TestTheListTellsWhatOthersNeed(t *testing.T) {
	p := newPC(t)
	folder := filepath.Join(p.w.Drive, "Program Files", "Big")
	p.put(filepath.Join(folder, "x"), 3000, 1)
	p.installs(App{ID: "1", Name: "Microsoft Edge", Size: 1000}, App{ID: "2", Name: "Microsoft Visual C++ 2015-2022 Redistributable", Size: 500}, App{ID: "3", Name: "Edge Runner", Size: 2000},
		App{ID: "4", Name: "Big", Folder: folder}, App{ID: "5", Name: "Whole disk", Folder: filepath.VolumeName(folder) + string(filepath.Separator)})
	list, err := Apps(p.w, func(string, int64) {})
	got := ""
	for _, a := range list {
		got += a.ID
		if a.Shared {
			got += "!"
		}
	}
	if err != nil || got != "431!2!5" || list[0].Size != 3000 || list[4].Size != 0 {
		t.Fatal(got, list, err)
	}
}
