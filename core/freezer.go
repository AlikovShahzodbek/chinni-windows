package core

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The freezer packs a project nobody has touched for long into one ordinary zip, which Explorer opens without this app.
// The packed copy ends up as the only one, so the order is strict: pack, read back and compare with the original byte by
// byte, see that the original has not changed, and only then move the original to the basket. Before the original is
// erased from there the zip is read once more. At every moment there is one whole copy under its own name.

const (
	// project and spare are places for Check: the original that has been frozen, and a zip whose original is back.
	project = "project"
	spare   = "spare"

	freezerName = "Chinni Muzlatgich"
	iceFile     = "loyiha.zip"
	iceNote     = "muz.json"
	iceList     = "muz-royxati.json"
	thawPrefix  = ".chinni-eritiş-"

	coldAfter  = 60 * day
	iceFrom    = 50_000_000
	iceWorth   = 0.9
	roomToWork = 300_000_000
)

var (
	ErrLinks    = errors.New("Içida havola (symlink yoki junction) bor, zip uni saqlay olmaydi")
	ErrSpecial  = errors.New("Içida zip saqlay olmaydigan fayl bor (şifrlangan, bulutdagi yoki tizim fayli)")
	ErrWorktree = errors.New("Git nusxalari (worktree) boşqa papkalarga boğlangan")
	ErrUnread   = errors.New("Içidagi bir faylni öqib bölmadi")
	ErrRoom     = errors.New("Siqiş uçun diskda joy yetmaydi")
	ErrIce      = errors.New("Muzdagi nusxa tekşiruvdan ötmadi, asliga tegilmadi")
	ErrNotSame  = errors.New("Papka muzdagi nusxadan farq qiladi")
)

// Fact is one file or folder of a project, as it has to be again after thawing.
type Fact struct {
	// Path begins inside the project and has / between the names.
	Path     string `json:"path"`
	Dir      bool   `json:"dir,omitempty"`
	Length   int64  `json:"length,omitempty"`
	Modified int64  `json:"modified"`
	Created  int64  `json:"created,omitempty"`
	Attr     uint32 `json:"attr,omitempty"`
	Sum      string `json:"sum,omitempty"`
}

// Ice is one frozen project.
type Ice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// From is where the project stood.
	From   string    `json:"from"`
	Size   int64     `json:"size"`
	Packed int64     `json:"packed"`
	Files  int       `json:"files"`
	When   time.Time `json:"when"`
	// Back: something stands at its old place again.
	Back bool `json:"back"`

	folder string
}

// File is the zip itself.
func (i Ice) File() string { return filepath.Join(i.folder, iceFile) }

// Cold is a project that could be frozen.
type Cold struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Packed   int64     `json:"packed"`
	LastUsed time.Time `json:"lastUsed"`
	// Why it cannot be, when it cannot.
	Why string `json:"why,omitempty"`
}

// freezers are the folders with the frozen projects, one on every disk, where the person can see them.
func (w Workspace) freezers() []string {
	out := []string{filepath.Join(w.Home, freezerName)}
	for _, d := range w.Others {
		out = append(out, filepath.Join(d, freezerName))
	}
	return out
}

func (w Workspace) freezerFor(path string) string {
	for _, d := range w.Others {
		if Inside(path, d) {
			return filepath.Join(d, freezerName)
		}
	}
	return w.freezers()[0]
}

// inFreezer tells whether it is exactly one block of ice.
func (w Workspace) inFreezer(path string) (base string, ok bool) {
	for _, f := range w.freezers() {
		if names, in := below(path, f); in && len(names) == 1 {
			return f, true
		}
	}
	return "", false
}

// projectRoot tells where a project may stand: in the home folder, on another disk, or on the disk of Windows outside the folders of Windows and of programs.
func (w Workspace) projectRoot(path string) (root string, ok bool) {
	for _, r := range append(append([]string{w.Home}, w.Others...), w.Drive) {
		names, in := below(path, r)
		if !in {
			continue
		}
		for _, n := range names {
			if closed(n) || strings.EqualFold(n, foreignBasket) || (r != w.Home && systemFolders[strings.ToLower(n)]) || (r == w.Drive && strings.EqualFold(n, "Users")) {
				return "", false
			}
		}
		return r, true
	}
	return "", false
}

