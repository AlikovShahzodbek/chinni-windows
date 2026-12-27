// Package boot lists the programs that start together with Windows and switches them on and off the way the Task Manager does:
// nothing is taken away, Windows only remembers whether to start them.
package boot

import (
	"encoding/binary"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var (
	ErrGone   = errors.New("Bu dastur röyxatda endi yöq")
	ErrPolicy = errors.New("Buni taşkilot sozlamasi boşqaradi")
	ErrName   = errors.New("Buni faqat Windows sozlamalarida özgartirsa böladi")
	ErrStayed = errors.New("Windows özgarişni qabul qilmadi")
)

// Starter is one program that Windows starts by itself.
type Starter struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note"`
	// Path is its file, where it is known.
	Path string `json:"path"`
	On   bool   `json:"on"`
	// Admin: it starts for everybody on this PC, so Windows asks for consent.
	Admin bool `json:"admin"`
	// Keep: better left on.
	Keep bool `json:"keep"`
	// Fixed by the rules of an organization.
	Fixed bool `json:"fixed"`
	// Dead: its file is no longer there.
	Dead bool `json:"dead"`
	// Memory is what it takes right now.
	Memory int64 `json:"memory"`
}

type about struct {
	name, note string
	keep       bool
}

const (
	byHand  = "Kerak bölganda özingiz oçsangiz böladi"
	sound   = "Ovoz qurilmasiga tegişli"
	touch   = "Seçqonça yoki taçpadga tegişli"
	video   = "Videokartaga tegişli"
	guard   = "Kompyuterni himoya qiladi"
	message = "Öçirsangiz, özingiz oçmagunça xabarlar kelmaydi"
	cloud   = "Öçirsangiz, özingiz oçmagunça fayllar bulut bilan moslanmaydi"
	renews  = "Faqat yangilaniş tekşiradi"
)

// known is what is told about the best known ones, by file name without .exe.
var known = map[string]about{
	"onedrive": {"OneDrive", cloud, false}, "googledrivefs": {"Google Drive", cloud, false}, "dropbox": {"Dropbox", cloud, false}, "yandexdisk2": {"Yandex Disk", cloud, false},
	"telegram": {"Telegram", message, false}, "discord": {"Discord", message, false}, "slack": {"Slack", message, false}, "ms-teams": {"Microsoft Teams", message, false}, "teams": {"Microsoft Teams", message, false},
	"skype": {"Skype", message, false}, "whatsapp": {"WhatsApp", message, false}, "zoom": {"Zoom", byHand, false}, "viber": {"Viber", message, false},
	"steam": {"Steam", byHand, false}, "epicgameslauncher": {"Epic Games", byHand, false}, "eadesktop": {"EA", byHand, false}, "ealauncher": {"EA", byHand, false}, "upc": {"Ubisoft Connect", byHand, false}, "battle.net": {"Battle.net", byHand, false}, "riotclientservices": {"Riot Client", byHand, false},
	"spotify": {"Spotify", byHand, false}, "utorrent": {"uTorrent", byHand, false}, "qbittorrent": {"qBittorrent", byHand, false},
	"msedge": {"Microsoft Edge", byHand, false}, "chrome": {"Google Chrome", byHand, false}, "browser": {"Yandex Browser", byHand, false}, "opera": {"Opera", byHand, false}, "brave": {"Brave", byHand, false},
	"docker desktop": {"Docker Desktop", byHand, false}, "ollama app": {"Ollama", byHand, false}, "claude": {"Claude", byHand, false}, "figma_agent": {"Figma", "Kompyuterdagi şriftlarni Figma saytiga ulaydi", false}, "jetbrains-toolbox": {"JetBrains Toolbox", byHand, false}, "adb": {"Android Debug Bridge", byHand, false},
	"ccxprocess": {"Adobe Creative Cloud", byHand, false}, "creative cloud": {"Adobe Creative Cloud", byHand, false}, "adobearm": {"Adobe", renews, false}, "jusched": {"Java", renews, false}, "ccleaner64": {"CCleaner", byHand, false},
	"securityhealthsystray": {"Windows himoyasi", guard, true}, "avp": {"Kaspersky", guard, true}, "avpui": {"Kaspersky", guard, true}, "avastui": {"Avast", guard, true}, "avgui": {"AVG", guard, true}, "egui": {"ESET", guard, true}, "eguiproxy": {"ESET", guard, true}, "spideragent": {"Dr.Web", guard, true}, "mbamtray": {"Malwarebytes", guard, true}, "360tray": {"360 Total Security", guard, true},
	"rtkauduservice64": {"Realtek", sound, true}, "rthdvcpl": {"Realtek", sound, true}, "ravcpl64": {"Realtek", sound, true}, "ravbg64": {"Realtek", sound, true}, "waveessvc64": {"Waves MaxxAudio", sound, true}, "waves maxxaudio": {"Waves MaxxAudio", sound, true},
	"syntpenh": {"Synaptics", touch, true}, "etdctrl": {"ELAN", touch, true}, "apoint": {"Alps", touch, true}, "igfxtray": {"Intel", video, true}, "igfxem": {"Intel", video, true}, "hkcmd": {"Intel", video, true}, "persistence": {"Intel", video, true}, "nvbackend": {"NVIDIA", video, true}, "radeonsoftware": {"AMD Radeon", video, true},
}

