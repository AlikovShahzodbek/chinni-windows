package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// traceDays back the first reading can tell: Windows keeps when each file came.
	traceDays = 30
	keepDays  = 90
	// worthADay: smaller changes wait until they add up.
	worthADay = 20_000_000
	dateForm  = "2006-01-02"
	restKey   = "-"
	restName  = "Boşqa mayda narsalar"
)

// tally adds up one reading of the disk by whom things belong to.
type tally struct {
	w     Workspace
	since time.Time
	mu    sync.Mutex
	size  map[string]int64
	// came is what is on the disk now by the day it was made.
	came   map[string]map[string]int64
	denied map[string]bool
}

func newTally(w Workspace, now time.Time) *tally {
	y, m, d := now.AddDate(0, 0, 1-traceDays).Date()
	return &tally{w: w, since: time.Date(y, m, d, 0, 0, 0, 0, now.Location()), size: map[string]int64{}, came: map[string]map[string]int64{}, denied: map[string]bool{}}
}

// Reading is the disk at one moment.
type Reading struct {
	When  time.Time        `json:"when"`
	Sizes map[string]int64 `json:"sizes"`
	// Way tells how it was counted. Since the first way the files that Windows keeps under two names are counted once.
	Way int `json:"way,omitempty"`

	came   map[string]map[string]int64
	denied map[string]bool
	names  map[string]Owner
}

// Owner is a program, a folder of the person or Windows itself.
type Owner struct {
	Name string `json:"name"`
	// Names lead to its biggest folder on the map.
	Names []string `json:"names"`
}

// makers have folders with many programs in them.
var makers = map[string]bool{"google": true, "microsoft": true, "jetbrains": true, "mozilla": true, "adobe": true, "nvidia": true, "nvidia corporation": true, "yandex": true, "unity": true, "apple computer": true, "epic games": true}

var ofWindows = map[string]bool{"windows": true, "windows.old": true, "recovery": true, "system volume information": true, "$winreagent": true, "$windows.~bt": true, "$windows.~ws": true, "$sysreset": true, "perflogs": true,
	"boot": true, "efi": true, "msocache": true, "bootmgr": true, "config.msi": true, "intel": true, "documents and settings": true}

var homeFolders = map[string]string{"downloads": "Yuklanmalar", "documents": "Hujjatlar", "desktop": "Iş stoli", "pictures": "Rasmlar", "videos": "Videolar", "music": "Musiqa"}

// owner tells whose the folder is that these names lead to. Until it is settled, what lies deeper may be somebody else's.
func (t *tally) owner(names []string) (who string, settled bool) {
	name := func(n string, upTo int, done bool) (string, bool) {
		return n + "\x00" + strings.Join(names[:upTo], "\x00"), done
	}
	low := make([]string, len(names))
	for i, n := range names {
		low[i] = strings.ToLower(n)
	}
	// program is for places where every folder is a program. at is where its name stands.
	program := func(at int) (string, bool) {
		if len(names) <= at {
			return name(names[at-1], at, false)
		}
		n := names[at]
		if !makers[low[at]] {
			return name(n, at+1, true)
		}
		if len(names) == at+1 {
			return name(n, at+1, false)
		}
		child := names[at+1]
		if low[at] == "microsoft" && (low[at+1] == "windows" || low[at+1] == "search" || strings.HasPrefix(low[at+1], "windows")) {
			return name("Windows", at+2, true)
		}
		if strings.HasPrefix(strings.ToLower(child), low[at]) {
			return name(child, at+2, true)
		}
		return name(n+" "+child, at+2, true)
	}
	switch top := low[0]; {
	case ofWindows[top]:
		return name("Windows", 1, true)
	case top == "pagefile.sys", top == "hiberfil.sys", top == "swapfile.sys":
		return name("Windows xotira fayllari", 1, true)
	case top == "$recycle.bin":
		return name("Windows Savati", 1, true)
	case strings.HasPrefix(top, "program files"), top == "programdata":
		if len(names) > 1 && (low[1] == "package cache" || low[1] == "windowsapps" || strings.HasPrefix(low[1], "windows ") || low[1] == "common files") {
			return name(names[1], 2, true)
		}
		return program(1)
	case top != "users":
		return name(names[0], 1, true)
	}
	home, _ := below(t.w.Home, t.w.Drive)
	if len(names) < 2 {
		return name(names[0], 1, false)
	}
	if len(home) != 2 || !strings.EqualFold(home[1], names[1]) {
		return name("Boşqa foydalanuvçi: "+names[1], 2, true)
	}
	if len(names) == 2 {
		return name("Foydalanuvçi papkasi", 2, false)
	}
	if low[2] != "appdata" {
		if n := homeFolders[low[2]]; n != "" {
			return name(n, 3, true)
		}
		return name(strings.TrimPrefix(names[2], "."), 3, true)
	}
	if len(names) < 5 {
		return name("AppData", len(names), false)
	}
	switch low[4] {
	case "temp":
		return name("Vaqtinça fayllar", 5, true)
	case "chinni":
		return name("Çinni Savati", 5, true)
	case "programs":
		return program(5)
	case "packages":
		if len(names) == 5 {
			return name("Store ilovalari", 5, false)
		}
		// "Microsoft.WindowsTerminal_8wekyb3d8bbwe".
		n, _, _ := strings.Cut(names[5], "_")
		if _, after, ok := strings.Cut(n, "."); ok && after != "" {
			n = after
		}
		return name(n, 6, true)
	}
	return program(4)
}

