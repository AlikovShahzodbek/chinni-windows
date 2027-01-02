package main

import (
	"bytes"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"chinni/core"
	"chinni/til"
)

//go:embed web/index.html
var page []byte

//go:embed web/belgi.png
var icon []byte

// Busy is the one long thing going on.
type Busy struct {
	What  string `json:"what"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
	// Of is how many there will be, where that is known.
	Of int64 `json:"of,omitempty"`
	// Parts are the biggest folders so far.
	Parts []core.Part `json:"parts,omitempty"`
}

type Failure struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Outcome is what the last cleaning, putting back or erasing came to.
type Outcome struct {
	What   string    `json:"what"`
	Name   string    `json:"name,omitempty"`
	Count  int       `json:"count"`
	Bytes  int64     `json:"bytes"`
	Left   int       `json:"left"`
	Failed []Failure `json:"failed"`
	// Before and After are the free space around an erasing, Freed is all that Çinni has ever freed.
	Before int64 `json:"before,omitempty"`
	After  int64 `json:"after,omitempty"`
	Freed  int64 `json:"freed,omitempty"`
	// News is what the version that has just been put in brings.
	News []string `json:"news,omitempty"`
}

type State struct {
	Version string        `json:"version"`
	Drive   string        `json:"drive"`
	Total   int64         `json:"total"`
	Free    int64         `json:"free"`
	Scanned *time.Time    `json:"scanned"`
	Items   []core.Item   `json:"items"`
	Hints   []core.Hint   `json:"hints"`
	Basket  []core.Bundle `json:"basket"`
	Busy    *Busy         `json:"busy"`
	Outcome *Outcome      `json:"outcome"`
	Mapped  *time.Time    `json:"mapped"`
	// Took is how many seconds that needed.
	Took int `json:"took"`
	// Copies is null until they have been looked for.
	Copies []core.CopySet `json:"copies"`
	// Alike is null until pictures have been compared. Unread are those of a kind that cannot be opened here.
	Alike  []core.AlikeSet `json:"alike"`
	Unread int             `json:"unread"`
	// Apps is null until the programs have been listed.
	Apps []core.App `json:"apps"`
	// Remains are what the program LeftBy left, waiting for the person to decide.
	Remains []core.Item `json:"remains"`
	LeftBy  string      `json:"leftBy"`
	// History is null until the disk has been read once.
	History *core.History `json:"history"`
	Watch   bool          `json:"watch"`
	// Tray: the icon beside the clock is on.
	Tray bool `json:"tray"`
	// TrayAt tells where Windows has put it: shown, hidden or missing.
	TrayAt string `json:"trayAt"`
	// Cold is null until old projects have been looked for.
	Cold []core.Cold `json:"cold"`
	Ice  []core.Ice  `json:"ice"`
	// Agents is null until the copies of agents have been looked for.
	Agents []core.Item `json:"agents"`
	// Seeking: they are being looked for behind the window.
	Seeking bool `json:"seeking"`
	// Indexed is null until the files have been listed for the search.
	Indexed *time.Time `json:"indexed"`
	Days    []core.Day `json:"days"`
	// Overdue are the ids of what has lain in the basket for more than 30 days, Remind tells whether to speak of it now.
	Overdue []string `json:"overdue"`
	Remind  bool     `json:"remind"`
	// Updates: new versions are looked for. Looking: now, done or failed. Release is null when there is none newer.
	Updates bool     `json:"updates"`
	Looking string   `json:"looking"`
	Release *Release `json:"release"`
}

type server struct {
	w         core.Workspace
	key, host string

	mu      sync.Mutex
	items   []core.Item
	hints   []core.Hint
	scanned *time.Time
	busy    *Busy
	outcome *Outcome
	tree    *core.Node
	mapped  *time.Time
	took    int
	copies  []core.CopySet
	alike   []core.AlikeSet
	unread  int
	apps    []core.App
	remains []core.Item
	leftBy  string
	stopped bool
	history *core.History
	before  *core.Snapshot
	days    []core.Day
	cold    []core.Cold
	agents  []core.Item
	seeking bool
	index   *core.Index

	// source is where new versions come from, exe the program itself.
	source, exe string
	looking     string
	release     *Release
	// moved: the new version is open and this one has to go.
	moved bool
	// next is the process of the new version.
	next *os.Process

	windows map[chan struct{}]bool
	seen    time.Time
}

func newServer(w core.Workspace, key, host string) *server {
	s := &server{w: w, key: key, host: host, windows: map[chan struct{}]bool{}, seen: time.Now().Add(70 * time.Second), source: source()}
	s.exe, _ = os.Executable()
	core.Tidy(w)
	m := core.Remember(w)
	_, free := core.Space(w.Drive)
	m.Note(time.Now(), free)
	_ = m.Save(w)
	s.days, s.before = m.Days, m.Map
	s.history = core.OpenDiary(w).History(m.Days, time.Now())
	return s
}

func (s *server) url() string { return "http://" + s.host + "/?k=" + s.key }

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	key := r.Header.Get("X-Chinni")
	if key == "" && r.Method == http.MethodGet {
		key = r.URL.Query().Get("k")
	}
	// Any page in any browser can knock on this port: without the key, or under another name, nothing answers.
	if r.Host != s.host || subtle.ConstantTimeCompare([]byte(key), []byte(s.key)) != 1 {
		http.Error(w, "", http.StatusForbidden)
		return
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+s.host {
		http.Error(w, "", http.StatusForbidden)
		return
	}
	h.Set("X-Chinni", version)
	send := func(kind string, data []byte) { h.Set("Content-Type", kind); _, _ = w.Write(data) }
	reply := func(v any) { h.Set("Content-Type", "application/json"); _ = json.NewEncoder(w).Encode(v) }
	if r.Method == http.MethodGet {
		switch r.URL.Path {
		case "/":
			send("text/html; charset=utf-8", bytes.Replace(page, []byte("/*TIL*/null"), til.ForPage(), 1))
		case "/belgi.png":
			send("image/png", icon)
		case "/state":
			reply(s.state())
		case "/photo":
			s.photo(w, r.URL.Query().Get("id"), r.URL.Query().Get("big") != "")
		case "/events":
			s.events(w, r)
		case "/startup":
			reply(s.starters())
		case "/map":
			reply(s.level(r.URL.Query()["n"]))
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "", http.StatusMethodNotAllowed)
		return
	}
	var ask struct {
		IDs   []string `json:"ids"`
		Names []string `json:"names"`
		What  string   `json:"what"`
		On    bool     `json:"on"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&ask) != nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	ok := true
	switch r.URL.Path {
	case "/scan":
		ok = s.run("scan", s.scan)
	case "/map":
		ok = s.run("map", s.draw)
	case "/clean":
		ok = s.run("clean", func() { s.clean(ask.IDs) })
	case "/copies":
		ok = s.run("copies", func() {
			found := core.ScanCopies(s.w, func(p string, n int64) { s.at(p, n, false) })
			s.mu.Lock()
			s.copies = found
			s.mu.Unlock()
		})
	case "/alike":
		ok = s.run("alike", func() {
			found, unread := core.ScanAlike(s.w, func(p string, n int64) { s.at(p, n, false) }, s.aim)
			s.mu.Lock()
			s.alike, s.unread = found, unread
			s.mu.Unlock()
		})
	case "/apps":
		ok = s.run("apps", s.listApps)
	case "/uninstall":
		ok = s.run("uninstall", func() { s.uninstall(ask.What) })
	case "/stop":
		// Only the waiting ends; the uninstaller is not touched.
		s.mu.Lock()
		s.stopped = true
		s.mu.Unlock()
	case "/keep":
		s.mu.Lock()
		s.remains, s.leftBy = nil, ""
		s.mu.Unlock()
		s.changed()
	case "/cold":
		ok = s.run("cold", func() {
			found := core.Projects(s.w, func(p string, n int64) { s.at(p, n, false) })
			s.mu.Lock()
			s.cold = found
			s.mu.Unlock()
		})
	case "/index":
		ok = s.run("index", func() {
			x := core.BuildIndex(s.w, func(p string, n int64) { s.at(p, n, false) })
			s.mu.Lock()
			s.index = x
			s.mu.Unlock()
		})
	case "/find":
		s.mu.Lock()
		x, rows := s.index, append(append([]core.Item{}, s.items...), s.agents...)
		s.mu.Unlock()
		if x == nil || len(ask.What) > 400 {
			http.Error(w, "", http.StatusConflict)
			return
		}
		reply(x.Find(s.w, ask.What, rows, time.Now()))
		return
	case "/agents":
		s.mu.Lock()
		already := s.seeking
		s.mu.Unlock()
		ok = already || s.run("agents", func() {
			found := core.ScanAgents(s.w, func(p string, n int64) { s.at(p, n, false) })
			s.mu.Lock()
			s.agents = found
			s.mu.Unlock()
		})
	case "/freeze":
		ok = s.run("freeze", func() { s.freeze(ask.IDs) })
	case "/thaw", "/retire":
		what := r.URL.Path[1:]
		ok = s.run(what, func() { s.thaw(what, ask.IDs) })
	case "/tool":
		if id, disk := strings.CutPrefix(ask.What, core.Squeezing); disk {
			ok = s.run("squeeze", func() { s.squeeze(id) })
		} else {
			ok = ask.What == "parts" && s.run("tool", func() { s.tool(ask.What) })
		}
	case "/restore":
		ok = s.run("restore", func() { s.restore(ask.IDs) })
	case "/erase":
		ok = s.run("erase", func() { s.erase(ask.IDs) })
	case "/startup":
		why := setStarter(ask.What, ask.On)
		reply(map[string]any{"ok": why == "", "why": why})
		return
	case "/watch":
		ok = setWatch(ask.On) == nil
		s.changed()
	case "/tray":
		ok = setTray(ask.On) == nil
		s.changed()
	case "/updates":
		m := core.Remember(s.w)
		m.NoUpdates = !ask.On
		ok = m.Save(s.w) == nil
		s.mu.Lock()
		s.looking, s.release = "", nil
		s.mu.Unlock()
		s.changed()
		if ok && ask.On {
			go s.look()
		}
	case "/look":
		go s.look()
	case "/update":
		ok = s.run("update", s.update)
	case "/language":
		m := core.Remember(s.w)
		m.Language = ask.What
		if ok = m.Save(s.w) == nil; ok {
			til.Set(ask.What)
		}
	case "/later":
		m := core.Remember(s.w)
		m.Later = time.Now()
		ok = m.Save(s.w) == nil
		s.changed()
	case "/open":
		ok = openTool(ask.What) == nil
	case "/show":
		ok = s.show(ask.What, ask.Names)
	case "/done":
		s.mu.Lock()
		s.outcome = nil
		s.mu.Unlock()
		s.changed()
	default:
		http.NotFound(w, r)
		return
	}
	reply(map[string]bool{"ok": ok})
}