func bare(file string) string {
	n := strings.ToLower(file[strings.LastIndexAny(file, `\/`)+1:])
	return strings.TrimSuffix(n, ".exe")
}

// describe gives the row its name and words. title is what its file calls itself, key the name Windows keeps it under.
func (s *Starter) describe(title, key string) {
	s.Name = strings.TrimSpace(title)
	switch strings.ToLower(s.Name) {
	case "", "electron", "update", "updater", "launcher", "setup", "application", "windows host process (rundll32)", "windows command processor":
		s.Name = key
	}
	if len([]rune(s.Name)) > 60 {
		s.Name = key
	}
	if a, ok := known[bare(s.Path)]; ok && s.Path != "" {
		s.Name, s.Note, s.Keep = a.name, a.note, a.keep
	}
}

// program finds the file in a line that Windows would run. exists tells of a file whether it is there.
func program(line string, exists func(string) bool) string {
	line = strings.TrimSpace(line)
	file, rest := "", ""
	if q, quoted := strings.CutPrefix(line, `"`); quoted {
		file, rest, _ = strings.Cut(q, `"`)
	} else {
		// Without quotes only the disk can tell where the name of the file ends.
		low, first := strings.ToLower(line), ""
		for at := 0; file == ""; {
			i := strings.Index(low[at:], ".exe")
			if i < 0 {
				break
			}
			at += i + 4
			if at < len(line) && line[at] != ' ' {
				continue
			}
			if first == "" {
				first = line[:at]
			}
			if exists(line[:at]) {
				file, rest = line[:at], line[at:]
			}
		}
		if file == "" {
			file = first
		}
		if file == "" {
			file, rest, _ = strings.Cut(line, " ")
		}
	}
	// Discord and its like are started by their updater.
	if _, real, ok := strings.Cut(rest, "--processStart"); ok {
		if f := strings.Fields(strings.Trim(real, `= "`)); len(f) > 0 {
			return filepath.Join(filepath.Dir(file), strings.Trim(f[0], `",`))
		}
	}
	return file
}

// The mark of the Task Manager: an even first byte starts the program, an odd one does not. Without a mark it starts.
func marked(mark []byte) (on bool) { return len(mark) == 0 || mark[0]&1 == 0 }

func mark(on bool, now time.Time) []byte {
	m := make([]byte, 12)
	m[0] = 2
	if !on {
		m[0] = 3
		// Hundreds of nanoseconds since 1601, as Windows counts.
		binary.LittleEndian.PutUint64(m[4:], uint64(now.UnixNano()/100+116444736000000000))
	}
	return m
}

// shortcut reads where a .lnk leads. Empty when it leads to something other than a file.
func shortcut(b []byte) string {
	u32 := func(at int) int {
		if at < 0 || at+4 > len(b) {
			return -1
		}
		return int(binary.LittleEndian.Uint32(b[at:]))
	}
	if u32(0) != 0x4C || len(b) < 78 {
		return ""
	}
	flags, at := u32(0x14), 76
	if flags&1 != 0 {
		at += 2 + int(binary.LittleEndian.Uint16(b[76:]))
	}
	if flags&2 == 0 || u32(at+8)&1 == 0 {
		return ""
	}
	if head := u32(at + 4); head >= 0x24 {
		var out []uint16
		for i := at + u32(at+28); i >= 0 && i+2 <= len(b); i += 2 {
			c := binary.LittleEndian.Uint16(b[i:])
			if c == 0 {
				return wide(out)
			}
			out = append(out, c)
		}
	}
	from := at + u32(at+16)
	if from <= at || from >= len(b) {
		return ""
	}
	name, _, _ := strings.Cut(string(b[from:]), "\x00")
	return name
}

// arrange puts what is on and takes the most memory first.
func arrange(list []Starter) []Starter {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.On != b.On {
			return a.On
		}
		if a.Memory != b.Memory {
			return a.Memory > b.Memory
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return list
}
