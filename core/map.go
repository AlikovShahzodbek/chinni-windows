package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Node is a folder or a big file on the map of the disk.
type Node struct {
	Name     string
	Dir      bool
	Size     int64
	Denied   bool
	Children []*Node
	// Rest is what the small things in it take together.
	Rest int64
}

const (
	mapFrom = 5_000_000
	mapMost = 60
)

// Map adds up the whole disk. Nothing is changed.
func Map(root string, progress Progress) *Node {
	var found atomic.Int64
	// Most of the time goes to waiting for the disk, so many folders are asked for at once.
	readers := make(chan struct{}, 32)
	var read func(path string, e Entry, depth int) *Node
	read = func(path string, e Entry, depth int) *Node {
		n := &Node{Name: e.Name, Dir: true}
		list, err := List(path)
		n.Denied = err != nil
		if progress != nil && depth < 6 {
			progress(path, found.Load())
		}
		var wg sync.WaitGroup
		kids := make([]*Node, len(list))
		for i, c := range list {
			switch {
			case c.Link:
			case !c.Dir:
				n.Size += c.Size
				found.Add(c.Size)
				if c.Size >= mapFrom {
					kids[i] = &Node{Name: c.Name, Size: c.Size}
				} else {
					n.Rest += c.Size
				}
			default:
				next := filepath.Join(path, c.Name)
				select {
				case readers <- struct{}{}:
					wg.Add(1)
					go func() {
						defer func() { <-readers; wg.Done() }()
						kids[i] = read(next, c, depth+1)
					}()
				default:
					kids[i] = read(next, c, depth+1)
				}
			}
		}
		wg.Wait()
		for _, k := range kids {
			if k == nil {
				continue
			}
			if k.Dir {
				n.Size += k.Size
			}
			if k.Size >= mapFrom || (k.Denied && depth < 2) {
				n.Children = append(n.Children, k)
			} else {
				n.Rest += k.Size
			}
		}
		sort.Slice(n.Children, func(i, j int) bool { return n.Children[i].Size > n.Children[j].Size })
		if len(n.Children) > mapMost {
			for _, k := range n.Children[mapMost:] {
				n.Rest += k.Size
			}
			n.Children = append([]*Node{}, n.Children[:mapMost]...)
		}
		return n
	}
	return read(root, Entry{Name: root, Dir: true}, 0)
}

// At finds a folder by the names that lead to it.
func (n *Node) At(names []string) *Node {
	for _, name := range names {
		var next *Node
		for _, c := range n.Children {
			if c.Name == name {
				next = c
			}
		}
		if next == nil {
			return nil
		}
		n = next
	}
	return n
}

// Snapshot keeps the big folders of one look at the disk, to tell next time what has grown.
type Snapshot struct {
	When  time.Time        `json:"when"`
	Sizes map[string]int64 `json:"sizes"`
}

func (n *Node) Snapshot() Snapshot {
	s := Snapshot{When: time.Now(), Sizes: map[string]int64{}}
	var walk func(n *Node, key string, depth int)
	walk = func(n *Node, key string, depth int) {
		for _, c := range n.Children {
			if c.Size < 50_000_000 {
				continue
			}
			k := key + "/" + strings.ToLower(c.Name)
			s.Sizes[k] = c.Size
			if depth < 7 {
				walk(c, k, depth+1)
			}
		}
	}
	walk(n, "", 0)
	return s
}

// Day is how much was free on one day.
type Day struct {
	Date string `json:"date"`
	Free int64  `json:"free"`
}

// Memory is what the app remembers between runs.
type Memory struct {
	Days     []Day     `json:"days"`
	Map      *Snapshot `json:"map,omitempty"`
	Notified time.Time `json:"notified"`
	// Checked is when the weekly look was last taken.
	Checked time.Time `json:"checked"`
}

func (w Workspace) memory() string { return filepath.Join(w.Own(), "xotira.json") }

func Remember(w Workspace) Memory {
	var m Memory
	if data, err := os.ReadFile(w.memory()); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}

func (m Memory) Save(w Workspace) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(w.Own(), 0o700); err != nil {
		return err
	}
	tmp := w.memory() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, w.memory())
}

// Note writes down today's free space, one line a day.
func (m *Memory) Note(now time.Time, free int64) {
	d := now.Format("2006-01-02")
	if n := len(m.Days); n > 0 && m.Days[n-1].Date == d {
		m.Days[n-1].Free = free
		return
	}
	m.Days = append(m.Days, Day{d, free})
	if len(m.Days) > 120 {
		m.Days = m.Days[len(m.Days)-120:]
	}
}

// ShouldTell decides whether a full disk is worth a word: rarely, and only when something can be done.
func ShouldTell(total, free, safe int64, last, now time.Time) bool {
	if total <= 0 || now.Sub(last) < 3*day {
		return false
	}
	share := float64(free) / float64(total)
	return share < 0.10 || (share < 0.20 && safe >= WorthCleaning)
}

// WeekIsOver tells whether it is time for the weekly look.
func WeekIsOver(checked, now time.Time) bool { return now.Sub(checked) >= 7*day }

// WorthCleaning: less than this is not worth disturbing anybody for.
const WorthCleaning = 1_000_000_000
