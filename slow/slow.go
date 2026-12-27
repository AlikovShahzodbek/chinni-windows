// Package slow tells in plain words what is making the computer slow right now. It only reads.
package slow

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"chinni/til"
)

// Task is one running process as Windows counts it: everything since it began.
type Task struct {
	ID, Began int64
	Name      string
	CPU       time.Duration
	Memory    int64
	IO        int64
}

// Reading is one look at the computer.
type Reading struct {
	At time.Time
	// Busy and All are the time of all processors together.
	Busy, All             time.Duration
	MemTotal, MemFree     int64
	DiskIdle, DiskClock   time.Duration
	SpaceTotal, SpaceFree int64
	// Saver: the battery saver of Windows is on.
	Saver bool
	// Up is how long ago Windows was started.
	Up    time.Duration
	Tasks []Task
}

// Program is all processes of one name together.
type Program struct {
	Name   string  `json:"name"`
	CPU    float64 `json:"cpu"`
	Memory int64   `json:"memory"`
	// IO is bytes read and written in a second.
	IO int64 `json:"io"`
	// own: a part of Windows, which nobody can close.
	own bool
}

// Load is what went on between two looks. The shares are from 0 to 1.
type Load struct {
	CPU        float64   `json:"cpu"`
	Memory     float64   `json:"memory"`
	Disk       float64   `json:"disk"`
	MemFree    int64     `json:"memFree"`
	MemTotal   int64     `json:"memTotal"`
	SpaceFree  int64     `json:"spaceFree"`
	SpaceTotal int64     `json:"spaceTotal"`
	Saver      bool      `json:"saver"`
	Up         int       `json:"up"`
	Programs   []Program `json:"programs"`
}

// People know these by other names than their files have.
var called = map[string]string{"msmpeng": "Windows Defender", "mpdefendercoreservice": "Windows Defender", "nissrv": "Windows Defender", "tiworker": "Windows yangilanişi", "trustedinstaller": "Windows yangilanişi", "wuauclt": "Windows yangilanişi", "usoclient": "Windows yangilanişi", "mousocoreworker": "Windows yangilanişi",
	"searchindexer": "Windows qidiruvi", "searchhost": "Windows qidiruvi", "searchprotocolhost": "Windows qidiruvi", "searchfilterhost": "Windows qidiruvi", "svchost": "Windows xizmatlari", "services": "Windows xizmatlari", "lsass": "Windows xizmatlari", "wmiprvse": "Windows xizmatlari",
	"system": "Windows yadrosi", "registry": "Windows yadrosi", "memory compression": "Siqilgan xotira", "memcompression": "Siqilgan xotira", "secure system": "Windows yadrosi", "dwm": "Windows oynalari", "explorer": "Provodnik", "csrss": "Windows yadrosi", "compattelrunner": "Windows hisoboti",
	"chrome": "Google Chrome", "msedge": "Microsoft Edge", "msedgewebview2": "Edge WebView", "firefox": "Firefox", "browser": "Yandex Browser", "opera": "Opera", "brave": "Brave", "code": "VS Code", "cursor": "Cursor", "telegram": "Telegram", "discord": "Discord", "zoom": "Zoom", "ms-teams": "Teams", "teams": "Teams",
	"winword": "Word", "excel": "Excel", "powerpnt": "PowerPoint", "photoshop": "Photoshop", "unity": "Unity", "studio64": "Android Studio", "devenv": "Visual Studio", "java": "Java", "node": "Node.js", "python": "Python", "claude": "Claude", "steam": "Steam", "onedrive": "OneDrive", "vmmem": "Virtual maşina (WSL, Docker)",
	"vmmemwsl": "Virtual maşina (WSL, Docker)", "qemu-system-x86_64": "Android emulyatori", "powershell": "PowerShell", "pwsh": "PowerShell"}

