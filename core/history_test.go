package core

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWhoseFolderItIs(t *testing.T) {
	w := Sandbox(filepath.Join(string(filepath.Separator), "disk"))
	tl := newTally(w, time.Now())
	for in, want := range map[string]string{
		"Windows/System32": "Windows", "hiberfil.sys": "Windows xotira fayllari", "$Recycle.Bin/S-1": "Windows Savati", "Games/Dota": "Games",
		"Program Files/Slack": "Slack", "Program Files (x86)/Google/Chrome": "Google Chrome", "Program Files/Google/GoogleUpdater": "GoogleUpdater",
		"ProgramData/Microsoft/Windows": "Windows", "Users/sinov/AppData/Local/Discord": "Discord", "Users/sinov/AppData/Roaming/JetBrains/PyCharm2024.1": "JetBrains PyCharm2024.1",
		"Users/sinov/AppData/Local/Packages/5319275A.WhatsAppDesktop_cv1g": "WhatsAppDesktop", "Users/sinov/AppData/Local/Programs/cursor": "cursor",
		"Users/sinov/AppData/Local/Temp": "Vaqtinça fayllar", "Users/sinov/AppData/Local/Chinni": "Çinni Savati",
		"Users/sinov/Downloads": "Yuklanmalar", "Users/sinov/.gradle": "gradle", "Users/sinov/loyiha": "loyiha", "Users/Ota/Videos": "Boşqa foydalanuvçi: Ota",
	} {
		got, settled := tl.owner(strings.Split(in, "/"))
		if got, _, _ := strings.Cut(got, "\x00"); got != want || (!settled) {
			t.Errorf("%s: %q %v, not %q", in, got, settled, want)
		}
	}
	for _, in := range []string{"Users", "Users/sinov", "Users/sinov/AppData/Local", "Program Files", "Program Files/Google", "Users/sinov/AppData/Local/Packages"} {
		if _, settled := tl.owner(strings.Split(in, "/")); settled {
			t.Error(in)
		}
	}
}

func (r Reading) at(when time.Time) Reading { r.When = when; return r }

func TestTheFirstReadingLooksBack(t *testing.T) {
	p := newPC(t)
	now := time.Now()
	ago := func(n int) string { return now.AddDate(0, 0, -n).Format(dateForm) }
	p.put(filepath.Join(p.w.Local, "Discord", "deep", "er", "a"), 30_000_000, 3)
	p.put(filepath.Join(p.w.Roaming, "discord", "b"), 25_000_000, 3)
	p.put(filepath.Join(p.w.Home, "Downloads", "c"), 40_000_000, 50)
	p.put(filepath.Join(p.w.Home, "Downloads", "d"), 1_000_000, 3)
	p.put(filepath.Join(p.w.Drive, "pagefile.sys"), 21_000_000, 0)
	tree, r := Survey(p.w, true, nil)
	total := int64(0)
	for _, n := range r.Sizes {
		total += n
	}
	if total != tree.Size || tree.Size != 117_000_000 {
		t.Fatal(total, tree.Size, r.Sizes)
	}
	d := OpenDiary(p.w)
	if d.History(nil, now) != nil || d.Due(now, false) {
		t.Fatal("nobody asked yet")
	}
	d.Note(r)
	if err := d.Save(p.w); err != nil {
		t.Fatal(err)
	}
	d = OpenDiary(p.w)
	h := d.History(nil, now)
	day := h.Days[len(h.Days)-4]
	// Files are older than their folder by the clock of the test at midnight, so the day is taken from the file.
	if day.Date != ago(3) || !day.Traced || day.Grew != 56_000_000 || day.Who[0].Size != 55_000_000 || !strings.EqualFold(day.Who[0].Name, "discord") || day.Who[1].Name != restName {
		t.Fatalf("%+v", day)
	}
	if len(h.Month) != 3 || len(h.Days) != traceDays || h.Fill.Known {
		t.Fatalf("%+v", h)
	}
	if d.Due(now.Add(19*time.Hour), false) || !d.Due(now.Add(21*time.Hour), false) || d.Due(now.Add(21*time.Hour), true) {
		t.Fatal("due")
	}
}

