package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"sync"
	"time"
)

var (
	ErrOutside   = errors.New("Ruxsat etilgan joydan taşqarida")
	ErrGuarded   = errors.New("Himoyalangan joy")
	ErrMissing   = errors.New("Topilmadi, allaqaçon öçirilgan")
	ErrChanged   = errors.New("Tekşiruvdan keyin özgargan, qayta tekşiring")
	ErrOpen      = errors.New("Ilova oçiq. Avval uni yoping")
	ErrBusy      = errors.New("Hozir işlatilmoqda, işi tugagaç urinib köring")
	ErrTaken     = errors.New("Örnida yangisi paydo bölgan")
	ErrSave      = errors.New("Savatga yozib bölmadi")
	ErrUnknown   = errors.New("Oçiq dasturlar röyxatini olib bölmadi")
	ErrLast      = errors.New("Bu oxirgi nusxa, joyida qoldi")
	ErrLastAlike = errors.New("Guruhdagi oxirgi rasm, joyida qoldi")
	ErrErase     = errors.New("Bir qismini öçirib bölmadi, birozdan keyin qayta urining")
)

// Check is the single gate every removal passes, at the moment of removal.
func Check(w Workspace, it Item, p Piece) error {
	if !filepath.IsAbs(p.Path) || filepath.Clean(p.Path) != p.Path {
		return ErrOutside
	}
	base := w.Home
	if it.place == Copy || it.place == Found || it.place == Alike {
		root, ok := w.copyRoot(p.Path)
		if !ok {
			return ErrOutside
		}
		base = root
	} else if it.place == project {
		root, ok := w.projectRoot(p.Path)
		if !ok {
			return ErrOutside
		}
		base = root
	} else if it.place == Agents {
		root, _, ok := w.agentCopy(p.Path)
		if !ok {
			return ErrOutside
		}
		base = root
	} else if it.place == spare {
		root, ok := w.inFreezer(p.Path)
		if !ok {
			return ErrOutside
		}
		base = root
	} else if it.place == left {
		rest, err := w.without(*it.app)
		if err != nil {
			return err
		}
		var ok bool
		if base, ok = w.leftBy(*it.app, rest, p.Path); !ok {
			return ErrOutside
		}
	} else if it.place == Large {
		names, ok := below(p.Path, w.Home)
		if !ok {
			return ErrOutside
		}
		for _, n := range names {
			if closed(n) {
				return ErrGuarded
			}
		}
	} else {
		place, ok := placeByID(it.place)
		if !ok {
			return ErrOutside
		}
		if base, ok = place.allows(w, p.Path); !ok {
			return ErrOutside
		}
	}
	if Same(p.Path, w.Own()) || Inside(p.Path, w.Own()) || Inside(w.Own(), p.Path) {
		return ErrGuarded
	}
	return noLinks(base, p.Path)
}

// noLinks refuses a path with a link on the way: it would lead somewhere the patterns say nothing about.
func noLinks(base, path string) error {
	at := base
	names, _ := below(path, base)
	for _, n := range append([]string{""}, names...) {
		at = filepath.Join(at, n)
		e, err := Stat(at)
		if err != nil {
			return ErrMissing
		}
		if e.Link || (n != "" && e.Cloud) {
			return ErrGuarded
		}
	}
	return nil
}

// confirm makes sure that what the person saw in the list is still so.
func confirm(w Workspace, it Item, p Piece) error {
	if err := Check(w, it, p); err != nil {
		return err
	}
	if it.place == Found {
		if !Inside(p.Path, w.Home) && !w.known(p.Path) {
			return ErrGuarded
		}
		return unchanged(p)
	}
	if it.place == Large {
		return unchanged(p)
	}
	if it.place == Agents {
		return confirmAgent(it, p)
	}
	if it.place == Alike {
		if err := unchanged(p); err != nil {
			return err
		}
		for _, t := range it.twins {
			if checkCopy(w, t) == nil {
				return nil
			}
		}
		return ErrLastAlike
	}
	if it.place == Copy {
		if err := unchanged(p); err != nil {
			return err
		}
		return confirmCopy(w, it, p)
	}
	if place, _ := placeByID(it.place); place.Days > 0 {
		m, err := MeasureTree(p.Path)
		if err != nil {
			return ErrMissing
		}
		if m.Partial || time.Since(m.Newest) < time.Duration(place.Days)*day {
			return ErrChanged
		}
	}
	return nil
}

// unchanged: still the same single file that was listed.
func unchanged(p Piece) error {
	e, err := Stat(p.Path)
	if err != nil {
		return ErrMissing
	}
	if e.Dir || e.System {
		return ErrGuarded
	}
	if e.Size != p.Size || !e.Modified.Equal(p.Modified) {
		return ErrChanged
	}
	return nil
}

