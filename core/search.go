package core

import (
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Found is the place of an ordinary file that the person looked for and chose.
const Found = "found"

const (
	indexMost = 600_000
	shownMost = 200
)

type card struct {
	path, name string
	// plain is the name in one alphabet, above that of its folder.
	plain, above     string
	size             int64
	modified, opened time.Time
	came             time.Time
	// own: in the home folder, where every kind of file is the person's.
	own bool
}

// Index is what the search looks through: names, sizes and dates. What is inside the files is never read.
type Index struct {
	When  time.Time
	cards []card
}

func (x *Index) Len() int { return len(x.cards) }

// BuildIndex lists the person's files on every disk, without those of projects, programs and the cloud.
func BuildIndex(w Workspace, progress Progress) *Index {
	x := &Index{When: time.Now()}
	var walk func(folder, above string, top, own bool)
	walk = func(folder, above string, top, own bool) {
		list, _ := List(folder)
		if !top && !w.isPersonal(folder) && (isProject(list) || isInstalled(list)) {
			return
		}
		progress(folder, 0)
		for _, e := range list {
			full := filepath.Join(folder, e.Name)
			if e.Link || e.Cloud || e.System || len(x.cards) >= indexMost {
				continue
			}
			if _, ok := w.copyRoot(full); !ok {
				continue
			}
			if e.Dir {
				walk(full, fold(e.Name), false, own)
				continue
			}
			c := card{path: full, name: e.Name, plain: fold(e.Name), above: above, size: e.Size, modified: e.Modified, opened: e.Modified, came: e.Modified, own: own}
			for _, t := range []time.Time{e.Accessed, e.Created} {
				if t.After(c.opened) {
					c.opened = t
				}
			}
			if e.Created.After(c.came) {
				c.came = e.Created
			}
			x.cards = append(x.cards, c)
		}
	}
	walk(w.Home, "", true, true)
	for _, d := range w.Others {
		walk(d, "", true, false)
	}
	return x
}

// isInstalled: a program lies here, with libraries beside it.
func isInstalled(list []Entry) bool {
	exe, dll := false, false
	for _, e := range list {
		ext := strings.ToLower(filepath.Ext(e.Name))
		exe = exe || ext == ".exe"
		dll = dll || ext == ".dll"
	}
	return exe && dll
}

// Answer is what came of one search.
type Answer struct {
	Items []Item  `json:"items"`
	Count int     `json:"count"`
	Bytes int64   `json:"bytes"`
	Heard []Heard `json:"heard"`
	// Go is a section that may answer better.
	Go string `json:"go"`
}

// Find answers a sentence. The rows of other sections that fit come along as they are there.
func (x *Index) Find(w Workspace, text string, rows []Item, now time.Time) Answer {
	wish := Hear(text, now)
	a := Answer{Items: []Item{}, Heard: wish.Heard, Go: wish.Go}
	if a.Heard == nil {
		a.Heard = []Heard{}
	}
	words := make([][]string, 0, len(wish.names))
	for _, n := range wish.names {
		words = append(words, x.forms(n, rows))
	}
	other := wish.least > 0 || wish.most > 0 || wish.kind != nil || wish.place != "" || wish.disk != "" || wish.order != byFit || wish.caches || !wish.before.IsZero() || !wish.after.IsZero() || wish.limit > 0
	var known [][]string
	for i, f := range words {
		h := Heard{Text: "nomida “" + wish.names[i] + "”"}
		if f == nil {
			h = Heard{Text: wish.names[i], Dropped: true}
		} else {
			known = append(known, f)
		}
		a.Heard = append(a.Heard, h)
	}
	if len(known) == 0 && !other {
		return a
	}
	type hit struct {
		it  Item
		fit int
		at  time.Time
	}
	var hits []hit
	if !wish.caches {
		for _, c := range x.cards {
			fit, ok := wish.fits(w, c, known)
			if !ok {
				continue
			}
			it := Item{ID: "found:" + strings.ToLower(c.path), Section: Found, Name: c.name, Path: c.path, Note: filepath.Dir(c.path), Size: c.size, LastUsed: c.opened, Verdict: Review, place: Found,
				Pieces: []Piece{{Path: c.path, Size: c.size, Modified: c.modified}}}
			if !c.own && !w.known(c.name) {
				it.Open, it.Note = true, "Qaysi dasturniki ekani nomaʼlum, qölda qarang. "+it.Note
			}
			hits = append(hits, hit{it, fit, c.opened})
		}
	}
	if wish.kind == nil && wish.place == "" && wish.disk == "" && (wish.caches || len(known) > 0) {
		for _, it := range rows {
			if it.Section == Large || (wish.caches && it.Section != Junk && it.Section != Dev) || it.Size < wish.least || (wish.most > 0 && it.Size > wish.most) {
				continue
			}
			if fit, ok := named(fold(it.Name), fold(it.Group), known); ok {
				// The sign of the other section stays there.
				hits = append(hits, hit{it, fit, it.LastUsed})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		p, q := hits[i], hits[j]
		switch wish.order {
		case bySmall:
			return p.it.Size < q.it.Size
		case byOld:
			return p.at.Before(q.at)
		case byNew:
			return p.at.After(q.at)
		case byFit:
			if p.fit != q.fit {
				return p.fit > q.fit
			}
		}
		return p.it.Size > q.it.Size
	})
	if wish.limit > 0 && len(hits) > wish.limit {
		hits = hits[:wish.limit]
	}
	a.Count = len(hits)
	for i, h := range hits {
		a.Bytes += h.it.Size
		if i < shownMost {
			a.Items = append(a.Items, h.it)
		}
	}
	return a
}

// known: a kind of file that people save themselves.
func (w Workspace) known(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ordinary[ext] || pictures[ext]
}

func (q Wish) fits(w Workspace, c card, words [][]string) (int, bool) {
	if c.size < q.least || (q.most > 0 && c.size > q.most) {
		return 0, false
	}
	t := c.came
	if q.opened {
		t = c.opened
	}
	if (!q.before.IsZero() && !t.Before(q.before)) || (!q.after.IsZero() && t.Before(q.after)) {
		return 0, false
	}
	if q.disk != "" && !strings.HasPrefix(strings.ToUpper(filepath.VolumeName(c.path)), q.disk) {
		return 0, false
	}
	if q.place != "" {
		names, in := below(c.path, w.Home)
		if !in || !strings.EqualFold(names[0], q.place) {
			return 0, false
		}
	}
	if q.kind != nil {
		if !q.kind.exts[strings.ToLower(filepath.Ext(c.name))] {
			return 0, false
		}
		marked := len(q.kind.marks) == 0
		for _, m := range q.kind.marks {
			marked = marked || strings.Contains(c.plain, m)
		}
		if !marked {
			return 0, false
		}
	}
	return named(c.plain, c.above, words)
}

// named: every word is in the name, or in that of the folder. The better it stands there, the higher the number.
func named(name, above string, words [][]string) (int, bool) {
	fit := 0
	for _, forms := range words {
		best := 0
		for _, f := range forms {
			if i := strings.Index(name, f); i >= 0 {
				best = max(best, 2)
				if i == 0 || !isLetter(name[i-1]) {
					best = 3
				}
			} else if strings.Contains(above, f) {
				best = max(best, 1)
			}
		}
		if best == 0 {
			return 0, false
		}
		fit += best
	}
	return fit, true
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' }

// forms gives what to look for when this word was said: itself, without its endings, in another language, and only when
// nothing is called so, what it may be a slip of. Nil when nothing fits.
func (x *Index) forms(word string, rows []Item) []string {
	there := func(f string) bool {
		if len(f) < 2 {
			return false
		}
		for i := range x.cards {
			if strings.Contains(x.cards[i].plain, f) || strings.Contains(x.cards[i].above, f) {
				return true
			}
		}
		for _, r := range rows {
			if strings.Contains(fold(r.Name), f) {
				return true
			}
		}
		return false
	}
	var out []string
	for _, group := range meanings {
		for _, m := range group {
			if !isWord(word, m) {
				continue
			}
			for _, o := range group {
				if there(o) {
					out = append(out, o)
				}
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	if there(word) {
		return []string{word}
	}
	for n := len(word) - 1; n >= 3; n-- {
		if onlyEndings(word[n:], 0) && there(word[:n]) {
			return []string{word[:n]}
		}
	}
	if len(word) < 5 {
		return nil
	}
	seen := map[string]bool{}
	for i := range x.cards {
		for _, t := range tokenAt.FindAllString(x.cards[i].plain, -1) {
			if !seen[t] && oneSlip(word, t) {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// oneSlip: one letter is wrong, missing, extra, or two have changed places.
func oneSlip(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 || a[0] != b[0] {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) != len(b) {
		return a[i:] == b[i+1:]
	}
	if i == len(a) || a[i+1:] == b[i+1:] {
		return true
	}
	return i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
}

// Pick gives the rows of these files, to be moved.
func (x *Index) Pick(w Workspace, ids map[string]bool) []Item {
	var out []Item
	for _, c := range x.cards {
		if id := "found:" + strings.ToLower(c.path); ids[id] && (c.own || w.known(c.name)) {
			out = append(out, Item{ID: id, Section: Found, Name: c.name, Path: c.path, Size: c.size, Verdict: Review, place: Found, Pieces: []Piece{{Path: c.path, Size: c.size, Modified: c.modified}}})
		}
	}
	return out
}

// Without gives the list with the files that are gone left out. The old one may still be read by a search.
func (x *Index) Without(gone map[string]bool) *Index {
	rest := make([]card, 0, len(x.cards))
	for _, c := range x.cards {
		if !gone[strings.ToLower(c.path)] {
			rest = append(rest, c)
		}
	}
	return &Index{When: x.When, cards: rest}
}

// At gives the path of one row, for Explorer.
func (x *Index) At(id string) string {
	for _, c := range x.cards {
		if "found:"+strings.ToLower(c.path) == id {
			return c.path
		}
	}
	return ""
}
