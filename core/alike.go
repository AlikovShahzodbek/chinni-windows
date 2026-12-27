package core

import (
	"fmt"
	"image"
	"math"
	count "math/bits"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Alike is the place of pictures that show the same thing without being the same file: a row of shots, a smaller copy, a copy from a messenger.
const Alike = "alike"

const (
	alikeFrom  = 15_000
	alikeSide  = 300
	alikeMost  = 300
	alikeCells = 16
)

// AlikeSet is pictures that look the same. The first is the one best kept.
type AlikeSet struct {
	// Spare is what comes free when only the first stays.
	Spare int64  `json:"spare"`
	Files []Item `json:"files"`
}

// Pictures this app can open. HEIC of the iPhone is not among them.
var readable = kinds("jpg jpeg png webp bmp gif")
var unreadable = kinds("heic heif")

var screenName = regexp.MustCompile(`(?i)screen|skrin|снимок|ekran|scan|скан`)

// face is how a picture looks, in a few numbers.
type face struct {
	found
	size  image.Point
	taken time.Time
	// steps tells for 128 pairs of neighbouring spots which one is brighter.
	steps [2]uint64
	// gray are its cells with the mean taken away and the spread made equal.
	gray [alikeCells * alikeCells]float32
	// tint is the color of 16 parts.
	tint [48]uint8
	// strict: screens and papers look much alike though they say different things.
	strict bool
}

func glance(f found) (face, error) {
	img, size, c, err := picture(f.path, true)
	if err != nil {
		return face{}, err
	}
	if min(size.X, size.Y) < alikeSide {
		return face{}, errPicture
	}
	out := face{found: f, size: size, taken: c.taken}
	ext := strings.ToLower(filepath.Ext(f.path))
	out.strict = ext == ".png" || ext == ".bmp" || ext == ".gif" || screenName.MatchString(filepath.Base(f.path))
	small := shrink(img, 2*alikeCells, 2*alikeCells, c.turn, 5)
	light := func(x, y, n int) (v float64) {
		for j := range n {
			for i := range n {
				p := small.Pix[small.PixOffset(x*n+i, y*n+j):]
				v += .299*float64(p[0]) + .587*float64(p[1]) + .114*float64(p[2])
			}
		}
		return v / float64(n*n)
	}
	mean, spread := 0.0, 0.0
	for i := range out.gray {
		v := light(i%alikeCells, i/alikeCells, 2)
		out.gray[i] = float32(v)
		mean += v / float64(len(out.gray))
	}
	for _, v := range out.gray {
		spread += (float64(v) - mean) * (float64(v) - mean)
	}
	spread = math.Sqrt(spread)
	// An empty wall or a black shot looks like every other.
	if spread < 6*alikeCells {
		return face{}, errPicture
	}
	for i := range out.gray {
		out.gray[i] = float32((float64(out.gray[i]) - mean) / spread)
	}
	for i := range 64 {
		x, y := i%8, i/8
		// The neighbour of the last one is itself, one cell back.
		if light(x, y, 4) > light((x+1)%8, y, 4) {
			out.steps[0] |= 1 << i
		}
		if light(x, y, 4) > light(x, (y+1)%8, 4) {
			out.steps[1] |= 1 << i
		}
	}
	for i := range 16 {
		var sum [3]int
		for j := range 64 {
			p := small.Pix[small.PixOffset(i%4*8+j%8, i/4*8+j/8):]
			for k := range 3 {
				sum[k] += int(p[k])
			}
		}
		for k := range 3 {
			out.tint[i*3+k] = uint8(sum[k] / 64)
		}
	}
	return out, nil
}

// resembles compares two pictures. Shots of one moment may differ more: somebody has moved.
func resembles(a, b *face) bool {
	apart := count.OnesCount64(a.steps[0]^b.steps[0]) + count.OnesCount64(a.steps[1]^b.steps[1])
	if apart > 30 {
		return false
	}
	shapeA, shapeB := float64(a.size.X)/float64(a.size.Y), float64(b.size.X)/float64(b.size.Y)
	if r := shapeA / shapeB; r < .94 || r > 1.06 {
		// Upright and turned by the mark of the camera.
		if r = shapeA * shapeB; r < .94 || r > 1.06 {
			return false
		}
	}
	same := 0.0
	for i := range a.gray {
		same += float64(a.gray[i]) * float64(b.gray[i])
	}
	tint := 0
	for i := range a.tint {
		tint += max(int(a.tint[i]), int(b.tint[i])) - min(int(a.tint[i]), int(b.tint[i]))
	}
	tint /= len(a.tint)
	if a.strict || b.strict {
		return apart <= 6 && same > .995 && tint <= 4
	}
	together := !a.taken.IsZero() && !b.taken.IsZero() && a.taken.Sub(b.taken).Abs() <= 2*time.Minute
	if together {
		return same > .9 && tint <= 20
	}
	return apart <= 14 && same > .975 && tint <= 14
}

// finer tells which of two pictures is the one to keep: with more points, then with more in the file, then the older.
func finer(a, b *face) bool {
	x, y := a.size.X*a.size.Y, b.size.X*b.size.Y
	if x*20 < y*19 || y*20 < x*19 {
		return x > y
	}
	if a.found.size != b.found.size {
		return a.found.size > b.found.size
	}
	if !a.modified.Equal(b.modified) {
		return a.modified.Before(b.modified)
	}
	return a.path < b.path
}

// ScanAlike looks at the person's pictures on every disk. Nothing is changed. unread counts those of a kind the app cannot open.
func ScanAlike(w Workspace, progress Progress, aim func(int64)) (sets []AlikeSet, unread int) {
	var files []found
	total := int64(0)
	w.ownFiles(progress, func(path string, e Entry) {
		ext := strings.ToLower(filepath.Ext(e.Name))
		switch {
		case unreadable[ext]:
			unread++
		case readable[ext] && e.Size >= alikeFrom:
			files = append(files, found{path, e.Size, e.Modified})
			total += e.Size
		}
	})
	aim(total)
	jobs := make(chan found)
	var faces []*face
	var mu sync.Mutex
	var wg sync.WaitGroup
	// Each open picture may take a hundred megabytes, so not many at once.
	for range min(4, max(1, runtime.NumCPU()/2)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				l, err := glance(f)
				progress(f.path, f.size)
				if err != nil {
					continue
				}
				mu.Lock()
				faces = append(faces, &l)
				mu.Unlock()
			}
		}()
	}
	for _, f := range files {
		jobs <- f
	}
	close(jobs)
	wg.Wait()
	return gather(faces), unread
}