// Projects lists what nobody has touched for two months. Nothing is changed.
func Projects(w Workspace, progress Progress) []Cold {
	out := []Cold{}
	var borrowed []string
	var walk func(folder string, depth int)
	walk = func(folder string, depth int) {
		progress(folder, 0)
		list, err := List(folder)
		if err != nil || depth > 7 {
			return
		}
		if depth > 0 && isProject(list) && !isProgram(list) && !w.isPersonal(folder) {
			if data, err := os.ReadFile(filepath.Join(folder, ".git", "objects", "info", "alternates")); err == nil {
				for _, l := range strings.Split(string(data), "\n") {
					if l = strings.TrimSpace(l); l != "" {
						borrowed = append(borrowed, filepath.Clean(filepath.FromSlash(l)))
					}
				}
			}
			if c, ok := w.cold(folder, progress); ok {
				out = append(out, c)
			}
			return
		}
		for _, e := range list {
			next := filepath.Join(folder, e.Name)
			if !e.Dir || e.Link || e.Cloud || e.System {
				continue
			}
			if _, ok := w.projectRoot(next); ok {
				walk(next, depth+1)
			}
		}
	}
	seen := map[string]bool{}
	for _, r := range append(append([]string{w.Home}, w.Others...), w.Drive) {
		if !seen[strings.ToLower(r)] {
			seen[strings.ToLower(r)] = true
			walk(r, 0)
		}
	}
	for i := range out {
		for _, b := range borrowed {
			if Inside(b, out[i].Path) {
				out[i].Why = "Boşqa loyihaning git tarixi şunga tayanadi"
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Why == "") != (out[j].Why == "") {
			return out[i].Why == ""
		}
		return out[i].Size-out[i].Packed > out[j].Size-out[j].Packed
	})
	return out
}

// isProgram: a finished program or game may carry the files of a project too. One with its history is a project all the same.
func isProgram(list []Entry) bool {
	program := false
	for _, e := range list {
		n := strings.ToLower(e.Name)
		if n == ".git" || n == ".hg" || n == ".svn" {
			return false
		}
		program = program || (!e.Dir && strings.HasSuffix(n, ".exe"))
	}
	return program
}

// isPersonal: Documents and the like hold much more than one project, whatever lies in them.
func (w Workspace) isPersonal(folder string) bool {
	names, in := below(folder, w.Home)
	return in && len(names) == 1 && personal[strings.ToLower(names[0])]
}

var personal = map[string]bool{"documents": true, "desktop": true, "downloads": true, "pictures": true, "videos": true, "music": true, "saved games": true, "favorites": true, "contacts": true, "links": true, "searches": true}

func (w Workspace) cold(folder string, progress Progress) (Cold, bool) {
	m, err := MeasureTree(folder)
	if err != nil || m.Size < iceFrom || time.Since(m.Newest) < coldAfter {
		return Cold{}, false
	}
	c := Cold{ID: "cold:" + strings.ToLower(folder), Name: filepath.Base(folder), Path: folder, Size: m.Size, LastUsed: m.Newest}
	facts, err := look(folder)
	if err == nil {
		c.Packed, err = guess(folder, facts)
	}
	if err != nil {
		c.Why = err.Error()
	} else if float64(c.Packed) > iceWorth*float64(c.Size) {
		return Cold{}, false
	}
	progress(folder, m.Size)
	return c, true
}

