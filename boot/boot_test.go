package boot

import (
	"encoding/binary"
	"testing"
	"time"
	"unicode/utf16"
)

func TestTheFileIsFoundInTheLine(t *testing.T) {
	here := func(p string) bool { return p == `C:\Program Files\Foo Bar\foo.exe` || p == `C:\my.exe files\a.exe` }
	for line, want := range map[string]string{
		`"C:\A B\x.exe" --quiet`:                `C:\A B\x.exe`,
		`C:\Program Files\Foo Bar\foo.exe /min`: `C:\Program Files\Foo Bar\foo.exe`,
		`C:\my.exe files\a.exe -x`:              `C:\my.exe files\a.exe`,
		`C:\gone\old.exe -x`:                    `C:\gone\old.exe`,
		`rundll32 x.dll,Run`:                    `rundll32`,
		``:                                      ``,
	} {
		if got := program(line, here); got != want {
			t.Errorf("%s: %s", line, got)
		}
	}
}

func TestTheMarkIsTheOneOfWindows(t *testing.T) {
	if !marked(nil) || !marked([]byte{2, 0}) || !marked([]byte{6}) || marked([]byte{3}) || marked([]byte{7}) {
		t.Fatal("misread")
	}
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	off := mark(false, now)
	if len(off) != 12 || marked(off) || !marked(mark(true, now)) {
		t.Fatal(off)
	}
	if n := binary.LittleEndian.Uint64(off[4:]); time.Unix(0, (int64(n)-116444736000000000)*100).UTC() != now {
		t.Fatal(n)
	}
}

func TestShortcutsAreRead(t *testing.T) {
	build := func(unicode bool) []byte {
		b := make([]byte, 76)
		b[0], b[0x14] = 0x4C, 3
		b = append(b, 3, 0, 9, 9, 9)
		head, path := 0x1C, append([]byte(`C:\a.exe`), 0)
		if unicode {
			head = 0x24
		}
		info := make([]byte, head)
		info[4], info[8], info[16] = byte(head), 1, byte(head)
		if unicode {
			info[28] = byte(head + len(path))
			for _, u := range append(utf16.Encode([]rune(`C:\ў.exe`)), 0) {
				path = append(path, byte(u), byte(u>>8))
			}
		}
		return append(append(b, info...), path...)
	}
	if got := shortcut(build(false)); got != `C:\a.exe` {
		t.Error(got)
	}
	if got := shortcut(build(true)); got != `C:\ў.exe` {
		t.Error(got)
	}
	// A broken one must not bring the app down.
	whole := build(true)
	for i := range whole {
		shortcut(whole[:i])
	}
}

func TestRowsAreNamed(t *testing.T) {
	s := Starter{Path: `C:\x\Telegram.exe`}
	s.describe("Telegram Desktop", "tg")
	if s.Name != "Telegram" || s.Note == "" || s.Keep {
		t.Errorf("%+v", s)
	}
	s = Starter{Path: `C:\x\y.exe`}
	if s.describe("Electron", "My App"); s.Name != "My App" {
		t.Errorf("%+v", s)
	}
}