func (s *server) state() State {
	basket, ice := core.Waiting(s.w), core.Frozen(s.w)
	total, free := core.Space(s.w.Drive)
	on, icon, where := isWatching(), hasTray(), trayAt()
	m, now, overdue := core.Remember(s.w), time.Now(), []string{}
	for _, b := range core.Overdue(basket, now) {
		overdue = append(overdue, b.ID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	release := s.release
	if release != nil {
		r := *release
		r.News, r.NewsRu, r.NewsEn = r.news(), nil, nil
		release = &r
	}
	var indexed *time.Time
	if s.index != nil {
		indexed = &s.index.When
	}
	items := s.items
	if items == nil {
		items = []core.Item{}
	}
	return State{Version: version, Drive: strings.TrimSuffix(s.w.Drive, string(filepath.Separator)), Total: total, Free: free, Scanned: s.scanned, Items: items, Hints: s.hints,
		Basket: basket, Busy: s.busy, Outcome: s.outcome, Mapped: s.mapped, Took: s.took, Copies: s.copies, Alike: s.alike, Unread: s.unread, Apps: s.apps, Remains: s.remains, LeftBy: s.leftBy, History: s.history, Watch: on, Tray: icon, TrayAt: where, Days: s.days, Cold: s.cold, Ice: ice, Agents: s.agents, Seeking: s.seeking, Indexed: indexed,
		Overdue: overdue, Remind: len(overdue) > 0 && now.Sub(m.Later) >= core.LaterFor, Updates: !m.NoUpdates, Looking: s.looking, Release: release}
}

// run starts one thing in the background, unless another is still going.
func (s *server) run(what string, job func()) bool {
	s.mu.Lock()
	if s.busy != nil {
		s.mu.Unlock()
		return false
	}
	s.busy, s.outcome = &Busy{What: what}, nil
	s.mu.Unlock()
	s.changed()
	go func() {
		job()
		s.mu.Lock()
		s.busy = nil
		s.mu.Unlock()
		s.changed()
	}()
	return true
}

func (s *server) at(path string, bytes int64, isTotal bool) {
	s.mu.Lock()
	if s.busy != nil {
		// A new one each time: the old may be on its way to the window.
		b := *s.busy
		b.Path = path
		if isTotal {
			b.Bytes = bytes
		} else {
			b.Bytes += bytes
		}
		s.busy = &b
	}
	s.mu.Unlock()
}

func (s *server) scan() {
	items := core.Scan(s.w, func(p string, n int64) { s.at(p, n, false) })
	hints := core.Hints(s.w, binSize(s.w.Drive))
	now := time.Now()
	s.mu.Lock()
	s.items, s.hints, s.scanned = items, hints, &now
	begin := !s.seeking
	s.seeking = true
	s.mu.Unlock()
	if begin {
		go s.seek()
	}
}

// seek looks for the copies of agents after the scan. They may lie anywhere on the disks, so it takes much longer,
// and the window does not wait: whatever is cleaned meanwhile is asked about again before it moves.
func (s *server) seek() {
	found := []core.Item{}
	for _, it := range core.ScanAgents(s.w, func(string, int64) {}) {
		if core.Exists(it.Path) {
			found = append(found, it)
		}
	}
	s.mu.Lock()
	s.agents, s.seeking = found, false
	s.mu.Unlock()
	s.changed()
}

func (s *server) draw() {
	total, free := core.Space(s.w.Drive)
	s.aim(total - free)
	began, live := time.Now(), &core.Tide{}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(500 * time.Millisecond):
				s.parts(live.Top(6))
			}
		}
	}()
	tree, reading := core.Survey(s.w, false, live, func(p string, n int64) { s.at(p, n, true) })
	close(done)
	now := time.Now()
	d := core.OpenDiary(s.w)
	d.Note(reading)
	_ = d.Save(s.w)
	m := core.Remember(s.w)
	m.Note(now, free)
	before := m.Map
	// Two looks on one day compare with the same earlier one.
	if before == nil || now.Sub(before.When) > 20*time.Hour {
		snap := tree.Snapshot()
		m.Map = &snap
	}
	_ = m.Save(s.w)
	s.mu.Lock()
	s.days, s.history = m.Days, d.History(m.Days, now)
	s.tree, s.mapped, s.before, s.took = tree, &now, before, int(now.Sub(began).Seconds())
	s.mu.Unlock()
}