func TestLaterReadingsAreCompared(t *testing.T) {
	noon := time.Date(2026, 5, 10, 12, 0, 0, 0, time.Local)
	mb := func(n int64) int64 { return n * 1_000_000 }
	reading := func(sizes map[string]int64) Reading {
		r := Reading{Sizes: sizes, came: map[string]map[string]int64{}, denied: map[string]bool{}, names: map[string]Owner{}}
		for k := range sizes {
			r.names[k] = Owner{Name: k}
		}
		return r
	}
	d := OpenDiary(Sandbox(t.TempDir()))
	d.Note(reading(map[string]int64{"a": mb(100), "b": mb(500), "c": mb(300), "slow": mb(10)}).at(noon))
	next := reading(map[string]int64{"a": mb(400), "c": mb(100), "slow": mb(25), "new": mb(50)})
	next.came["a"] = map[string]int64{"2026-05-09": mb(999), "2026-05-11": mb(200)}
	next.denied["c"] = true
	d.Note(next.at(noon.AddDate(0, 0, 3)))
	got := func(date, key string) int64 {
		if p := d.Days[date]; p != nil {
			return p.Changes[key] / 1_000_000
		}
		return 0
	}
	if got("2026-05-11", "a") != 200 || got("2026-05-13", "a") != 100 || got("2026-05-09", "a") != 0 || got("2026-05-13", "b") != -500 || got("2026-05-13", "new") != 50 {
		t.Fatalf("%+v", d.Days)
	}
	// What could not be opened has not gone, and small steps are kept until they add up.
	if got("2026-05-13", "c") != 0 || got("2026-05-13", "slow") != 0 {
		t.Fatal("too early")
	}
	d.Note(reading(map[string]int64{"a": mb(400), "c": mb(300), "slow": mb(35), "new": mb(50)}).at(noon.AddDate(0, 0, 4)))
	if got("2026-05-14", "slow") != 25 || got("2026-05-14", "c") != 0 || got("2026-05-14", "a") != 0 {
		t.Fatalf("%+v", d.Days["2026-05-14"])
	}
	// More came than it grew: something of it went again, the sum still is what it grew.
	more := reading(map[string]int64{"a": mb(500), "c": mb(300), "slow": mb(35), "new": mb(50)})
	more.came["a"] = map[string]int64{"2026-05-15": mb(300), "2026-05-16": mb(100)}
	d.Note(more.at(noon.AddDate(0, 0, 7)))
	if a, b := got("2026-05-15", "a"), got("2026-05-16", "a"); a != 75 || b != 25 {
		t.Fatal(a, b)
	}
	d.Note(more.at(noon.AddDate(0, 0, 200)))
	if len(d.Days) != 0 || d.Owners["b"].Name != "" {
		t.Fatalf("%+v", d)
	}
}

func TestForecast(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	gb := int64(1_000_000_000)
	days := func(free ...int64) (out []Day) {
		for i, f := range free {
			out = append(out, Day{now.AddDate(0, 0, i-len(free)+1).Format(dateForm), f * gb})
		}
		return
	}
	for name, c := range map[string]struct {
		days []Day
		want Fill
	}{
		"too few":      {days(50, 48, 46), Fill{}},
		"steady":       {days(50, 48, 46, 44, 42, 40, 38), Fill{true, 19, 2_000_000_000}},
		"one big":      {days(90, 90, 90, 50, 50, 50, 50), Fill{true, -1, 0}},
		"cleaned":      {days(20, 18, 16, 60, 58, 56, 54, 52), Fill{true, 26, 2_000_000_000}},
		"getting free": {days(20, 21, 22, 23, 24, 25, 26), Fill{true, -1, 0}},
		"long ago":     {days(50, 48, 46, 44, 42, 40, 38)[:2], Fill{}},
	} {
		if got := Forecast(c.days, now); got != c.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
