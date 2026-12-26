package slow

import (
	"strings"
	"testing"
	"time"
)

func TestBetween(t *testing.T) {
	now := time.Now()
	a := Reading{At: now, Busy: 10 * time.Second, All: 100 * time.Second, DiskIdle: 50 * time.Second, DiskClock: 60 * time.Second, Tasks: []Task{
		{ID: 1, Began: 1, Name: "chrome.exe", CPU: time.Second, IO: 100 * mb}, {ID: 2, Began: 1, Name: "old.exe", CPU: time.Hour}, {ID: 3, Began: 1, Name: "bye.exe", CPU: time.Hour}}}
	b := Reading{At: now.Add(2 * time.Second), Busy: 16 * time.Second, All: 108 * time.Second, DiskIdle: 50*time.Second + 500*time.Millisecond, DiskClock: 62 * time.Second, MemTotal: 8 * gb, MemFree: 2 * gb, Tasks: []Task{
		{ID: 1, Began: 1, Name: "chrome.exe", CPU: 3 * time.Second, IO: 120 * mb, Memory: gb}, {ID: 4, Began: 2, Name: "Chrome.exe", CPU: time.Second, Memory: gb},
		// Another program got the number of an old one.
		{ID: 2, Began: 9, Name: "new.exe", CPU: 2 * time.Second}}}
	l := Between(a, b)
	if l.CPU != .75 || l.Disk != .75 || l.Memory != .75 || len(l.Programs) != 2 {
		t.Fatalf("%+v", l)
	}
	if p := l.Programs[0]; p.Name != "Google Chrome" || p.CPU != 3./8 || p.Memory != 2*gb || p.IO != 10*mb {
		t.Fatalf("%+v", p)
	}
	if p := l.Programs[1]; p.CPU != .25 {
		t.Fatalf("%+v", p)
	}
	// The same look twice, or a clock set back, must not break it.
	Why(Between(b, b))
	Why(Between(b, a))
	Why(Load{})
}

func TestWhy(t *testing.T) {
	calm := Load{CPU: .1, Memory: .5, Disk: .05, MemFree: 4 * gb, MemTotal: 8 * gb, SpaceFree: 60 * gb, SpaceTotal: 250 * gb, Programs: []Program{
		{Name: "Siqilgan xotira", Memory: 3 * gb, own: true}, {Name: "Google Chrome", CPU: .05, Memory: 2 * gb}, {Name: "Windows Defender", CPU: .01, IO: 40 * mb, own: true}}}
	for cause, c := range map[string]struct {
		change func(*Load)
		text   string
	}{
		"fine":   {func(*Load) {}, "yöq"},
		"memory": {func(l *Load) { l.Memory, l.MemFree = .97, gb/4; l.CPU = 1 }, "Google Chrome 2,0 GB"},
		"cpu":    {func(l *Load) { l.CPU = .98; l.Programs[1].CPU = .7 }, "Google Chrome uning 70%"},
		"disk":   {func(l *Load) { l.Disk = 1 }, "Windows Defender"},
		"space":  {func(l *Load) { l.SpaceFree = 2 * gb }, "2,0 GB"},
		"saver":  {func(l *Load) { l.Saver = true }, "tejaş"},
		"uptime": {func(l *Load) { l.Memory, l.Up = .85, 20 }, "20 kundan"},
	} {
		l := calm
		l.Programs = append([]Program{}, calm.Programs...)
		c.change(&l)
		if v := Why(l); v.Cause != cause || !strings.Contains(v.Text, c.text) || len(v.Top) == 0 {
			t.Errorf("%s: %+v", cause, v)
		}
	}
}

func TestLook(t *testing.T) {
	a, err := Look(`C:\`)
	if err != nil {
		t.Skip(err)
	}
	for end := time.Now().Add(700 * time.Millisecond); time.Now().Before(end); {
	}
	b, err := Look(`C:\`)
	if err != nil {
		t.Fatal(err)
	}
	l := Between(a, b)
	t.Logf("cpu %.2f memory %.2f disk %.2f programs %d up %d: %+v", l.CPU, l.Memory, l.Disk, len(l.Programs), l.Up, Why(l))
	if l.CPU <= 0 || l.Memory <= 0 || l.Memory >= 1 || l.SpaceTotal == 0 || len(l.Programs) < 5 || b.DiskClock <= a.DiskClock {
		t.Fatal("something was not read", b.DiskClock-a.DiskClock)
	}
	for _, p := range l.Programs {
		if strings.HasPrefix(p.Name, "slow.test") && p.CPU > 0 && p.Memory > 0 {
			return
		}
	}
	t.Fatal("this very program is not seen")
}