func (s *server) clean(ids []string) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	s.mu.Lock()
	all := append(append(append([]core.Item{}, s.items...), s.remains...), s.agents...)
	for _, c := range s.copies {
		all = append(all, c.Files...)
	}
	for _, c := range s.alike {
		all = append(all, c.Files...)
	}
	x := s.index
	s.mu.Unlock()
	if x != nil {
		all = append(all, x.Pick(s.w, want)...)
	}
	o := Outcome{What: "clean", Failed: []Failure{}}
	gone, paths := map[string]bool{}, map[string]bool{}
	for _, it := range all {
		if !want[it.ID] {
			continue
		}
		s.at(it.Path, 0, false)
		b, err := core.MoveAway(s.w, it)
		if err != nil {
			o.Failed = append(o.Failed, Failure{it.Name, err.Error()})
			if err == core.ErrMissing {
				gone[it.ID] = true
			}
			continue
		}
		gone[it.ID] = true
		if len(it.Pieces) == 1 && b.Left == 0 {
			paths[strings.ToLower(it.Path)] = true
		}
		o.Count++
		o.Bytes += b.Size
		o.Left += b.Left
		s.at(it.Path, b.Size, false)
	}
	s.mu.Lock()
	// One file may stand in both lists.
	left := func(items []core.Item) []core.Item {
		rest := []core.Item{}
		for _, it := range items {
			if !gone[it.ID] && !paths[strings.ToLower(it.Path)] {
				rest = append(rest, it)
			}
		}
		return rest
	}
	s.items, s.remains, s.outcome = left(s.items), left(s.remains), &o
	if s.agents != nil {
		s.agents = left(s.agents)
	}
	if s.index != nil {
		s.index = s.index.Without(paths)
	}
	if s.copies != nil {
		sets := []core.CopySet{}
		for _, c := range s.copies {
			if c.Files = left(c.Files); len(c.Files) > 1 {
				sets = append(sets, c)
			}
		}
		s.copies = sets
	}
	if s.alike != nil {
		sets := []core.AlikeSet{}
		for _, c := range s.alike {
			if c.Files = left(c.Files); len(c.Files) > 1 {
				c.Spare = 0
				for _, f := range c.Files[1:] {
					c.Spare += f.Size
				}
				sets = append(sets, c)
			}
		}
		s.alike = sets
	}
	s.mu.Unlock()
}

