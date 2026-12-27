package core

import (
	"bytes"
	"crypto/sha256"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Copy is the place of files saved more than once. They are found by what is in them, never by their name.
const Copy = "copy"

const (
	copyFrom    = 1_000_000
	pictureFrom = 100_000
	setsMost    = 300
)

// CopySet is files with exactly the same contents. The first is the one best kept.
type CopySet struct {
	Size  int64  `json:"size"`
	Files []Item `json:"files"`
}

func kinds(list string) map[string]bool {
	m := map[string]bool{}
	for _, e := range strings.Fields(list) {
		m["."+e] = true
	}
	return m
}

var pictures = kinds("jpg jpeg png gif webp heic heif bmp tif tiff raw cr2 cr3 nef arw dng psd")

// Only what people save themselves. Two equal files of an unknown kind may both be needed by a program.
var ordinary = kinds("mp4 mov mkv avi wmv webm m4v 3gp mpg mpeg mp3 m4a wav flac ogg aac wma pdf doc docx xls xlsx ppt pptx odt ods odp rtf epub fb2 djvu zip rar 7z tar gz tgz iso img exe msi msix apk aab dmg")

// Folders of a disk that belong to Windows or to programs.
var systemFolders = map[string]bool{"windows": true, "windows.old": true, "program files": true, "program files (x86)": true, "programdata": true, "system volume information": true,
	"recovery": true, "windowsapps": true, "xboxgames": true, "steamapps": true, "steamlibrary": true, "epic games": true, "riot games": true, "msocache": true, "perflogs": true}

// A folder with one of these in it is somebody's project, where two equal files may be meant.
var projectSigns = map[string]bool{".git": true, ".hg": true, ".svn": true, "package.json": true, "projectsettings": true, "build.gradle": true, "build.gradle.kts": true, "settings.gradle": true,
	"go.mod": true, "cargo.toml": true, "pubspec.yaml": true, "composer.json": true, "pom.xml": true, "pyproject.toml": true, "requirements.txt": true, "cmakelists.txt": true}

func isProject(list []Entry) bool {
	for _, e := range list {
		n := strings.ToLower(e.Name)
		if projectSigns[n] || strings.HasSuffix(n, ".sln") || strings.HasSuffix(n, ".csproj") || strings.HasSuffix(n, ".uproject") {
			return true
		}
	}
	return false
}

// copyRoot tells which searched folder a path lies in: the home folder or a whole other disk.
func (w Workspace) copyRoot(path string) (root string, ok bool) {
	for _, r := range append([]string{w.Home}, w.Others...) {
		if names, in := below(path, r); in {
			for _, n := range names {
				if closed(n) || (r != w.Home && systemFolders[strings.ToLower(n)]) || strings.EqualFold(n, foreignBasket) {
					return "", false
				}
			}
			return r, true
		}
	}
	return "", false
}

type found struct {
	path     string
	size     int64
	modified time.Time
}

// ownFiles goes through what people save themselves, in the home folder and on the other disks. Projects are passed over.
func (w Workspace) ownFiles(progress Progress, seen func(path string, e Entry)) {
	var walk func(folder string, top bool)
	walk = func(folder string, top bool) {
		list, _ := List(folder)
		if !top && isProject(list) {
			return
		}
		progress(folder, 0)
		for _, e := range list {
			path := filepath.Join(folder, e.Name)
			if e.Link || e.Cloud || e.System {
				continue
			}
			if _, ok := w.copyRoot(path); !ok {
				continue
			}
			if e.Dir {
				walk(path, false)
				continue
			}
			seen(path, e)
		}
	}
	for _, r := range append([]string{w.Home}, w.Others...) {
		walk(r, true)
	}
}

// ScanCopies reads the person's folders on every disk. Nothing is changed.
func ScanCopies(w Workspace, progress Progress) []CopySet {
	if progress == nil {
		progress = func(string, int64) {}
	}
	bySize := map[int64][]found{}
	w.ownFiles(progress, func(path string, e Entry) {
		ext := strings.ToLower(filepath.Ext(e.Name))
		if (pictures[ext] && e.Size >= pictureFrom) || (ordinary[ext] && e.Size >= copyFrom) {
			bySize[e.Size] = append(bySize[e.Size], found{path, e.Size, e.Modified})
		}
	})

	var groups [][]found
	for _, g := range bySize {
		if len(g) > 1 {
			groups = append(groups, g)
		}
	}
	// Most files of equal size already differ in a few spots, so few are read whole.
	groups = regroup(groups, func(f found) (string, error) { return sample(f) })
	groups = regroup(groups, func(f found) (string, error) {
		progress(f.path, 0)
		return digest(f.path, func(n int64) { progress(f.path, n) })
	})

	out := []CopySet{}
	for _, g := range groups {
		sort.Slice(g, func(i, j int) bool { return better(w, g[i], g[j]) })
		s := CopySet{Size: g[0].size}
		for _, f := range g {
			var twins []Piece
			for _, t := range g {
				if t.path != f.path {
					twins = append(twins, Piece{Path: t.path, Size: t.size, Modified: t.modified})
				}
			}
			s.Files = append(s.Files, Item{ID: Copy + ":" + strings.ToLower(f.path), Section: Copy, Group: "Bir xil fayllar", Name: filepath.Base(f.path), Note: filepath.Dir(f.path),
				Size: f.size, LastUsed: f.modified, Verdict: Review, Path: f.path, Pieces: []Piece{{f.path, f.size, f.modified}}, place: Copy, twins: twins})
		}
		out = append(out, s)
	}
	freed := func(s CopySet) int64 { return s.Size * int64(len(s.Files)-1) }
	sort.Slice(out, func(i, j int) bool {
		if a, b := freed(out[i]), freed(out[j]); a != b {
			return a > b
		}
		return out[i].Files[0].ID < out[j].Files[0].ID
	})
	if len(out) > setsMost {
		out = out[:setsMost]
	}
	return out
}

// regroup splits every group by a key and keeps what still has a like. Two files are read at a time: more only makes a hard disk slower.
func regroup(groups [][]found, key func(found) (string, error)) [][]found {
	type job struct {
		group int
		file  found
	}
	jobs := make(chan job)
	split := make([]map[string][]found, len(groups))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				k, err := key(j.file)
				if err != nil {
					continue
				}
				mu.Lock()
				if split[j.group] == nil {
					split[j.group] = map[string][]found{}
				}
				split[j.group][k] = append(split[j.group][k], j.file)
				mu.Unlock()
			}
		}()
	}
	for i, g := range groups {
		for _, f := range g {
			jobs <- job{i, f}
		}
	}
	close(jobs)
	wg.Wait()
	var out [][]found
	for _, m := range split {
		for _, g := range m {
			if len(g) > 1 {
				out = append(out, g)
			}
		}
	}
	return out
}