// look writes down everything in a project, and refuses it whole if a zip could not give some of it back.
func look(folder string) ([]Fact, error) {
	if list, err := List(filepath.Join(folder, ".git", "worktrees")); err == nil && len(list) > 0 {
		return nil, ErrWorktree
	}
	if e, err := Stat(filepath.Join(folder, ".git")); err == nil && !e.Dir {
		return nil, ErrWorktree
	}
	var out []Fact
	same := map[string]bool{}
	var walk func(folder, rel string) error
	walk = func(folder, rel string) error {
		list, err := List(folder)
		if err != nil {
			return ErrUnread
		}
		for _, e := range list {
			at := path.Join(rel, e.Name)
			full := filepath.Join(folder, e.Name)
			switch low := strings.ToLower(at); {
			case e.Link:
				return ErrLinks
			case e.Cloud, e.System, e.Sealed, same[low], !goodName(e.Name), hasStreams(full):
				return ErrSpecial
			default:
				same[low] = true
			}
			f := Fact{Path: at, Dir: e.Dir, Modified: e.Modified.UnixNano(), Created: e.Created.UnixNano(), Attr: e.Attr}
			if !e.Dir {
				f.Length = e.Length
			}
			out = append(out, f)
			if e.Dir {
				if err := walk(full, at); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(folder, ""); err != nil {
		return nil, err
	}
	return out, nil
}

// goodName is a name that stays one name wherever the zip is opened.
func goodName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, "\\/:*?\"<>|\x00\uFFFD") && strings.TrimRight(n, ". ") == n
}

// alike tells whether a folder is still what was written down: every name, length and time, and nothing more.
func alike(a, b []Fact) bool {
	if len(a) != len(b) {
		return false
	}
	was := make(map[string]Fact, len(a))
	for _, f := range a {
		was[f.Path] = f
	}
	for _, f := range b {
		o, ok := was[f.Path]
		if !ok || o.Dir != f.Dir || o.Length != f.Length || (!f.Dir && o.Modified/1000 != f.Modified/1000) {
			return false
		}
	}
	return true
}

// Already packed by their own kind; another pass only takes time.
var packed = kinds("zip rar 7z gz tgz bz2 xz zst br png jpg jpeg webp gif mp4 mov mkv webm mp3 m4a aac ogg woff woff2 docx xlsx pptx jar aar apk aab nupkg whl")

// guess packs a hundred small samples to tell what the whole would take.
func guess(folder string, facts []Fact) (int64, error) {
	const pieces, piece = 96, 64 << 10
	var total int64
	for _, f := range facts {
		total += f.Length
	}
	if total == 0 {
		return 0, nil
	}
	var out bytes.Buffer
	z, _ := flate.NewWriter(&out, flate.DefaultCompression)
	var in, at int64
	next, step := total/pieces/2, max(1, total/pieces)
	buf := make([]byte, piece)
	for _, f := range facts {
		for ; f.Length > 0 && next < at+f.Length; next += step {
			h, _, err := openRead(filepath.Join(folder, filepath.FromSlash(f.Path)))
			if err != nil {
				return 0, ErrUnread
			}
			n, err := h.ReadAt(buf, max(0, min(next-at, f.Length-piece)))
			h.Close()
			if err != nil && err != io.EOF {
				return 0, ErrUnread
			}
			z.Reset(&out)
			z.Write(buf[:n])
			z.Close()
			in += int64(n)
		}
		at += f.Length
	}
	return int64(float64(total)*float64(out.Len())/float64(max(1, in))) + int64(len(facts))*200, nil
}

func iceID(folder string) string { return "ice:" + strings.ToLower(folder) }

// Freeze packs one project and moves the original to the basket. On any error the original is where it was.
func Freeze(w Workspace, c Cold, progress Progress) (Bundle, Ice, error) {
	none := func(err error) (Bundle, Ice, error) { return Bundle{}, Ice{}, err }
	root, ok := w.projectRoot(c.Path)
	if !ok {
		return none(ErrOutside)
	}
	if err := noLinks(root, c.Path); err != nil {
		return none(err)
	}
	facts, err := look(c.Path)
	if err != nil {
		return none(err)
	}
	size := int64(0)
	for _, f := range facts {
		size += f.Length
	}
	freezer := w.freezerFor(c.Path)
	if _, free := Space(filepath.Dir(freezer)); free < c.Packed+c.Packed/4+roomToWork {
		return none(ErrRoom)
	}
	folder, err := newFolder(freezer, filepath.Base(c.Path))
	if err != nil {
		return none(ErrSave)
	}
	file := filepath.Join(folder, iceFile)
	// Only what this function itself has made is taken away again.
	undo := func(err error) (Bundle, Ice, error) {
		for _, n := range []string{iceFile + ".tmp", iceFile, iceNote} {
			_ = remove(filepath.Join(folder, n))
		}
		_ = remove(folder)
		return none(err)
	}
	ice := Ice{ID: iceID(folder), Name: filepath.Base(c.Path), From: c.Path, Size: size, Files: len(facts), When: time.Now(), folder: folder}
	if err := pack(file+".tmp", ice, facts, progress); err != nil {
		return undo(err)
	}
	if err := compare(file+".tmp", c.Path, progress); err != nil {
		return undo(err)
	}
	now, err := look(c.Path)
	if err != nil || !alike(facts, now) {
		return undo(ErrChanged)
	}
	if err := move(file+".tmp", file); err != nil {
		return undo(ErrSave)
	}
	if e, err := Stat(file); err == nil {
		ice.Packed = e.Length
	}
	data, _ := json.Marshal(ice)
	if err := os.WriteFile(filepath.Join(folder, iceNote), data, 0o644); err != nil {
		return undo(ErrSave)
	}
	it := Item{ID: c.ID, Name: ice.Name + " asli", Path: c.Path, place: project, ice: file, Pieces: []Piece{{Path: c.Path, Size: c.Size}}}
	b, err := MoveAway(w, it)
	if err != nil {
		// It never left its place.
		if Exists(c.Path) {
			return undo(err)
		}
		return none(err)
	}
	// Somebody may have written between the last look and the move. In the basket nobody finds it.
	held, err := w.find(b.ID)
	if err == nil {
		now, err = look(filepath.Join(held, b.Moves[0].To))
	}
	if err != nil || !alike(facts, now) {
		if err := PutBack(w, b.ID); err != nil {
			return none(errors.New("Papka özgarib qoldi. U Çinni Savatida butun turibdi, u yerdan qaytaring"))
		}
		return undo(ErrChanged)
	}
	return b, ice, nil
}

// newFolder makes a folder that was not there: "nom", "nom 2" and so on.
func newFolder(parent, name string) (string, error) {
	if e, err := Stat(parent); err == nil && (e.Link || !e.Dir) {
		return "", ErrGuarded
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	folder, err := freeName(filepath.Join(parent, name))
	if err != nil {
		return "", err
	}
	return folder, os.Mkdir(folder, 0o755)
}

func freeName(path string) (string, error) {
	at := path
	for i := 2; i < 1000; i++ {
		if !Exists(at) {
			return at, nil
		}
		at = path + " " + strconv.Itoa(i)
	}
	return "", ErrTaken
}

// pack writes the zip, with the list of all files and their sums as the last thing in it.
func pack(file string, ice Ice, facts []Fact, progress Progress) error {
	out, err := os.OpenFile(long(file), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return ErrSave
	}
	defer out.Close()
	z := zip.NewWriter(out)
	buf := make([]byte, 1<<20)
	for i := range facts {
		f := &facts[i]
		h := zip.FileHeader{Name: ice.Name + "/" + f.Path, Modified: time.Unix(0, f.Modified), Method: zip.Deflate}
		if f.Dir {
			h.Name += "/"
			h.Method = zip.Store
			if _, err := z.CreateHeader(&h); err != nil {
				return ErrSave
			}
			continue
		}
		if packed[strings.ToLower(path.Ext(f.Path))] {
			h.Method = zip.Store
		}
		to, err := z.CreateHeader(&h)
		if err != nil {
			return ErrSave
		}
		from := filepath.Join(ice.From, filepath.FromSlash(f.Path))
		in, _, err := openRead(from)
		if err != nil {
			return ErrUnread
		}
		progress(from, 0)
		sum, n := sha256.New(), int64(0)
		for {
			k, err := in.Read(buf)
			if k > 0 {
				sum.Write(buf[:k])
				n += int64(k)
				if _, err := to.Write(buf[:k]); err != nil {
					in.Close()
					return ErrRoom
				}
				progress(from, int64(k))
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				in.Close()
				return ErrUnread
			}
		}
		in.Close()
		if n != f.Length {
			return ErrChanged
		}
		f.Sum = hex.EncodeToString(sum.Sum(nil))
	}
	to, err := z.CreateHeader(&zip.FileHeader{Name: iceList, Modified: ice.When, Method: zip.Deflate})
	if err != nil {
		return ErrSave
	}
	if err := json.NewEncoder(to).Encode(iceBook{ice, facts}); err != nil {
		return ErrRoom
	}
	if err := z.Close(); err != nil {
		return ErrRoom
	}
	// Not in the memory of the disk, on the disk.
	if err := out.Sync(); err != nil {
		return ErrSave
	}
	if err := out.Close(); err != nil {
		return ErrSave
	}
	return nil
}

type iceBook struct {
	Ice   Ice    `json:"ice"`
	Files []Fact `json:"files"`
}

// openBook opens a zip of the freezer and makes sure that it holds exactly what its list says, by name and length.
func openBook(file string) (book iceBook, entries map[string]*zip.File, done func(), err error) {
	in, size, stop, err := openCold(file)
	if err != nil {
		return book, nil, nil, ErrIce
	}
	fail := func() (iceBook, map[string]*zip.File, func(), error) { stop(); return iceBook{}, nil, nil, ErrIce }
	z, err := zip.NewReader(in, size)
	if err != nil {
		return fail()
	}
	entries = map[string]*zip.File{}
	for _, f := range z.File {
		if f.Name == iceList {
			r, err := f.Open()
			if err != nil {
				return fail()
			}
			err = json.NewDecoder(r).Decode(&book)
			r.Close()
			if err != nil {
				return fail()
			}
			continue
		}
		if entries[f.Name] != nil {
			return fail()
		}
		entries[f.Name] = f
	}
	if !goodName(book.Ice.Name) || len(entries) != len(book.Files) {
		return fail()
	}
	for _, f := range book.Files {
		for _, n := range strings.Split(f.Path, "/") {
			if !goodName(n) {
				return fail()
			}
		}
		name := book.Ice.Name + "/" + f.Path
		if f.Dir {
			name += "/"
		}
		if e := entries[name]; e == nil || (!f.Dir && int64(e.UncompressedSize64) != f.Length) {
			return fail()
		}
	}
	return book, entries, stop, nil
}

// compare reads the whole zip back. With a folder given, every byte is held against the file there; the sums are checked always.
func compare(file, folder string, progress Progress) error {
	book, entries, done, err := openBook(file)
	if err != nil {
		return err
	}
	defer done()
	for _, f := range book.Files {
		if f.Dir {
			continue
		}
		if err := hold(entries[book.Ice.Name+"/"+f.Path], f, folder, progress); err != nil {
			return err
		}
	}
	return nil
}

// hold checks one file of the zip, against the one in the folder where a folder is given.
func hold(e *zip.File, f Fact, folder string, progress Progress) error {
	if folder == "" {
		return unpack(e, f, nil, nil, progress)
	}
	h, _, err := openRead(filepath.Join(folder, filepath.FromSlash(f.Path)))
	if err != nil {
		return ErrUnread
	}
	defer h.Close()
	return unpack(e, f, nil, h, progress)
}

// unpack reads one file of the zip, writes it to out and holds it against side, where these are given.
func unpack(e *zip.File, f Fact, out io.Writer, side io.Reader, progress Progress) error {
	r, err := e.Open()
	if err != nil {
		return ErrIce
	}
	defer r.Close()
	sum := sha256.New()
	buf, other := make([]byte, 256<<10), make([]byte, 256<<10)
	var n int64
	for {
		k, err := io.ReadFull(r, buf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return ErrIce
		}
		sum.Write(buf[:k])
		n += int64(k)
		if out != nil {
			if _, err := out.Write(buf[:k]); err != nil {
				return ErrRoom
			}
		}
		if side != nil {
			if m, _ := io.ReadFull(side, other); m != k || !bytes.Equal(buf[:k], other[:k]) {
				return ErrNotSame
			}
		}
		progress(f.Path, int64(k))
		if err != nil {
			break
		}
	}
	if n != f.Length || hex.EncodeToString(sum.Sum(nil)) != f.Sum {
		return ErrIce
	}
	return nil
}

// sameAsIce reads both through: the folder is exactly what is in the zip.
func sameAsIce(file, folder string, progress Progress) error {
	book, _, done, err := openBook(file)
	if err != nil {
		return err
	}
	done()
	now, err := look(folder)
	if err != nil {
		return ErrNotSame
	}
	if len(now) != len(book.Files) {
		return ErrNotSame
	}
	was := map[string]Fact{}
	for _, f := range book.Files {
		was[f.Path] = f
	}
	for _, f := range now {
		if o, ok := was[f.Path]; !ok || o.Dir != f.Dir || o.Length != f.Length {
			return ErrNotSame
		}
	}
	return compare(file, folder, progress)
}

// mayErase is asked before the original of a frozen project is erased for good: the zip is read from end to end,
// and the folder in the basket has to be the one that was packed.
func mayErase(file, folder string) error {
	quiet := func(string, int64) {}
	if err := compare(file, "", quiet); err != nil {
		return ErrIce
	}
	book, _, done, err := openBook(file)
	if err != nil {
		return ErrIce
	}
	done()
	if now, err := look(folder); err != nil || !alike(book.Files, now) {
		return ErrIce
	}
	return nil
}

// Frozen lists what is in the freezers, the newest first, and clears away what an interrupted freezing or thawing left.
func Frozen(w Workspace) []Ice {
	out := []Ice{}
	for _, f := range w.freezers() {
		if e, err := Stat(f); err != nil || e.Link || !e.Dir {
			continue
		}
		list, _ := List(f)
		for _, e := range list {
			if !e.Dir || e.Link {
				continue
			}
			if i, ok := w.ice(filepath.Join(f, e.Name)); ok {
				out = append(out, i)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	return out
}

func (w Workspace) ice(folder string) (Ice, bool) {
	file := filepath.Join(folder, iceFile)
	e, err := Stat(file)
	if err != nil || e.Dir || e.Link {
		return Ice{}, false
	}
	var i Ice
	data, err := os.ReadFile(filepath.Join(folder, iceNote))
	if err != nil || json.Unmarshal(data, &i) != nil || i.Name == "" {
		// The note is only for speed: the zip tells all of it itself.
		book, _, done, err := openBook(file)
		if err != nil {
			return Ice{}, false
		}
		done()
		i = book.Ice
	}
	i.ID, i.folder, i.Packed, i.Back = iceID(folder), folder, e.Length, Exists(i.From)
	return i, true
}

// Tidy clears away what was being written when the app was cut off. The originals of such work were never moved.
func Tidy(w Workspace) {
	for _, f := range w.freezers() {
		if e, err := Stat(f); err != nil || e.Link || !e.Dir {
			continue
		}
		list, _ := List(f)
		for _, e := range list {
			folder := filepath.Join(f, e.Name)
			if !e.Dir || e.Link {
				continue
			}
			if at, err := os.ReadFile(filepath.Join(folder, "eritiş.txt")); err == nil {
				if t := string(at); strings.HasPrefix(filepath.Base(t), thawPrefix) && filepath.IsAbs(t) {
					if root, ok := w.projectRoot(filepath.Dir(t)); (ok && noLinks(root, t) == nil) || w.isRoot(filepath.Dir(t)) {
						eraseTree(t, nil)
					}
				}
				_ = remove(filepath.Join(folder, "eritiş.txt"))
			}
			if inside, err := List(folder); err == nil && (len(inside) == 0 || (len(inside) == 1 && inside[0].Name == iceFile+".tmp")) {
				for _, i := range inside {
					_ = remove(filepath.Join(folder, i.Name))
				}
				_ = remove(folder)
			}
		}
	}
}

func (w Workspace) isRoot(path string) bool {
	for _, r := range append(append([]string{w.Home}, w.Others...), w.Drive) {
		if Same(r, path) {
			return true
		}
	}
	return false
}

// Thaw puts a project back where it was and then moves the zip to the basket. Nothing that stands there is replaced:
// if the place is taken, the project is put beside it under another name. It tells where it is now.
func Thaw(w Workspace, i Ice, progress Progress) (string, error) {
	if _, ok := w.inFreezer(i.folder); !ok {
		return "", ErrOutside
	}
	file := filepath.Join(i.folder, iceFile)
	book, entries, done, err := openBook(file)
	if err != nil {
		return "", errors.New("Muzdagi nusxa buzilgan yoki oçilmadi")
	}
	open := true
	defer func() {
		if open {
			done()
		}
	}()
	to := book.Ice.From
	root, ok := w.projectRoot(to)
	if !ok || filepath.Clean(to) != to || !goodName(filepath.Base(to)) {
		return "", ErrOutside
	}
	parent := filepath.Dir(to)
	if _, free := Space(root); free < book.Ice.Size+roomToWork {
		return "", ErrRoom
	}
	if err := os.MkdirAll(long(parent), 0o755); err != nil {
		return "", ErrSave
	}
	if !Same(parent, root) {
		if err := noLinks(root, parent); err != nil {
			return "", err
		}
	}
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	tmp := filepath.Join(parent, thawPrefix+hex.EncodeToString(raw))
	mark := filepath.Join(i.folder, "eritiş.txt")
	if err := os.WriteFile(mark, []byte(tmp), 0o644); err != nil {
		return "", ErrSave
	}
	// The mark stays until the half-made folder is surely gone.
	fail := func(err error) (string, error) {
		if eraseTree(tmp, nil) {
			_ = remove(mark)
		}
		return "", err
	}
	if err := os.Mkdir(long(tmp), 0o755); err != nil {
		return fail(ErrSave)
	}
	for _, f := range book.Files {
		at := filepath.Join(tmp, filepath.FromSlash(f.Path))
		if f.Dir {
			if err := os.MkdirAll(long(at), 0o755); err != nil {
				return fail(ErrSave)
			}
			continue
		}
		if err := os.MkdirAll(long(filepath.Dir(at)), 0o755); err != nil {
			return fail(ErrSave)
		}
		if err := lay(at, entries[book.Ice.Name+"/"+f.Path], f, progress); err != nil {
			return fail(err)
		}
		// A lost date is no reason to keep the project from its owner.
		_ = dress(at, f)
	}
	// Folders last and from the deepest: writing into them changes their time.
	for n := len(book.Files) - 1; n >= 0; n-- {
		if f := book.Files[n]; f.Dir {
			_ = dress(filepath.Join(tmp, filepath.FromSlash(f.Path)), f)
		}
	}
	done()
	open = false
	if err := sameAsIce(file, tmp, progress); err != nil {
		return fail(err)
	}
	if to, err = freeName(to); err != nil {
		return fail(err)
	}
	if err := patient(func() error { return move(tmp, to) }); err != nil {
		return fail(ErrBusy)
	}
	_ = remove(mark)
	i.From = to
	_, err = Retire(w, i, progress)
	if err != nil {
		return to, errors.New("Loyiha qaytdi, lekin muzdagi nusxasi joyida qoldi: " + err.Error())
	}
	return to, nil
}

// lay writes one file of the zip to a new place.
func lay(at string, e *zip.File, f Fact, progress Progress) error {
	out, err := os.OpenFile(long(at), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return ErrSave
	}
	defer out.Close()
	if err := unpack(e, f, out, nil, progress); err != nil {
		return err
	}
	if out.Close() != nil {
		return ErrRoom
	}
	return nil
}

// Retire moves a zip to the basket once the project itself is back, whole and the same.
func Retire(w Workspace, i Ice, progress Progress) (Bundle, error) {
	file := filepath.Join(i.folder, iceFile)
	if err := sameAsIce(file, i.From, progress); err != nil {
		return Bundle{}, err
	}
	it := Item{ID: i.ID, Name: i.Name + " muzdagi nusxasi", Path: i.folder, place: spare, Pieces: []Piece{{Path: i.folder, Size: i.Packed}}}
	b, err := MoveAway(w, it)
	if err == nil {
		release(w, file)
	}
	return b, err
}

// patient tries again for a moment: right after a file is written or read, the antivirus often holds it.
func patient(do func() error) error {
	err := do()
	for i := 0; i < 8 && err != nil && !errors.Is(err, os.ErrExist); i++ {
		time.Sleep(300 * time.Millisecond)
		err = do()
	}
	return err
}