func (s *server) restore(ids []string) {
	s.each("restore", ids, func(b core.Bundle) error {
		err := core.PutBack(s.w, b.ID)
		if err == nil {
			s.at(b.Path, b.Size, false)
		}
		return err
	})
}

func (s *server) erase(ids []string) {
	_, before := core.Space(s.w.Drive)
	s.each("erase", ids, func(b core.Bundle) error {
		return core.Erase(s.w, b.ID, func(n int64) { s.at(b.Path, n, false) })
	})
	_, after := core.Space(s.w.Drive)
	s.mu.Lock()
	o := *s.outcome
	s.mu.Unlock()
	m := core.Remember(s.w)
	m.Freed += o.Bytes
	_ = m.Save(s.w)
	o.Before, o.After, o.Freed = before, after, m.Freed
	s.mu.Lock()
	s.outcome = &o
	s.mu.Unlock()
}

func (s *server) each(what string, ids []string, do func(core.Bundle) error) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	o := Outcome{What: what, Failed: []Failure{}}
	for _, b := range core.Waiting(s.w) {
		if !want[b.ID] {
			continue
		}
		if err := do(b); err != nil {
			o.Failed = append(o.Failed, Failure{b.Name, err.Error()})
			continue
		}
		o.Count++
		o.Bytes += b.Size
	}
	s.mu.Lock()
	s.outcome = &o
	s.mu.Unlock()
}