type Move struct {
	From string `json:"from"`
	// To is a name inside the folder of the bundle, never a path.
	To   string `json:"to"`
	Size int64  `json:"size"`
}

// Bundle is one cleaned row, waiting in a folder of its own. The folder describes itself, so nothing is lost when the app closes midway.
type Bundle struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Size  int64     `json:"size"`
	When  time.Time `json:"when"`
	Moves []Move    `json:"moves"`
	// Left says how many pieces were in use and stayed.
	Left int `json:"left"`
	// Path is where most of it came from.
	Path string `json:"path"`
	// Ice is the zip with the same project: it has to be whole before this may be erased.
	Ice string `json:"ice,omitempty"`
	// Git is the project that still remembers this copy of an agent.
	Git string `json:"git,omitempty"`
}

var bundleID = regexp.MustCompile(`^[0-9a-f]{24}$`)
var pieceName = regexp.MustCompile(`^[0-9]{1,7}$`)

// changing lets only one thing happen to the basket at a time.
var changing sync.Mutex

func save(folder string, b Bundle) error {
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	tmp := filepath.Join(folder, "info.tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(folder, "info.json"))
}

// folder gives the place of one bundle in a basket and refuses one that has been led elsewhere.
func (w Workspace) folder(basket, id string) (string, error) {
	if !bundleID.MatchString(id) {
		return "", ErrOutside
	}
	folder := filepath.Join(basket, id)
	for _, f := range []string{filepath.Dir(basket), basket, folder} {
		if e, err := Stat(f); err == nil && (e.Link || !e.Dir) {
			return "", ErrGuarded
		}
	}
	return folder, nil
}

// find looks for a bundle in the baskets of all disks.
func (w Workspace) find(id string) (string, error) {
	for _, b := range w.baskets() {
		folder, err := w.folder(b, id)
		if err != nil {
			return "", err
		}
		if Exists(filepath.Join(folder, "info.json")) {
			return folder, nil
		}
	}
	return "", ErrMissing
}

// title is what the row is called in the basket, where the program is no longer beside it.
func (it Item) title() string {
	if it.app != nil {
		return it.app.Name + " qoldiği"
	}
	return it.Name
}

// MoveAway puts a row into the basket. Pieces in use stay where they are; when all are, it is an error.
func MoveAway(w Workspace, it Item) (Bundle, error) {
	changing.Lock()
	defer changing.Unlock()
	if len(it.Pieces) == 0 {
		return Bundle{}, ErrMissing
	}
	if place, ok := placeByID(it.place); ok {
		// Asked again now: the app may have been opened since the scan.
		open, known := place.isOpen(w, w.Running())
		if !known {
			return Bundle{}, ErrUnknown
		}
		if open {
			return Bundle{}, ErrOpen
		}
	}
	if it.place == left {
		if open, known := it.app.Open(w); !known {
			return Bundle{}, ErrUnknown
		} else if open {
			return Bundle{}, ErrOpen
		}
	}
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return Bundle{}, err
	}
	b := Bundle{ID: hex.EncodeToString(raw), Name: it.title(), When: time.Now(), Path: it.Path, Ice: it.ice, Git: it.git}
	folder, err := w.folder(w.basketFor(it.Pieces[0].Path), b.ID)
	if err != nil {
		return Bundle{}, err
	}
	var last error
	var ready []Piece
	for _, p := range it.Pieces {
		if err := confirm(w, it, p); err != nil {
			last = err
			if err != ErrMissing {
				b.Left++
			}
			continue
		}
		ready = append(ready, p)
	}
	if len(ready) == 0 {
		return Bundle{}, last
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return Bundle{}, ErrSave
	}
	// Written down before anything moves: after a power cut every piece can still be found and put back.
	plan := b
	for i, p := range ready {
		plan.Moves = append(plan.Moves, Move{From: p.Path, To: strconv.Itoa(i), Size: p.Size})
		plan.Size += p.Size
	}
	if err := save(folder, plan); err != nil {
		os.Remove(filepath.Join(folder, "info.tmp"))
		os.Remove(folder)
		return Bundle{}, ErrSave
	}
	for _, m := range plan.Moves {
		away := func() error { return move(m.From, filepath.Join(folder, m.To)) }
		if it.place == project || it.place == spare {
			err = patient(away)
		} else {
			err = away()
		}
		if err != nil {
			last = ErrBusy
			b.Left++
			continue
		}
		b.Moves = append(b.Moves, m)
		b.Size += m.Size
	}
	if len(b.Moves) == 0 {
		os.Remove(filepath.Join(folder, "info.json"))
		os.Remove(folder)
		return Bundle{}, last
	}
	// If this fails the plan stands, and what did not move is left out when it is read.
	_ = save(folder, b)
	return b, nil
}