var windowsOwn = map[string]bool{"Windows Defender": true, "Windows yangilanişi": true, "Windows qidiruvi": true, "Windows xizmatlari": true, "Windows yadrosi": true, "Siqilgan xotira": true, "Windows oynalari": true, "Provodnik": true, "Windows hisoboti": true}

// Called is the name of a program in the language of the person.
func Called(name string) string {
	if windowsOwn[name] || strings.HasPrefix(name, "Virtual ") || strings.HasPrefix(name, "Android ") {
		return til.Say(name)
	}
	return name
}

// Name is what the row of a process is called.
func Name(file string) string {
	n := file
	if len(n) > 4 && strings.EqualFold(n[len(n)-4:], ".exe") {
		n = n[:len(n)-4]
	}
	if c := called[strings.ToLower(n)]; c != "" {
		return c
	}
	return n
}

func share(part, all time.Duration) float64 {
	if all <= 0 {
		return 0
	}
	return min(1, max(0, float64(part)/float64(all)))
}

// Between tells what happened from one look to the next.
func Between(a, b Reading) Load {
	l := Load{CPU: share(b.Busy-a.Busy, b.All-a.All), MemFree: b.MemFree, MemTotal: b.MemTotal, SpaceFree: b.SpaceFree, SpaceTotal: b.SpaceTotal, Saver: b.Saver, Up: int(b.Up / (24 * time.Hour))}
	if b.MemTotal > 0 {
		l.Memory = 1 - float64(b.MemFree)/float64(b.MemTotal)
	}
	if clock := b.DiskClock - a.DiskClock; clock > 0 {
		l.Disk = 1 - share(b.DiskIdle-a.DiskIdle, clock)
	}
	type key struct{ id, began int64 }
	was := map[key]Task{}
	for _, t := range a.Tasks {
		was[key{t.ID, t.Began}] = t
	}
	seconds := max(.1, b.At.Sub(a.At).Seconds())
	all := map[string]*Program{}
	for _, t := range b.Tasks {
		name := Name(t.Name)
		p := all[name]
		if p == nil {
			p = &Program{Name: name, own: windowsOwn[name]}
			all[name] = p
		}
		// One that began in between did all of its work in between.
		o := was[key{t.ID, t.Began}]
		p.CPU += share(t.CPU-o.CPU, b.All-a.All)
		p.IO += int64(float64(max(0, t.IO-o.IO)) / seconds)
		p.Memory += t.Memory
	}
	for _, p := range all {
		l.Programs = append(l.Programs, *p)
	}
	sort.Slice(l.Programs, func(i, j int) bool { return l.Programs[i].Name < l.Programs[j].Name })
	return l
}

// Verdict is the answer.
type Verdict struct {
	Cause string `json:"cause"`
	Title string `json:"title"`
	Text  string `json:"text"`
	// Top are the programs that have to do with it, the heaviest first.
	Top []Program `json:"top"`
}

const (
	gb = 1 << 30
	mb = 1 << 20
)