func (s *server) parts(p []core.Part) {
	s.mu.Lock()
	if s.busy != nil && s.busy.What == "map" {
		b := *s.busy
		b.Parts = p
		s.busy = &b
	}
	s.mu.Unlock()
}

func (s *server) aim(of int64) {
	s.mu.Lock()
	if s.busy != nil {
		b := *s.busy
		b.Of = of
		s.busy = &b
	}
	s.mu.Unlock()
}

// freeze packs the chosen projects one after another. A project that fails stays as it was.
func (s *server) freeze(ids []string) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	s.mu.Lock()
	all := s.cold
	s.mu.Unlock()
	o := Outcome{What: "freeze", Failed: []Failure{}}
	rest, work := []core.Cold{}, int64(0)
	for _, c := range all {
		if want[c.ID] {
			work += 2 * c.Size
		}
	}
	s.aim(work)
	for _, c := range all {
		if want[c.ID] {
			b, ice, err := core.Freeze(s.w, c, func(p string, n int64) { s.at(p, n, false) })
			if err == nil {
				o.Count++
				o.Bytes += max(0, b.Size-ice.Packed)
				continue
			}
			o.Failed = append(o.Failed, Failure{c.Name, err.Error()})
		}
		rest = append(rest, c)
	}
	s.mu.Lock()
	s.cold, s.outcome = rest, &o
	s.mu.Unlock()
}

// thaw puts frozen projects back, or takes away the zips of those that are back already.
func (s *server) thaw(what string, ids []string) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	o := Outcome{What: what, Failed: []Failure{}}
	var chosen []core.Ice
	work := int64(0)
	for _, i := range core.Frozen(s.w) {
		if want[i.ID] {
			chosen = append(chosen, i)
			work += i.Size
		}
	}
	if what == "thaw" {
		work *= 3
	}
	s.aim(work)
	for _, i := range chosen {
		note := func(p string, n int64) { s.at(p, n, false) }
		var err error
		at := i.From
		if what == "thaw" {
			at, err = core.Thaw(s.w, i, note)
		} else {
			_, err = core.Retire(s.w, i, note)
		}
		if err != nil {
			o.Failed = append(o.Failed, Failure{i.Name, err.Error()})
			continue
		}
		o.Name = at
		o.Count++
		o.Bytes += i.Size
	}
	s.mu.Lock()
	s.outcome = &o
	s.mu.Unlock()
}