// add takes in the files that lie directly in one folder.
func (t *tally) add(who string, size int64, came map[string]int64, denied bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.size[who] += size
	if denied {
		t.denied[who] = true
	}
	for d, n := range came {
		if t.came[who] == nil {
			t.came[who] = map[string]int64{}
		}
		t.came[who][d] += n
	}
}

// reading puts together what one program keeps in several places.
func (t *tally) reading(now time.Time) Reading {
	r := Reading{Way: 1, When: now, Sizes: map[string]int64{}, came: map[string]map[string]int64{}, denied: map[string]bool{}, names: map[string]Owner{}}
	var all []string
	for who := range t.size {
		all = append(all, who)
	}
	sort.Slice(all, func(i, j int) bool {
		if t.size[all[i]] != t.size[all[j]] {
			return t.size[all[i]] > t.size[all[j]]
		}
		return all[i] < all[j]
	})
	for _, who := range all {
		p := strings.Split(who, "\x00")
		key := plain(p[0])
		if key == "" {
			key = strings.ToLower(p[0])
		}
		if _, ok := r.names[key]; !ok {
			r.names[key] = Owner{p[0], p[1:]}
		}
		r.Sizes[key] += t.size[who]
		if t.denied[who] {
			r.denied[key] = true
		}
		for d, n := range t.came[who] {
			if r.came[key] == nil {
				r.came[key] = map[string]int64{}
			}
			r.came[key][d] += n
		}
	}
	return r
}

// Survey reads the whole disk once, for the map and for the diary. quiet takes its time and leaves the disk to others.
func Survey(w Workspace, quiet bool, live *Tide, progress Progress) (*Node, Reading) {
	now := time.Now()
	t := newTally(w, now)
	n := 32
	if quiet {
		n = 3
	}
	tree := read(w.Drive, n, t, live, progress)
	return tree, t.reading(now)
}

// Page is one day: what grew (or shrank, below zero) and by how much.
type Page struct {
	Changes map[string]int64 `json:"changes"`
	// Traced is worked out afterwards from the dates of the files that are still there.
	Traced bool `json:"traced,omitempty"`
}

// Diary remembers day by day what took the disk. It stays on this PC.
type Diary struct {
	Last   *Reading         `json:"last"`
	Days   map[string]*Page `json:"days"`
	Owners map[string]Owner `json:"owners"`
}

func (w Workspace) diary() string { return filepath.Join(w.Own(), "tarix.json") }

func OpenDiary(w Workspace) Diary {
	d := Diary{}
	if data, err := os.ReadFile(w.diary()); err == nil && json.Unmarshal(data, &d) != nil {
		d = Diary{}
	}
	if d.Days == nil {
		d.Days = map[string]*Page{}
	}
	if d.Owners == nil {
		d.Owners = map[string]Owner{}
	}
	return d
}

func (d Diary) Save(w Workspace) error { return saveJSON(w, w.diary(), d) }

func (d *Diary) change(date, key string, n int64, traced bool) {
	p := d.Days[date]
	if p == nil {
		p = &Page{Changes: map[string]int64{}, Traced: traced}
		d.Days[date] = p
	}
	p.Changes[key] += n
}

// Note writes a reading down. The first one is traced back from the dates of the files; later ones are compared with the one before.
func (d *Diary) Note(r Reading) {
	today := r.When.Format(dateForm)
	for k, o := range r.names {
		d.Owners[k] = o
	}
	if d.Last == nil {
		for key, days := range r.came {
			for date, n := range days {
				if n >= worthADay {
					d.change(date, key, n, true)
				} else if n > 0 {
					d.change(date, restKey, n, true)
				}
			}
		}
	} else {
		before := d.Last.When.Format(dateForm)
		for key := range d.Last.Sizes {
			if _, ok := r.Sizes[key]; !ok {
				r.Sizes[key] = 0
			}
		}
		for key, size := range r.Sizes {
			was := d.Last.Sizes[key]
			if key == "windows" && d.Last.Way != r.Way {
				// Counted in another way, not grown and not shrunk.
				continue
			}
			grew := size - was
			switch {
			case grew < 0 && r.denied[key], grew < worthADay && grew > -worthADay:
				// Not opened this time is not gone, and little by little adds up.
				r.Sizes[key] = was
			case grew < 0:
				d.change(today, key, grew, false)
			default:
				left := grew
				var came int64
				for date, n := range r.came[key] {
					if date > before && date < today {
						came += n
					}
				}
				for date, n := range r.came[key] {
					if date > before && date < today && n > 0 {
						if came > grew {
							n = int64(float64(n) / float64(came) * float64(grew))
						}
						n = min(n, left)
						d.change(date, key, n, false)
						left -= n
					}
				}
				if left > 0 {
					d.change(today, key, left, false)
				}
			}
		}
	}
	for key, n := range r.Sizes {
		if n == 0 {
			delete(r.Sizes, key)
		}
	}
	d.Last = &r
	oldest := r.When.AddDate(0, 0, -keepDays).Format(dateForm)
	used := map[string]bool{}
	for date, p := range d.Days {
		if date < oldest {
			delete(d.Days, date)
			continue
		}
		for k := range p.Changes {
			used[k] = true
		}
	}
	for k := range d.Owners {
		if _, there := r.Sizes[k]; !there && !used[k] {
			delete(d.Owners, k)
		}
	}
}