// Why picks the one cause that weighs most. When nothing is short it says so instead of finding fault.
func Why(l Load) Verdict {
	top := func(by func(Program) float64) []Program {
		p := append([]Program{}, l.Programs...)
		sort.SliceStable(p, func(i, j int) bool { return by(p[i]) > by(p[j]) })
		return p[:min(4, len(p))]
	}
	byMemory := top(func(p Program) float64 { return float64(p.Memory) })
	byCPU := top(func(p Program) float64 { return p.CPU })
	byIO := top(func(p Program) float64 { return float64(p.IO) })
	// closable is the heaviest one that the person can do something about.
	closable := func(list []Program) *Program {
		for i := range list {
			if !list[i].own {
				return &list[i]
			}
		}
		return nil
	}
	switch {
	case l.MemTotal > 0 && (l.MemFree < 500*mb || l.Memory > .92):
		v := Verdict{Cause: "memory", Title: til.Say("Xotira tugab qolyapti"), Text: til.Say("Dasturlarga joy yetmay, Windows diskni xotira örnida işlatyapti."), Top: byMemory}
		if p := closable(byMemory); p != nil && p.Memory > 300*mb {
			v.Text = til.Say("{0} {1} olgan. Keraksiz oyna va varaqlarini yopsangiz, yengillaşadi.", Called(p.Name), Size(p.Memory))
		}
		if l.Up >= 14 {
			v.Text += til.Say(" Kompyuter {0} kundan beri öçirilmagan, qayta yoqiş ham yordam beradi.", l.Up)
		}
		return v
	case l.CPU > .85:
		v := Verdict{Cause: "cpu", Title: til.Say("Protsessor band"), Text: til.Say("Bir neça dastur birga işlayapti."), Top: byCPU}
		if len(byCPU) > 0 && byCPU[0].CPU > .25 {
			p := byCPU[0]
			v.Text = til.Say("{0} uning {1} ini işlatyapti.", Called(p.Name), Percent(p.CPU))
			v.Text += advice(p)
		}
		return v
	case l.Disk > .9:
		v := Verdict{Cause: "disk", Title: til.Say("Disk band"), Text: til.Say("Fayllar tinimsiz öqilyapti yoki yozilyapti."), Top: byIO}
		if len(byIO) > 0 && byIO[0].IO > mb {
			v.Text = til.Say("Eng köp {0} işlatyapti, sekundiga {1}.", Called(byIO[0].Name), Size(byIO[0].IO)) + advice(byIO[0])
		}
		return v
	case l.SpaceTotal > 0 && (l.SpaceFree < 5*gb || float64(l.SpaceFree) < .04*float64(l.SpaceTotal)):
		return Verdict{Cause: "space", Title: til.Say("Diskda joy deyarli qolmagan"), Text: til.Say("Atigi {0} böş. Windowsga yangilaniş va vaqtinça fayllar uçun joy kerak.", Size(l.SpaceFree)), Top: byMemory}
	case l.Saver:
		return Verdict{Cause: "saver", Title: til.Say("Batareya tejalyapti"), Text: til.Say("Quvvat tejaş rejimi yoqilgan, Windows kompyuterni ataylab sekinlaştiradi."), Top: byCPU}
	case l.Memory > .82 && l.Up >= 14:
		return Verdict{Cause: "uptime", Title: til.Say("Qayta yoqiş vaqti kelgan"), Text: til.Say("{0} kundan beri öçirilmagan, xotiraning {1} i band.", l.Up, Percent(l.Memory)), Top: byMemory}
	}
	v := Verdict{Cause: "fine", Title: til.Say("Hammasi joyida"), Text: til.Say("Hozir kompyuterni sekinlaştirayotgan narsa yöq."), Top: byMemory}
	if len(byCPU) > 0 && byCPU[0].CPU > .3 {
		v.Text = til.Say("Eng köp {0} işlayapti: protsessorning {1} i.", Called(byCPU[0].Name), Percent(byCPU[0].CPU))
		v.Top = byCPU
	}
	return v
}

func advice(p Program) string {
	switch p.Name {
	case "Windows Defender":
		return til.Say(" U fayllarni tekşiryapti, tugagaç özi toxtaydi.")
	case "Windows yangilanişi", "Windows qidiruvi", "Windows hisoboti":
		return til.Say(" Bu vaqtinça, tugagaç özi toxtaydi.")
	}
	if p.own {
		return ""
	}
	return til.Say(" Kerak bölmasa, yopib qöying.")
}

func Percent(x float64) string { return fmt.Sprintf("%.0f%%", 100*x) }

func Size(n int64) string {
	if n >= 100*gb {
		return til.Amount(fmt.Sprintf("%d GB", n/gb))
	}
	if n >= gb {
		return til.Amount(strings.Replace(fmt.Sprintf("%.1f GB", float64(n)/gb), ".", ",", 1))
	}
	return til.Amount(fmt.Sprintf("%.0f MB", float64(n)/mb))
}
