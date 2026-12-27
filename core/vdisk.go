package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Squeezing is in front of the disk when the app is asked to shrink it.
const Squeezing = "siq:"

const diskFrom = 200_000_000

var (
	ErrDocker  = errors.New("Docker Desktop hali yopilmadi. Soat yonidagi belgisidan “Quit Docker Desktop”ni bosib, qayta urinib köring")
	ErrLinux   = errors.New("Linux hali işlayapti. Uning oynalarini yopib, qayta urinib köring")
	ErrSparse  = errors.New("Bu disk Windowsda siyrak yoki siqilgan qilib qöyilgan, uni bu yöl bilan kiçraytirib bölmaydi")
	ErrSqueeze = errors.New("Windows diskni kiçraytira olmadi. Içidagi fayllar joyida")
)

// Virtual is the disk of a Linux system or of Docker. Its file grows with what is put in, but never shrinks by itself.
type Virtual struct {
	ID   string
	Name string
	// Distro is what WSL calls the system.
	Distro string
	Docker bool
	Files  []string
	Size   int64
}

// distro is one system as WSL has registered it.
type distro struct{ name, folder, file string }

var plainDistro = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._ -]*$`)

// Virtuals finds them. Nothing is changed.
func Virtuals(w Workspace) []Virtual {
	docker := Virtual{ID: "docker", Name: "Docker diski", Distro: "docker-desktop", Docker: true}
	add := func(v *Virtual, path string) {
		for _, f := range v.Files {
			if Same(f, path) {
				return
			}
		}
		if e, err := Stat(path); err == nil && !e.Dir && !e.Link && strings.EqualFold(filepath.Ext(path), ".vhdx") {
			v.Files = append(v.Files, path)
			v.Size += e.Size
		}
	}
	roots := []string{filepath.Join(w.Local, "Docker", "wsl")}
	if d := dockerFolder(w); d != "" {
		roots = append(roots, d, filepath.Join(d, "DockerDesktopWSL"))
	}
	for _, r := range roots {
		// The first is of today's Docker, the second of the older.
		add(&docker, filepath.Join(r, "disk", "docker_data.vhdx"))
		add(&docker, filepath.Join(r, "data", "ext4.vhdx"))
	}
	var out []Virtual
	for _, d := range w.distros() {
		file := filepath.Join(strings.TrimPrefix(d.folder, `\\?\`), d.file)
		if strings.HasPrefix(strings.ToLower(d.name), "docker-desktop") {
			add(&docker, file)
			continue
		}
		if !plainDistro.MatchString(d.name) {
			continue
		}
		v := Virtual{ID: "wsl:" + d.name, Name: "Linux diski: " + d.name, Distro: d.name}
		if add(&v, file); v.Size >= diskFrom {
			out = append(out, v)
		}
	}
	if docker.Size >= diskFrom {
		out = append([]Virtual{docker}, out...)
	}
	return out
}

// dockerFolder is where the person has moved the disk of Docker to, if they have.
func dockerFolder(w Workspace) string {
	for _, name := range []string{"settings-store.json", "settings.json"} {
		data, err := os.ReadFile(filepath.Join(w.Roaming, "Docker", name))
		var all map[string]any
		if err != nil || json.Unmarshal(data, &all) != nil {
			continue
		}
		for k, v := range all {
			if s, ok := v.(string); ok && strings.EqualFold(k, "CustomWslDistroDir") && filepath.IsAbs(s) {
				return s
			}
		}
	}
	return ""
}

func (w Workspace) distros() []distro {
	if w.Distros == nil {
		return nil
	}
	return w.Distros()
}

func dockerRuns(running map[string]bool) bool {
	return running["docker desktop.exe"] || running["com.docker.backend.exe"]
}

// Squeeze gives the empty room inside such a disk back to Windows. The files in it are not touched: only blocks that
// the system inside has itself given up go. Everything of Linux and Docker is stopped first. thorough is false when Docker
// was not running, so that it could not be asked what it no longer needs.
func Squeeze(w Workspace, id string, note func(path string, share float64)) (freed int64, thorough bool, err error) {
	var v *Virtual
	for _, x := range Virtuals(w) {
		if x.ID == id {
			v = &x
			break
		}
	}
	if v == nil {
		return 0, false, ErrMissing
	}
	for _, f := range v.Files {
		if dense(f) {
			return 0, false, ErrSparse
		}
	}
	thorough = true
	running := w.Running()
	if running == nil {
		return 0, false, ErrUnknown
	}
	docker := dockerRuns(running)
	note(v.Name, 0)
	if !v.Docker || docker {
		trim(v.Distro)
	} else {
		thorough = false
	}
	if docker {
		stopDocker()
		if !waitFor(2*time.Minute, func() bool { r := w.Running(); return r != nil && !dockerRuns(r) }) {
			return 0, false, ErrDocker
		}
	}
	stopLinux()
	for _, f := range v.Files {
		if !waitFor(40*time.Second, func() bool { return alone(f) }) {
			return 0, false, ErrLinux
		}
	}
	var done int64
	for _, f := range v.Files {
		before, err := Stat(f)
		if err != nil {
			return freed, thorough, ErrMissing
		}
		if err := compact(f, func(share float64) { note(f, (float64(done)+share*float64(before.Size))/float64(v.Size)) }); err != nil {
			return freed, thorough, err
		}
		done += before.Size
		if after, err := Stat(f); err == nil {
			freed += max(0, before.Size-after.Size)
		}
	}
	return freed, thorough, nil
}

func waitFor(most time.Duration, done func() bool) bool {
	for end := time.Now().Add(most); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		if done() {
			return true
		}
	}
	return done()
}