// show opens Explorer on something the app itself has listed, never on a path that came from the window.
func (s *server) show(id string, names []string) bool {
	path := ""
	if strings.HasPrefix(id, "ice:") {
		for _, i := range core.Frozen(s.w) {
			if i.ID == id {
				path = i.File()
			}
		}
	}
	s.mu.Lock()
	if s.index != nil && strings.HasPrefix(id, "found:") {
		path = s.index.At(id)
	}
	for _, c := range s.cold {
		if c.ID == id {
			path = c.Path
		}
	}
	if id == "map" {
		if s.tree != nil && s.tree.At(names) != nil {
			path = filepath.Join(append([]string{s.w.Drive}, names...)...)
		}
	} else {
		for _, it := range append(append(append([]core.Item{}, s.items...), s.remains...), s.agents...) {
			if it.ID == id {
				path = it.Path
			}
		}
	}
	for _, c := range s.copies {
		for _, it := range c.Files {
			if it.ID == id {
				path = it.Path
			}
		}
	}
	if path == "" {
		path = s.pictured(id)
	}
	s.mu.Unlock()
	return path != "" && reveal(path) == nil
}

// pictured gives the file of a picture that stands in the list. The caller holds the lock.
func (s *server) pictured(id string) string {
	for _, c := range s.alike {
		for _, it := range c.Files {
			if it.ID == id {
				return it.Path
			}
		}
	}
	return ""
}

// opening keeps the number of pictures made small at once in check.
var opening = make(chan struct{}, 3)

