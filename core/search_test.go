package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func searchPC(t *testing.T) (*pc, *Index) {
	p := newPC(t)
	d := p.disk()
	h := p.w.Home
	for _, f := range []struct {
		path string
		kb   int64
		days float64
	}{
		{h + "/Documents/Shartnoma_Akmal_2026.docx", 300, 5}, {h + "/Documents/Договор аренды.docx", 200, 200}, {h + "/Documents/Ҳисобот 2025.xlsx", 900, 190}, {h + "/Documents/hisobot-noyabr.xlsx", 500, 20},
		{h + "/Documents/Резюме.pdf", 400, 60}, {h + "/Desktop/Screenshot 2026-12-23.png", 1000, 1.2}, {h + "/Desktop/logo.psd", 240000, 9}, {h + "/Downloads/dars.mkv", 300000, 300},
		{h + "/Downloads/setup-telegram.exe", 110000, 100}, {h + "/Videos/sayohat-2024.mp4", 3000000, 400}, {h + "/Videos/toʻy.mp4", 2000000, 20}, {d + "/Kino/film.mkv", 1500000, 250},
		{d + "/Rasm/Tug'ilgan kun/IMG_1.jpg", 5000, 50}, {d + "/ozim/data.pak", 900000, 500}, {h + "/Music/Qo'shiq - Alvido.mp3", 8000, 300}, {d + "/Models/llama.gguf", 4700000, 150},
		{d + "/Games/oyin/oyin.exe", 100, 500}, {d + "/Games/oyin/a.dll", 100, 500}, {d + "/Games/oyin/katta-video.mp4", 6000000, 500}, {h + "/ish/go.mod", 1, 500}, {h + "/ish/video.mp4", 9000000, 500},
	} {
		f.path = filepath.FromSlash(f.path)
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f.path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		then := time.Now().Add(-time.Duration(f.days * float64(day)))
		os.Chtimes(f.path, then, then)
	}
	x := BuildIndex(p.w, still)
	// The files are empty, so that the test needs no disk: size and dates are put in here.
	sizes := map[string]int64{"Shartnoma_Akmal_2026.docx": 300, "Договор аренды.docx": 200, "Ҳисобот 2025.xlsx": 900, "hisobot-noyabr.xlsx": 500, "Резюме.pdf": 400, "Screenshot 2026-12-23.png": 1000, "logo.psd": 240000, "dars.mkv": 300000,
		"setup-telegram.exe": 110000, "sayohat-2024.mp4": 3000000, "toʻy.mp4": 2000000, "film.mkv": 1500000, "IMG_1.jpg": 5000, "data.pak": 900000, "Qo'shiq - Alvido.mp3": 8000, "llama.gguf": 4700000}
	for i := range x.cards {
		c := &x.cards[i]
		c.size, c.opened, c.came = sizes[c.name]<<10, c.modified, c.modified
	}
	if x.Len() != len(sizes) {
		t.Fatal("files of projects or programs are in the list", x.Len())
	}
	return p, x
}