func sample(f found) (string, error) {
	h, id, err := openRead(f.path)
	if err != nil {
		return "", err
	}
	defer h.Close()
	// A second name of one file frees nothing when it goes.
	if id.names != 1 {
		return "", ErrGuarded
	}
	const piece = 16 << 10
	sum, buf := sha256.New(), make([]byte, piece)
	for i := range int64(4) {
		n, err := h.ReadAt(buf, max(0, f.size-piece)*i/3)
		if err != nil && err != io.EOF {
			return "", err
		}
		sum.Write(buf[:n])
	}
	return string(sum.Sum(nil)), nil
}

func digest(path string, read func(int64)) (string, error) {
	h, _, err := openRead(path)
	if err != nil {
		return "", err
	}
	defer h.Close()
	sum, buf := sha256.New(), make([]byte, 1<<20)
	for {
		n, err := h.Read(buf)
		sum.Write(buf[:n])
		read(int64(n))
		if err == io.EOF {
			return string(sum.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

var copyName = regexp.MustCompile(`(?i)(\(\d+\)|\bcopy\b|копия|nusxa)`)

// better tells which of two equal files is the one to keep: in a folder of its own, with a name of its own, the older.
func better(w Workspace, a, b found) bool {
	loose := func(f found) int {
		n := 0
		names, _ := below(f.path, w.Home)
		if len(names) > 0 && (strings.EqualFold(names[0], "Downloads") || strings.EqualFold(names[0], "Desktop")) {
			n += 2
		}
		if copyName.MatchString(filepath.Base(f.path)) {
			n++
		}
		return n
	}
	if x, y := loose(a), loose(b); x != y {
		return x < y
	}
	if !a.modified.Equal(b.modified) {
		return a.modified.Before(b.modified)
	}
	return a.path < b.path
}

// confirmCopy lets a file go only while the same bytes lie somewhere else. So the last one never goes, whatever the list says.
func confirmCopy(w Workspace, it Item, p Piece) error {
	h, id, err := openRead(p.Path)
	if err != nil {
		return ErrBusy
	}
	defer h.Close()
	if id.names != 1 {
		return ErrGuarded
	}
	for _, t := range it.twins {
		if checkCopy(w, t) != nil {
			continue
		}
		if sameBytes(h, id, t) {
			return nil
		}
	}
	return ErrLast
}

// checkCopy looks at one file of a set: where it lies, and whether it has changed since the scan.
func checkCopy(w Workspace, p Piece) error {
	root, ok := w.copyRoot(p.Path)
	if !ok {
		return ErrOutside
	}
	if err := noLinks(root, p.Path); err != nil {
		return err
	}
	return unchanged(p)
}

func sameBytes(a io.ReaderAt, id fileID, t Piece) bool {
	b, other, err := openRead(t.Path)
	if err != nil {
		return false
	}
	defer b.Close()
	if other == id {
		return false
	}
	x, y := make([]byte, 1<<20), make([]byte, 1<<20)
	for at := int64(0); ; {
		n, e1 := a.ReadAt(x, at)
		m, e2 := b.ReadAt(y, at)
		if n != m || !bytes.Equal(x[:n], y[:m]) || (e1 != nil && e1 != io.EOF) || (e2 != nil && e2 != io.EOF) {
			return false
		}
		at += int64(n)
		if e1 == io.EOF || e2 == io.EOF {
			return e1 == e2 && at == t.Size
		}
	}
}