func (s *server) photo(w http.ResponseWriter, id string, big bool) {
	s.mu.Lock()
	path := s.pictured(id)
	s.mu.Unlock()
	if path == "" {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	opening <- struct{}{}
	defer func() { <-opening }()
	most := 320
	if big {
		most = 1400
	}
	data, err := core.Preview(path, most)
	if err != nil {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// Kept only as long as the window is open.
	w.Header().Set("Cache-Control", "private, max-age=600")
	_, _ = w.Write(data)
}

type Part struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Dir  bool   `json:"dir"`
	Note string `json:"note"`
	// Section can clean at least a part of it.
	Section string `json:"section"`
	// Grown since the last look, when that is known.
	Grown  *int64 `json:"grown"`
	Denied bool   `json:"denied"`
}

type Level struct {
	Names  []string   `json:"names"`
	Size   int64      `json:"size"`
	Parts  []Part     `json:"parts"`
	Rest   int64      `json:"rest"`
	Closed int64      `json:"closed"`
	Before *time.Time `json:"before"`
}

func (s *server) level(names []string) *Level {
	total, free := core.Space(s.w.Drive)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tree == nil {
		return nil
	}
	n := s.tree.At(names)
	if n == nil {
		return nil
	}
	l := &Level{Names: append([]string{}, names...), Size: n.Size, Parts: []Part{}, Rest: n.Rest}
	if len(names) == 0 {
		l.Closed = max(0, total-free-n.Size)
	}
	if s.before != nil {
		l.Before = &s.before.When
	}
	key := ""
	for _, x := range names {
		key += "/" + strings.ToLower(x)
	}
	for _, c := range n.Children {
		p := Part{Name: c.Name, Size: c.Size, Dir: c.Dir, Denied: c.Denied}
		p.Note, p.Section = s.explain(append(append([]string{}, names...), c.Name))
		if s.before != nil {
			if was, ok := s.before.Sizes[key+"/"+strings.ToLower(c.Name)]; ok && c.Size-was >= 50_000_000 {
				g := c.Size - was
				p.Grown = &g
			}
		}
		l.Parts = append(l.Parts, p)
	}
	return l
}

// Plain words for folders everybody has and nobody knows.
var known = map[string]string{
	"windows":                            "Windowsning özi, tegilmasin",
	"windows/winsxs":                     "Windows qismlari. Qölda öçirilsa, Windows buziladi",
	"windows/installer":                  "Örnatilgan dasturlarni yangilaş va öçiriş uçun kerak. Tegilmasin",
	"windows/system32":                   "Windowsning özi, tegilmasin",
	"windows/softwaredistribution":       "Windows yangilanişlari. Sozlamalardan tozalanadi",
	"windows.old":                        "Yangilanişdan oldingi Windows. Sozlamalardan öçiriladi",
	"program files":                      "Örnatilgan dasturlar. “Dasturlar” bölimidan öçiring",
	"program files (x86)":                "Örnatilgan dasturlar. “Dasturlar” bölimidan öçiring",
	"programdata":                        "Dasturlarning umumiy maʼlumotlari",
	"programdata/package cache":          "Örnatuvçilar, dasturni tuzatiş va öçirişga kerak",
	"users":                              "Foydalanuvçilar papkalari",
	"pagefile.sys":                       "Xotira yetmaganda Windows işlatadi",
	"swapfile.sys":                       "Xotira yetmaganda Windows işlatadi",
	"hiberfil.sys":                       "Gibernatsiya va tez yoqiliş uçun",
	"$recycle.bin":                       "Windows Savati",
	"system volume information":          "Tizimni tiklaş nuqtalari",
	"~/appdata":                          "Dasturlaringizning maʼlumotlari va keşi",
	"~/appdata/local":                    "Dasturlarning şu kompyuterdagi maʼlumotlari va keşi",
	"~/appdata/local/temp":               "Vaqtinça fayllar",
	"~/appdata/local/packages":           "Microsoft Store ilovalari maʼlumotlari",
	"~/appdata/local/chinni":             "Çinniga tegişli, tozalangan narsalar şu yerdagi Savatda turadi",
	"~/appdata/roaming":                  "Dasturlarning sozlama va maʼlumotlari",
	"~/appdata/roaming/telegram desktop": "Telegram suhbatlari va rasm-video keşi",
	"~/appdata/local/android":            "Android SDK",
	"~/.gradle":                          "Android va Java loyihalarining keşi",
	"~/.android":                         "Android emulyatorlari",
	"~/chinni muzlatgich":                "Siqib qöyilgan loyihalaringiz, “Muzlatgich” bölimidan qaytariladi",
	"~/downloads":                        "Yuklab olingan fayllaringiz",
}

func (s *server) explain(names []string) (note, section string) {
	path := filepath.Join(append([]string{s.w.Drive}, names...)...)
	note = known[strings.ToLower(strings.Join(names, "/"))]
	home := strings.TrimSuffix(s.w.Home, string(filepath.Separator)) + string(filepath.Separator)
	if len(path) > len(home) && strings.EqualFold(path[:len(home)], home) {
		note = known["~/"+strings.ToLower(filepath.ToSlash(path[len(home):]))]
	}
	if len(names) == 1 && strings.HasPrefix(strings.ToLower(names[0]), "program files") {
		return note, core.Programs
	}
	if core.Same(path, s.w.Own()) {
		return note, "basket"
	}
	most := int64(0)
	for _, it := range s.items {
		for _, p := range it.Pieces {
			if (core.Same(p.Path, path) || core.Inside(p.Path, path) || core.Inside(path, p.Path)) && p.Size > most {
				most, section = p.Size, it.Section
			}
		}
	}
	return note, section
}

// changed wakes every open window.
func (s *server) changed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.windows {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (s *server) events(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	c := make(chan struct{}, 1)
	c <- struct{}{}
	s.mu.Lock()
	s.windows[c] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.windows, c)
		s.seen = time.Now()
		s.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	var last Busy
	lastSent := time.Now()
	put := func(kind string, v any) bool {
		data, _ := json.Marshal(v)
		_, err := w.Write([]byte("event: " + kind + "\ndata: " + string(data) + "\n\n"))
		f.Flush()
		lastSent = time.Now()
		return err == nil
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-c:
			s.mu.Lock()
			moved := s.moved
			s.mu.Unlock()
			if moved {
				put("moved", 0)
				return
			}
			if !put("changed", 0) {
				return
			}
		case <-tick.C:
			s.mu.Lock()
			var now Busy
			if s.busy != nil {
				now = *s.busy
			}
			s.mu.Unlock()
			if !reflect.DeepEqual(now, last) && now.What != "" {
				last = now
				if !put("busy", now) {
					return
				}
			} else if time.Since(lastSent) > 10*time.Second && !put("alive", 0) {
				return
			}
		}
	}
}

// waitUntilClosed returns when no window has been open for a while and nothing is being moved.
func (s *server) waitUntilClosed() {
	for {
		time.Sleep(time.Second)
		s.mu.Lock()
		if s.moved {
			s.mu.Unlock()
			// The window still has to hear of it.
			time.Sleep(2 * time.Second)
			return
		}
		moving := s.busy != nil && s.busy.What != "scan" && s.busy.What != "map" && s.busy.What != "copies" && s.busy.What != "alike" && s.busy.What != "apps" && s.busy.What != "cold" && s.busy.What != "agents" && s.busy.What != "index" && s.busy.What != "uninstall"
		// The first window may be slow to come.
		done := len(s.windows) == 0 && !moving && time.Since(s.seen) > 20*time.Second
		s.mu.Unlock()
		if done {
			return
		}
	}
}