// DiaryDue tells whether it is time for the daily reading. It is never begun for a person who has not asked for it once.
func (d Diary) Due(now time.Time, battery bool) bool {
	if d.Last == nil {
		return false
	}
	wait := 20 * time.Hour
	if battery {
		wait = 72 * time.Hour
	}
	return now.Sub(d.Last.When) >= wait
}

type Change struct {
	Owner
	Size int64 `json:"size"`
}

type HistoryDay struct {
	Date string `json:"date"`
	// Grew is what came that day, without what went.
	Grew   int64    `json:"grew"`
	Who    []Change `json:"who"`
	Traced bool     `json:"traced"`
}

type History struct {
	Read  time.Time    `json:"read"`
	Days  []HistoryDay `json:"days"`
	Month []Change     `json:"month"`
	Fill  Fill         `json:"fill"`
}

const mostRows = 12

func (d Diary) rows(changes map[string]int64) []Change {
	out := []Change{}
	for k, n := range changes {
		if n < worthADay && n > -worthADay && k != restKey {
			continue
		}
		o := d.Owners[k]
		if k == restKey {
			o = Owner{Name: restName}
		}
		out = append(out, Change{o, n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Size != out[j].Size {
			return out[i].Size > out[j].Size
		}
		return out[i].Name < out[j].Name
	})
	// What went stands at the end; of a long list the middle is of least interest.
	if n := len(out); n > mostRows {
		sort.SliceStable(out, func(i, j int) bool { return abs(out[i].Size) > abs(out[j].Size) })
		out = out[:mostRows]
		sort.SliceStable(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	}
	return out
}

func abs(n int64) int64 { return max(n, -n) }

// History is the last month of the diary, nil before the first reading.
func (d Diary) History(days []Day, now time.Time) *History {
	if d.Last == nil {
		return nil
	}
	h := History{Read: d.Last.When, Fill: Forecast(days, now)}
	month := map[string]int64{}
	for i := traceDays - 1; i >= 0; i-- {
		date := now.AddDate(0, 0, -i).Format(dateForm)
		x := HistoryDay{Date: date, Who: []Change{}}
		if p := d.Days[date]; p != nil {
			x.Traced, x.Who = p.Traced, d.rows(p.Changes)
			for k, n := range p.Changes {
				month[k] += n
				x.Grew += max(0, n)
			}
		}
		h.Days = append(h.Days, x)
	}
	h.Month = d.rows(month)
	return &h
}

// Fill is when the disk will be full if things go on as they have.
type Fill struct {
	// Known is false while there are too few days to tell from.
	Known bool `json:"known"`
	// Days left; -1 when the disk is not filling.
	Days int `json:"days"`
	// Rate is how much goes in a day.
	Rate int64 `json:"rate"`
}

// Forecast looks at the free space of the last month. One big installation is no habit, and a cleaning is no refund.
func Forecast(days []Day, now time.Time) Fill {
	oldest := now.AddDate(0, 0, -traceDays).Format(dateForm)
	var used, biggest int64
	var span, bigSpan, steps int
	var last time.Time
	var free int64
	for _, x := range days {
		when, err := time.Parse(dateForm, x.Date)
		if err != nil || x.Date < oldest {
			continue
		}
		if !last.IsZero() && when.After(last) {
			if n := free - x.Free; n > -5_000_000_000 {
				used += n
				took := int(when.Sub(last).Hours()/24 + .5)
				if n > biggest {
					biggest, bigSpan = n, took
				}
				span += took
				steps++
			}
		}
		last, free = when, x.Free
	}
	if steps < 3 || span < 5 || span == bigSpan || now.Sub(last) > 4*day {
		return Fill{}
	}
	rate := (used - biggest) / int64(span-bigSpan)
	if rate < 100_000_000 {
		return Fill{Known: true, Days: -1}
	}
	return Fill{Known: true, Days: int(free / rate), Rate: rate}
}