// gather puts pictures together. All of a set look like its first, so a long row of small changes does not end in one heap.
func gather(faces []*face) []AlikeSet {
	sort.Slice(faces, func(i, j int) bool { return finer(faces[i], faces[j]) })
	taken := make([]bool, len(faces))
	out := []AlikeSet{}
	for i, a := range faces {
		if taken[i] {
			continue
		}
		g := []*face{a}
		for j := i + 1; j < len(faces); j++ {
			if !taken[j] && resembles(a, faces[j]) {
				taken[j] = true
				g = append(g, faces[j])
			}
		}
		if len(g) < 2 {
			continue
		}
		s := AlikeSet{}
		for n, f := range g {
			var twins []Piece
			for _, t := range g {
				if t != f {
					twins = append(twins, Piece{Path: t.path, Size: t.found.size, Modified: t.modified})
				}
			}
			when := f.modified
			if !f.taken.IsZero() {
				when = f.taken
			}
			if n > 0 {
				s.Spare += f.found.size
			}
			s.Files = append(s.Files, Item{ID: Alike + ":" + strings.ToLower(f.path), Section: Alike, Group: fmt.Sprintf("%d×%d", f.size.X, f.size.Y), Name: filepath.Base(f.path), Note: filepath.Dir(f.path),
				Size: f.found.size, LastUsed: when, Verdict: Review, Path: f.path, Pieces: []Piece{{f.path, f.found.size, f.modified}}, place: Alike, twins: twins})
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Spare > out[j].Spare })
	if len(out) > alikeMost {
		out = out[:alikeMost]
	}
	return out
}