// release lets the original of a frozen project be erased like anything else, once the project is back and the zip is gone.
func release(w Workspace, ice string) {
	for _, b := range Waiting(w) {
		if b.Ice == "" || !Same(b.Ice, ice) {
			continue
		}
		if folder, err := w.find(b.ID); err == nil {
			b.Ice = ""
			_ = save(folder, b)
		}
	}
}

// Waiting lists what lies in the basket.
func Waiting(w Workspace) []Bundle {
	out := []Bundle{}
	for _, basket := range w.baskets() {
		list, _ := List(basket)
		for _, e := range list {
			if !e.Dir || e.Link || !bundleID.MatchString(e.Name) {
				continue
			}
			if b, err := load(w, e.Name); err == nil {
				out = append(out, b)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	return out
}

// LaterFor is how long the reminder stays silent once it has been put off.
const LaterFor = 7 * day

// Overdue picks what has lain in the basket for more than 30 days. Nothing is erased for that alone.
func Overdue(basket []Bundle, now time.Time) []Bundle {
	out := []Bundle{}
	for _, b := range basket {
		if !b.When.IsZero() && now.Sub(b.When) > 30*day {
			out = append(out, b)
		}
	}
	return out
}

func load(w Workspace, id string) (Bundle, error) {
	folder, err := w.find(id)
	if err != nil {
		return Bundle{}, err
	}
	data, err := os.ReadFile(filepath.Join(folder, "info.json"))
	if err != nil {
		return Bundle{}, ErrMissing
	}
	var b Bundle
	if json.Unmarshal(data, &b) != nil || b.ID != id {
		return Bundle{}, ErrMissing
	}
	moves := b.Moves
	b.Moves, b.Size = nil, 0
	for _, m := range moves {
		if pieceName.MatchString(m.To) && Exists(filepath.Join(folder, m.To)) {
			b.Moves = append(b.Moves, m)
			b.Size += m.Size
		}
	}
	if len(b.Moves) == 0 {
		return Bundle{}, ErrMissing
	}
	return b, nil
}

// PutBack returns a row to its place, all of it or nothing. What stands there now is never replaced.
func PutBack(w Workspace, id string) error {
	changing.Lock()
	defer changing.Unlock()
	b, err := load(w, id)
	if err != nil {
		return err
	}
	folder, _ := w.find(id)
	for _, m := range b.Moves {
		_, elsewhere := w.copyRoot(m.From)
		_, cold := w.projectRoot(m.From)
		_, ice := w.inFreezer(m.From)
		_, _, agent := w.agentCopy(m.From)
		if (!Inside(m.From, w.Home) && !elsewhere && !cold && !ice && !agent) || Inside(m.From, w.Own()) {
			return ErrOutside
		}
		if Exists(m.From) {
			return ErrTaken
		}
	}
	var done []Move
	for _, m := range b.Moves {
		err := os.MkdirAll(filepath.Dir(m.From), 0o755)
		if err == nil {
			err = move(filepath.Join(folder, m.To), m.From)
		}
		if err != nil {
			for _, d := range done {
				_ = move(d.From, filepath.Join(folder, d.To))
			}
			return ErrBusy
		}
		done = append(done, m)
	}
	os.Remove(filepath.Join(folder, "info.json"))
	os.Remove(folder)
	return nil
}

// Erase deletes one row of the basket for good. It cannot reach anything outside the basket.
func Erase(w Workspace, id string, freed func(int64)) error {
	changing.Lock()
	defer changing.Unlock()
	folder, err := w.find(id)
	if err != nil {
		return err
	}
	b, err := load(w, id)
	if err != nil {
		return err
	}
	if b.Ice != "" {
		for _, m := range b.Moves {
			if err := mayErase(b.Ice, filepath.Join(folder, m.To)); err != nil {
				return err
			}
		}
		// From here on it is no longer whole. What cannot be erased now has to be erasable the next time.
		b.Ice = ""
		if err := save(folder, b); err != nil {
			return ErrSave
		}
	}
	ok := true
	for _, m := range b.Moves {
		if !eraseTree(filepath.Join(folder, m.To), freed) {
			ok = false
		}
	}
	if !ok {
		// The description stays with what is left, so it can be tried again.
		return ErrErase
	}
	os.Remove(filepath.Join(folder, "info.json"))
	os.Remove(folder)
	if b.Git != "" {
		for _, m := range b.Moves {
			forget(b.Git, m.From)
		}
	}
	return nil
}

func eraseTree(path string, freed func(int64)) bool {
	e, err := Stat(path)
	if err != nil {
		return os.IsNotExist(err)
	}
	ok := true
	// A link is taken away itself; what it leads to is not touched.
	if e.Dir && !e.Link {
		list, _ := List(path)
		for _, c := range list {
			if !eraseTree(filepath.Join(path, c.Name), freed) {
				ok = false
			}
		}
	}
	if remove(path) != nil {
		return false
	}
	if freed != nil && !e.Dir && !e.Link {
		freed(e.Size)
	}
	return ok
}
