package core

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// scene draws soft spots of color: every seed another picture. shift moves one of them, as somebody who walks.
func scene(seed int64, shift float64) *image.RGBA {
	r := rand.New(rand.NewSource(seed))
	type spot struct{ x, y, q, r, g, b float64 }
	var spots []spot
	for range 14 {
		spots = append(spots, spot{r.Float64(), r.Float64(), .05 + r.Float64()*.2, r.Float64() * 255, r.Float64() * 255, r.Float64() * 255})
	}
	spots[0].q, spots[0].x = .06, spots[0].x*.7+shift
	m := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for y := range 480 {
		for x := range 640 {
			c := [3]float64{90, 110, 130}
			for _, s := range spots {
				dx, dy := float64(x)/640-s.x, float64(y)/480-s.y
				k := max(0, 1-(dx*dx+dy*dy)/(s.q*s.q))
				c[0], c[1], c[2] = c[0]+(s.r-c[0])*k, c[1]+(s.g-c[1])*k, c[2]+(s.b-c[2])*k
			}
			n := r.Float64() * 12
			m.SetRGBA(x, y, color.RGBA{uint8(min(255, c[0]+n)), uint8(min(255, c[1]+n)), uint8(min(255, c[2]+n)), 255})
		}
	}
	return m
}

func jpg(m image.Image, quality int) []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, m, &jpeg.Options{Quality: quality})
	return b.Bytes()
}

// withNotes puts in what a camera writes: how to turn it, when it was taken, and a small copy.
func withNotes(data []byte, turn int, taken string, small []byte) []byte {
	o := binary.BigEndian
	entry := func(tag, kind uint16, count, value uint32) []byte {
		b := make([]byte, 12)
		o.PutUint16(b, tag)
		o.PutUint16(b[2:], kind)
		o.PutUint32(b[4:], count)
		if kind == 3 {
			value <<= 16
		}
		o.PutUint32(b[8:], value)
		return b
	}
	t := []byte("MM\x00\x2a\x00\x00\x00\x08")
	// 8: two entries and the way to 38. 38: one entry, ends at 56. 56: the time, 20 letters. 76: two entries, ends at 106.
	t = append(t, 0, 2)
	t = append(append(t, entry(0x0112, 3, 1, uint32(turn))...), entry(0x8769, 4, 1, 38)...)
	t = append(t, 0, 0, 0, 76)
	t = append(append(append(t, 0, 1), entry(0x9003, 2, 20, 56)...), 0, 0, 0, 0)
	t = append(append(t, taken...), 0)
	t = append(append(append(append(t, 0, 2), entry(0x0201, 4, 1, 106)...), entry(0x0202, 4, 1, uint32(len(small)))...), 0, 0, 0, 0)
	t = append(append([]byte("Exif\x00\x00"), t...), small...)
	out := []byte{0xFF, 0xD8, 0xFF, 0xE1, byte((len(t) + 2) >> 8), byte(len(t) + 2)}
	return append(append(out, t...), data[2:]...)
}

func TestPicturesThatLookTheSame(t *testing.T) {
	w := Sandbox(t.TempDir())
	put := func(name string, data []byte) string {
		p := filepath.Join(w.Home, "Pictures", name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := scene(1, 0)
	put("a.jpg", jpg(first, 92))
	put("a-telegram.jpg", jpg(shrink(first, 600, 450, 1, 2), 75))
	// The same shot lying on its side with the mark that stands it up again.
	side := shrink(first, 480, 640, 6, 1)
	put("a-yotgan.jpg", withNotes(jpg(side, 80), 8, "2026:05:01 10:00:00", nil))
	// Two shots of one moment, and the same two without a word of when.
	small := func(m image.Image) []byte { return jpg(shrink(m, 160, 120, 1, 2), 70) }
	put("b1.jpg", withNotes(jpg(scene(2, 0), 90), 1, "2026:05:01 10:00:00", small(scene(2, 0))))
	put("b2.jpg", withNotes(jpg(scene(2, .06), 90), 1, "2026:05:01 10:00:09", small(scene(2, .06))))
	for i := range 6 {
		put("boshqa"+string(rune('0'+i))+".jpg", jpg(scene(int64(10+i), 0), 90))
	}
	put("buzuq.jpg", jpg(first, 92)[:40000])
	put("telefon.heic", make([]byte, 50000))
	// Two pages of writing: alike from afar, but not the same.
	for i := range 2 {
		r, m := rand.New(rand.NewSource(int64(i))), image.NewRGBA(image.Rect(0, 0, 600, 800))
		for y := range 800 {
			for x := range 600 {
				m.Set(x, y, color.White)
			}
		}
		for line := 40; line < 760; line += 20 {
			for x := 40; x < 100+r.Intn(460); x++ {
				for y := range 9 {
					m.SetRGBA(x, line+y, color.RGBA{A: 255, R: uint8(r.Intn(200))})
				}
			}
		}
		var b bytes.Buffer
		_ = png.Encode(&b, m)
		put("sahifa"+string(rune('0'+i))+".png", b.Bytes())
	}
	aimed := int64(0)
	sets, unread := ScanAlike(w, func(string, int64) {}, func(n int64) { aimed = n })
	names := func(s AlikeSet) string {
		var n []string
		for _, f := range s.Files {
			n = append(n, f.Name)
		}
		return strings.Join(n, " ")
	}
	got := map[string]bool{}
	for _, s := range sets {
		got[names(s)] = true
	}
	if len(sets) != 2 || !got["a.jpg a-yotgan.jpg a-telegram.jpg"] || !(got["b1.jpg b2.jpg"] || got["b2.jpg b1.jpg"]) || unread != 1 || aimed == 0 {
		t.Fatalf("%v, unread %d", got, unread)
	}
	for _, s := range sets {
		for _, f := range s.Files {
			if f.Ticked {
				t.Error("ticked beforehand")
			}
		}
		if s.Files[0].Name != "a.jpg" {
			continue
		}
		// One of a set always stays, even when all are asked for.
		for i, f := range s.Files {
			if _, err := MoveAway(w, f); (err != nil) != (i == 2) || (i == 2 && err != ErrLastAlike) {
				t.Error(i, err)
			}
		}
		b := Waiting(w)
		if len(b) != 2 || PutBack(w, b[0].ID) != nil || !Exists(s.Files[1].Path) {
			t.Error("not put back")
		}
	}
	for _, most := range []int{160, 1200} {
		data, err := Preview(filepath.Join(w.Home, "Pictures", "a-yotgan.jpg"), most)
		k, e := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil || e != nil || k.Width != min(most, 640) || k.Height != k.Width*3/4 {
			t.Error(k, err, e)
		}
	}
}

func TestBrokenNotesOfTheCamera(t *testing.T) {
	whole := withNotes(jpg(scene(1, 0), 50), 6, "2026:05:01 10:00:00", []byte("small"))
	c := notes(bytes.NewReader(whole))
	if c.turn != 6 || !c.taken.Equal(time.Date(2026, 5, 1, 10, 0, 0, 0, time.Local)) || string(c.small) != "small" {
		t.Fatalf("%+v", c)
	}
	r := rand.New(rand.NewSource(3))
	for i := range 3000 {
		b := append([]byte{}, whole[:150]...)
		for range 1 + i%4 {
			b[6+r.Intn(140)] = byte(r.Intn(256))
		}
		notes(bytes.NewReader(b[:r.Intn(len(b))]))
		notes(bytes.NewReader(append(b, whole[150:]...)))
	}
}
