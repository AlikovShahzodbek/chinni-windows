package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDisksOfLinuxAndDocker(t *testing.T) {
	w := Sandbox(t.TempDir())
	put := func(size int64, names ...string) string {
		p := filepath.Join(names...)
		os.MkdirAll(filepath.Dir(p), 0o755)
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		// Written for real: a file of holes takes no room.
		for range size / 1_000_000 {
			f.Write(make([]byte, 1_000_000))
		}
		f.Close()
		return p
	}
	elsewhere := filepath.Join(w.Drive, "joy")
	data := put(210e6, elsewhere, "DockerDesktopWSL", "disk", "docker_data.vhdx")
	main := put(5e6, w.Local, "Docker", "wsl", "main", "ext4.vhdx")
	ubuntu := put(220e6, w.Drive, "ubuntu", "ext4.vhdx")
	put(9e6, w.Drive, "small", "ext4.vhdx")
	os.MkdirAll(filepath.Join(w.Roaming, "Docker"), 0o755)
	os.WriteFile(filepath.Join(w.Roaming, "Docker", "settings-store.json"), []byte(`{"CustomWslDistroDir":"`+strings.ReplaceAll(elsewhere, `\`, `\\`)+`"}`), 0o600)
	w.Distros = func() []distro {
		return []distro{{"docker-desktop", filepath.Dir(main), "ext4.vhdx"}, {"Ubuntu", filepath.Dir(ubuntu), "ext4.vhdx"}, {"small", filepath.Join(w.Drive, "small"), "ext4.vhdx"}, {"--evil", filepath.Dir(ubuntu), "ext4.vhdx"}}
	}
	v := Virtuals(w)
	if len(v) != 2 || v[0].ID != "docker" || len(v[0].Files) != 2 || v[0].Files[0] != data || v[1].ID != "wsl:Ubuntu" {
		t.Fatalf("%+v", v)
	}
	if runtime.GOOS == "windows" {
		// There it wants a true disk, which scripts/smoke.ps1 brings.
		return
	}
	open := map[string]bool{}
	w.Running = func() map[string]bool { return open }
	freed, thorough, err := Squeeze(w, "wsl:Ubuntu", func(string, float64) {})
	if err != nil || !thorough || freed < 100e6 {
		t.Fatal(freed, thorough, err)
	}
	// Docker that is closed cannot be asked what it no longer needs.
	last := 0.0
	freed, thorough, err = Squeeze(w, "docker", func(_ string, share float64) {
		if share < last || share > 1 {
			t.Error(share)
		}
		last = share
	})
	if err != nil || thorough || freed < 100e6 {
		t.Fatal(freed, thorough, err)
	}
	if _, _, err := Squeeze(w, "wsl:nope", func(string, float64) {}); err != ErrMissing {
		t.Fatal(err)
	}
}