func (s *server) listApps() {
	list, err := core.Apps(s.w, func(p string, n int64) { s.at(p, n, false) })
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.outcome = &Outcome{What: "apps", Failed: []Failure{{"Dasturlar", err.Error()}}}
		return
	}
	if list == nil {
		list = []core.App{}
	}
	s.apps = list
}

// uninstall starts the program's own uninstaller, waits until the program is no longer registered and then looks for what it left.
func (s *server) uninstall(id string) {
	var app *core.App
	s.mu.Lock()
	s.stopped, s.remains, s.leftBy = false, nil, ""
	for i := range s.apps {
		if s.apps[i].ID == id {
			app = &s.apps[i]
		}
	}
	s.mu.Unlock()
	o := Outcome{What: "uninstall", Failed: []Failure{}}
	defer func() {
		s.mu.Lock()
		s.outcome = &o
		s.mu.Unlock()
	}()
	if app == nil {
		o.Failed = append(o.Failed, Failure{"Dastur", core.ErrMissing.Error()})
		return
	}
	a := *app
	o.Name = a.Name
	s.at(a.Name, 0, true)
	fail := func(err error) { o.Failed = append(o.Failed, Failure{a.Name, err.Error()}) }
	if open, _ := a.Open(s.w); open {
		fail(core.ErrOpen)
		return
	}
	file, args, ok := a.Uninstaller()
	if !ok {
		fail(errors.New("Öçirgiçi topilmadi, Windows sozlamalaridan öçiring"))
		return
	}
	if !core.Gone(s.w, a) {
		if err := runUninstaller(file, args, func() bool { return core.Gone(s.w, a) }, s.isStopped); err != nil {
			fail(err)
			return
		}
	}
	if !core.Gone(s.w, a) {
		fail(errors.New("Öçiriş oxiriga yetmadi, dastur joyida"))
		return
	}
	left, err := core.Leftovers(s.w, a)
	if err != nil {
		fail(err)
	}
	o.Count = 1
	s.mu.Lock()
	rest := []core.App{}
	for _, x := range s.apps {
		if x.ID != a.ID {
			rest = append(rest, x)
		}
	}
	s.apps, s.remains, s.leftBy = rest, left, a.Name
	o.Left = len(left)
	s.mu.Unlock()
}

// isStopped: the person no longer wants to wait.
func (s *server) isStopped() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopped
}

// tool lets Windows clean its own things and tells how much came free.
func (s *server) tool(what string) {
	_, before := core.Space(s.w.Drive)
	o := Outcome{What: "tool", Failed: []Failure{}}
	if err := runTool(what); err != nil {
		o.Failed = append(o.Failed, Failure{"Windows", err.Error()})
	} else {
		_, after := core.Space(s.w.Drive)
		o.Count, o.Bytes = 1, max(0, after-before)
	}
	s.mu.Lock()
	s.outcome = &o
	s.mu.Unlock()
}

// squeeze shrinks the disk of Linux or Docker.
func (s *server) squeeze(id string) {
	o := Outcome{What: "squeeze", Failed: []Failure{}}
	defer func() {
		s.mu.Lock()
		s.outcome = &o
		s.mu.Unlock()
	}()
	name := "Disk"
	for _, v := range core.Virtuals(s.w) {
		if v.ID == id {
			name = v.Name
		}
	}
	// A disk is not rewritten on a battery that may run out.
	if onBattery() {
		o.Failed = append(o.Failed, Failure{name, "Avval kompyuterni quvvatga ulang"})
		return
	}
	const whole = 1000
	s.aim(whole)
	freed, thorough, err := core.Squeeze(s.w, id, func(path string, share float64) { s.at(path, int64(share*whole), true) })
	o.Bytes, o.Name = freed, name
	if err != nil {
		o.Failed = append(o.Failed, Failure{name, err.Error()})
	} else {
		o.Count = 1
		if !thorough {
			o.News = []string{"Docker yopiq edi. U oçiq turganda siqilsa, köproq joy böşaşi mumkin."}
		}
	}
	s.mu.Lock()
	hints := append([]core.Hint{}, s.hints...)
	s.mu.Unlock()
	for i := range hints {
		for _, v := range core.Virtuals(s.w) {
			if hints[i].ID == core.Squeezing+v.ID {
				hints[i].Size = v.Size
			}
		}
	}
	s.mu.Lock()
	s.hints = hints
	s.mu.Unlock()
}