func TestSentences(t *testing.T) {
	p, x := searchPC(t)
	rows := []Item{{ID: "chrome", Name: "Google Chrome", Group: gBrowsers, Section: Junk, Size: 900 * mb}, {ID: "npm", Name: "npm", Group: gPackages, Section: Dev, Size: 90 * mb}}
	for q, want := range map[string]string{
		"1 GB dan katta eski videolar": "sayohat-2024.mp4 film.mkv",
		"1gb dan katta videolar":       "sayohat-2024.mp4 toʻy.mp4 film.mkv", "bir gigabaytdan katta videolar": "sayohat-2024.mp4 toʻy.mp4 film.mkv", "видео больше 1 гб": "sayohat-2024.mp4 toʻy.mp4 film.mkv", "videos bigger than 1.5 gb": "sayohat-2024.mp4 toʻy.mp4",
		"100 mb dan 300 mb gacha fayllar": "dars.mkv logo.psd setup-telegram.exe", "shartnoma": "Shartnoma_Akmal_2026.docx Договор аренды.docx", "şartnomani top": "Shartnoma_Akmal_2026.docx Договор аренды.docx", "akmal bilan shartnoma": "Shartnoma_Akmal_2026.docx",
		"shartnma": "Shartnoma_Akmal_2026.docx", "hisobot 2025": "Ҳисобот 2025.xlsx", "eski hisobotlar": "Ҳисобот 2025.xlsx", "найди мое резюме": "Резюме.pdf", "rezyumem qayerda": "Резюме.pdf", "to'y videosi": "toʻy.mp4", "toy videosi": "toʻy.mp4",
		"tug'ilgan kun rasmlari": "IMG_1.jpg", "skrinshotlar": "Screenshot 2026-12-23.png", "eng katta fayl": "llama.gguf", "eng katta 2 ta fayl": "llama.gguf sayohat-2024.mp4", "top 2 biggest files": "llama.gguf sayohat-2024.mp4",
		"eng eski video": "sayohat-2024.mp4", "yuklamalardagi eski videolar": "dars.mkv", "ish stolidagi rasmlar": "logo.psd Screenshot 2026-12-23.png", "bir yildan beri ochilmagan fayllar": "sayohat-2024.mp4 data.pak", "файлы, которые я не открывал год": "sayohat-2024.mp4 data.pak",
		"oxirgi haftadagi hujjatlar": "Shartnoma_Akmal_2026.docx", "pdf": "Резюме.pdf", "excel jadvallar": "Ҳисобот 2025.xlsx hisobot-noyabr.xlsx", "ai modellar": "llama.gguf", "musiqalar": "Qo'shiq - Alvido.mp3", "o'rnatish fayllari": "setup-telegram.exe",
		"kesh": "Google Chrome npm", "chrome keshi": "Google Chrome", "chrome": "Google Chrome", "joyni nima yeyapti": "llama.gguf", "500 mb dan kichik videolar": "dars.mkv", "qwertyzz": "", "": "", "fayllar": "",
		"qwertyzz videolar": "sayohat-2024.mp4 toʻy.mp4 film.mkv dars.mkv", "дипломная работа": "", "2 yildan eski videolar": "",
	} {
		a := x.Find(p.w, q, rows, time.Now())
		var got []string
		for _, it := range a.Items {
			got = append(got, it.Name)
		}
		// Where one answer was named, it has to be the first.
		g := strings.Join(got, " ")
		if g != want && !(strings.HasPrefix(q, "eng ") || q == "joyni nima yeyapti") || (want != "" && !strings.HasPrefix(g, want)) {
			t.Errorf("%q\n  got  %s\n  want %s\n  heard %+v", q, g, want, a.Heard)
		}
	}
	for q, want := range map[string]string{"ishlatmaydigan dasturlarim": "apps", "bir xil fayllar": "copies", "eski loyihalar": "freezer", "claude nusxalari": Agents} {
		if a := x.Find(p.w, q, rows, time.Now()); a.Go != want {
			t.Errorf("%q leads to %q", q, a.Go)
		}
	}
}

func TestFoundFileGoes(t *testing.T) {
	p, x := searchPC(t)
	x = BuildIndex(p.w, still)
	a := x.Find(p.w, "img", nil, time.Now())
	if len(a.Items) != 1 || a.Items[0].Ticked {
		t.Fatalf("%+v", a)
	}
	it := x.Pick(p.w, map[string]bool{a.Items[0].ID: true})[0]
	os.WriteFile(it.Path, []byte("yangi"), 0o644)
	if _, err := MoveAway(p.w, it); err != ErrChanged || !there(it.Path) {
		t.Fatal(err)
	}
	it = BuildIndex(p.w, still).Pick(p.w, map[string]bool{it.ID: true})[0]
	b, err := MoveAway(p.w, it)
	if err != nil || there(it.Path) {
		t.Fatal(err)
	}
	if err := PutBack(p.w, b.ID); err != nil {
		t.Fatal(err)
	}
	// A file of an unknown kind on another disk may belong to a program.
	a = x.Find(p.w, "data", nil, time.Now())
	if len(a.Items) != 1 || !a.Items[0].Open || len(x.Pick(p.w, map[string]bool{a.Items[0].ID: true})) != 0 {
		t.Fatalf("%+v", a.Items)
	}
	if _, err := MoveAway(p.w, a.Items[0]); err != ErrGuarded {
		t.Fatal(err)
	}
	x = x.Without(map[string]bool{strings.ToLower(it.Path): true})
	if a = x.Find(p.w, "img", nil, time.Now()); a.Count != 0 {
		t.Fatal("still listed")
	}
}
