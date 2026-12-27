package core

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"time"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// Pictures that would need more memory than this are left alone.
const pixelsMost = 120_000_000

var errPicture = errors.New("rasm öqilmadi")

// camera is what the camera wrote beside the picture.
type camera struct {
	// turn is how the picture has to be turned to stand upright, 1 to 8.
	turn  int
	taken time.Time
	small []byte
}

// notes reads the marks of the camera from the head of a JPEG file. Whatever is broken is passed over.
func notes(r io.Reader) (c camera) {
	c.turn = 1
	b := bufio.NewReader(r)
	var two [2]byte
	if _, err := io.ReadFull(b, two[:]); err != nil || two != [2]byte{0xFF, 0xD8} {
		return
	}
	for range 40 {
		var head [4]byte
		if _, err := io.ReadFull(b, head[:]); err != nil || head[0] != 0xFF || head[1] == 0xDA {
			return
		}
		n := int(binary.BigEndian.Uint16(head[2:])) - 2
		if n < 0 {
			return
		}
		if head[1] != 0xE1 {
			if _, err := b.Discard(n); err != nil {
				return
			}
			continue
		}
		data := make([]byte, n)
		if _, err := io.ReadFull(b, data); err != nil {
			return
		}
		if t, ok := bytes.CutPrefix(data, []byte("Exif\x00\x00")); ok {
			c.read(t)
			return
		}
	}
	return
}

func (c *camera) read(t []byte) {
	if len(t) < 8 {
		return
	}
	var o binary.ByteOrder = binary.LittleEndian
	if t[0] == 'M' {
		o = binary.BigEndian
	}
	at := func(i uint32, n int) []byte {
		if int64(i)+int64(n) > int64(len(t)) {
			return nil
		}
		return t[i : int(i)+n]
	}
	// each goes through one table and tells where the next begins.
	each := func(from uint32, seen func(tag uint16, count, value uint32, short uint16)) uint32 {
		h := at(from, 2)
		if h == nil {
			return 0
		}
		n := uint32(o.Uint16(h))
		for i := range n {
			e := at(from+2+i*12, 12)
			if e == nil {
				return 0
			}
			seen(o.Uint16(e), o.Uint32(e[4:]), o.Uint32(e[8:]), o.Uint16(e[8:]))
		}
		if h = at(from+2+n*12, 4); h == nil {
			return 0
		}
		return o.Uint32(h)
	}
	var more, from, size uint32
	next := each(o.Uint32(t[4:]), func(tag uint16, _, v uint32, short uint16) {
		switch tag {
		case 0x0112:
			if short >= 1 && short <= 8 {
				c.turn = int(short)
			}
		case 0x8769:
			more = v
		}
	})
	if more > 0 {
		each(more, func(tag uint16, count, v uint32, _ uint16) {
			if s := at(v, 19); tag == 0x9003 && count >= 19 && s != nil {
				c.taken, _ = time.ParseInLocation("2006:01:02 15:04:05", string(s), time.Local)
			}
		})
	}
	if next > 0 {
		each(next, func(tag uint16, _, v uint32, _ uint16) {
			switch tag {
			case 0x0201:
				from = v
			case 0x0202:
				size = v
			}
		})
	}
	if from > 0 && size > 0 && size < 1<<20 {
		c.small = at(from, int(size))
	}
}

// picture is a file opened as an image. quick takes the small copy that the camera has put in, when it shows the same.
func picture(path string, quick bool) (img image.Image, size image.Point, c camera, err error) {
	f, id, err := openRead(path)
	if err != nil {
		return nil, size, c, err
	}
	defer f.Close()
	// A broken file must not bring the app down.
	defer func() {
		if recover() != nil {
			img, err = nil, errPicture
		}
	}()
	// A second name of one file frees nothing when it goes.
	if id.names != 1 {
		return nil, size, c, ErrGuarded
	}
	c = notes(f)
	back := func() error { _, err := f.Seek(0, io.SeekStart); return err }
	if err := back(); err != nil {
		return nil, size, c, err
	}
	k, _, err := image.DecodeConfig(bufio.NewReader(f))
	if err != nil {
		return nil, size, c, err
	}
	size = image.Pt(k.Width, k.Height)
	if k.Width < 1 || k.Height < 1 || k.Width*k.Height > pixelsMost {
		return nil, size, c, errPicture
	}
	if quick && c.small != nil {
		if s, err := jpeg.Decode(bytes.NewReader(c.small)); err == nil {
			b := s.Bounds()
			a, z := float64(b.Dx())*float64(k.Height), float64(b.Dy())*float64(k.Width)
			// Black bars, or a small copy from before the picture was cut.
			if b.Dx() >= 100 && b.Dy() >= 60 && a < z*1.03 && z < a*1.03 {
				return s, size, c, nil
			}
		}
	}
	if err := back(); err != nil {
		return nil, size, c, err
	}
	img, _, err = image.Decode(bufio.NewReaderSize(f, 1<<16))
	return img, size, c, err
}

// shrink averages a picture down and turns it upright. fine is how many points are looked at along each side of a cell.
func shrink(img image.Image, wide, high, turn, fine int) *image.RGBA {
	b := img.Bounds()
	w, h := wide, high
	if turn >= 5 {
		w, h = high, wide
	}
	out := image.NewRGBA(image.Rect(0, 0, wide, high))
	for y := range h {
		for x := range w {
			var r, g, l, n uint64
			for j := range fine {
				for i := range fine {
					cr, cg, cb, ca := img.At(b.Min.X+(x*fine+i)*b.Dx()/(w*fine), b.Min.Y+(y*fine+j)*b.Dy()/(h*fine)).RGBA()
					// What is see-through counts as white.
					r, g, l, n = r+uint64(cr+0xFFFF-ca), g+uint64(cg+0xFFFF-ca), l+uint64(cb+0xFFFF-ca), n+1
				}
			}
			u, v := x, y
			switch turn {
			case 2:
				u = w - 1 - x
			case 3:
				u, v = w-1-x, h-1-y
			case 4:
				v = h - 1 - y
			case 5:
				u, v = y, x
			case 6:
				u, v = h-1-y, x
			case 7:
				u, v = h-1-y, w-1-x
			case 8:
				u, v = y, w-1-x
			}
			p := out.Pix[out.PixOffset(u, v):]
			p[0], p[1], p[2], p[3] = uint8(r/n>>8), uint8(g/n>>8), uint8(l/n>>8), 255
		}
	}
	return out
}

// Preview is a picture made small for the window, no longer than most on its longer side.
func Preview(path string, most int) ([]byte, error) {
	img, size, c, err := picture(path, most <= 160)
	if err != nil {
		return nil, err
	}
	if c.turn >= 5 {
		size.X, size.Y = size.Y, size.X
	}
	k := min(1, float64(most)/float64(max(size.X, size.Y)))
	small := shrink(img, max(1, int(float64(size.X)*k)), max(1, int(float64(size.Y)*k)), c.turn, 2)
	var out bytes.Buffer
	err = jpeg.Encode(&out, small, &jpeg.Options{Quality: 82})
	return out.Bytes(), err
}
