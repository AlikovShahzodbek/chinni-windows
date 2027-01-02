// Çinni for Windows: finds what fills the disk and moves it to a basket of its own, from which it can be put back.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"chinni/core"
	"chinni/til"
)

func workspace() (core.Workspace, error) {
	if root := os.Getenv("CHINNI_SANDBOX"); root != "" {
		root, err := filepath.Abs(root)
		return core.Sandbox(root), err
	}
	return core.Live()
}

// address of the copy that is open, for the next one that is started.
type address struct {
	URL string `json:"url"`
}

func lastAddress(file string) string {
	data, err := os.ReadFile(file)
	var a address
	if err != nil || json.Unmarshal(data, &a) != nil {
		return ""
	}
	return a.URL
}

func writeAddress(file, url string) {
	if data, err := json.Marshal(address{url}); err == nil {
		_ = os.WriteFile(file, data, 0o600)
	}
}

// answer gives the version of the copy that is open at an address, or nothing.
func answer(url string) string {
	c := http.Client{Timeout: time.Second}
	r, err := c.Get(url)
	if err != nil {
		return ""
	}
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return ""
	}
	return r.Header.Get("X-Chinni")
}

func main() {
	word := ""
	if len(os.Args) > 1 {
		word = os.Args[1]
	}
	if word == "--version" {
		fmt.Println(version)
		return
	}
	w, err := workspace()
	if err != nil {
		tell(til.Say("Çinni oçilmadi: {0}", til.Say(err.Error())))
		os.Exit(1)
	}
	til.Set(core.Remember(w).Language)
	if word == "--watch" {
		watch(w)
		return
	}
	if err := os.MkdirAll(w.Own(), 0o700); err != nil {
		tell(til.Say("Çinni öz papkasini yarata olmadi: {0}", err))
		os.Exit(1)
	}
	if word == "--tray" {
		tray(w, len(os.Args) > 2 && os.Args[2] == "--new")
		return
	}
	file := filepath.Join(w.Own(), "oyna.json")
	quiet := os.Getenv("CHINNI_NO_WINDOW") != ""
	page := ""
	if word == "--basket" {
		page = "#basket"
	}
	// After a renewal the old version is still open, waiting for this one to answer.
	if url := lastAddress(file); word != "--updated" && url != "" && answer(url) != "" {
		if !quiet {
			openWindow(w, url+page)
		}
		return
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		os.Exit(1)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tell(til.Say("Çinni oçilmadi: {0}", til.Say(err.Error())))
		os.Exit(1)
	}
	s := newServer(w, hex.EncodeToString(raw), l.Addr().String())
	if word == "--updated" {
		s.outcome = &Outcome{What: "updated", Name: version, Count: 1, Failed: []Failure{}, News: own.news()}
	}
	url := s.url()
	writeAddress(file, url)
	// Opened from the message: the list is what the person came for.
	if word == "--check" {
		s.run("scan", s.scan)
	}
	go func() { _ = http.Serve(l, s) }()
	if !core.Remember(w).NoUpdates {
		go s.look()
	}
	if s.exe != "" {
		go sweep(s.exe)
	}
	keepTray()
	if quiet {
		fmt.Println(url)
	} else if err := openWindow(w, url+page); err != nil {
		tell(til.Say("Oynani oçib bölmadi: {0}", err))
		os.Remove(file)
		os.Exit(1)
	}
	s.waitUntilClosed()
	// It may already hold the address of the version that has taken over.
	if lastAddress(file) == url {
		os.Remove(file)
	}
}

// watch looks once and closes. It only ever tells; nothing is moved from here.
// It speaks when the disk is getting full, or once a week when enough has gathered.
func watch(w core.Workspace) {
	trial := os.Getenv("CHINNI_TRIAL") != ""
	if !trial {
		time.Sleep(2 * time.Minute)
	}
	total, free := core.Space(w.Drive)
	now := time.Now()
	m := core.Remember(w)
	m.Note(now, free)
	_ = m.Save(w)
	keepDiary(w, now, trial)
	weekly := trial || core.WeekIsOver(m.Checked, now)
	fill := core.Forecast(m.Days, now)
	soon := fill.Known && fill.Days >= 0 && fill.Days <= 14 && now.Sub(m.Notified) >= 7*24*time.Hour
	if !weekly && !soon && !core.ShouldTell(total, free, 1<<62, m.Notified, now) {
		remind(w, now)
		return
	}
	safe := int64(0)
	for _, it := range core.Scan(w, nil) {
		if it.Ticked {
			safe += it.Size
		}
	}
	for _, it := range core.ScanAgents(w, func(string, int64) {}) {
		if it.Ticked && strings.EqualFold(filepath.VolumeName(it.Path), filepath.VolumeName(w.Drive)) {
			safe += it.Size
		}
	}
	full := core.ShouldTell(total, free, safe, m.Notified, now)
	m = core.Remember(w)
	if weekly {
		m.Checked = now
	}
	if tellNow := trial || full || soon || (weekly && safe >= core.WorthCleaning); !tellNow {
		_ = m.Save(w)
		remind(w, now)
		return
	}
	m.Notified = now
	_ = m.Save(w)
	drive := filepath.VolumeName(w.Drive)
	title, text := til.Say("Haftalik tekşiruv"), til.Say("{0} keraksiz fayl yiğildi, {1} diskida {2} böş.", size(safe), drive, size(free))
	if soon && !full {
		title, text = til.Say("{0} disk tölib boryapti", drive), til.Say("Şu tezlikda taxminan {0} kunda töladi, hozir {1} böş.", max(1, fill.Days), size(free))
	}
	if full {
		title, text = til.Say("{0} disk tölib qolyapti", drive), til.Say("{0} böş qoldi.", size(free))
		if safe > 0 {
			text += til.Say(" {0} joyni bexatar böşatiş mumkin.", size(safe))
		}
	}
	pressed, how := notify(title, text+til.Say(" Körib tasdiqlaş uçun bosing."))
	if trial {
		os.Exit(how)
	}
	if pressed {
		if exe, err := os.Executable(); err == nil {
			start(exe, "--check")
		}
	}
}

// remind speaks of what has lain long in the basket, or else of a new version. Only when the disk itself gave no reason to.
func remind(w core.Workspace, now time.Time) {
	m, args := core.Remember(w), []string{}
	title, text := "", ""
	if old := core.Overdue(core.Waiting(w), now); len(old) > 0 && now.Sub(m.Reminded) >= 7*24*time.Hour && now.Sub(m.Later) >= core.LaterFor {
		bytes := int64(0)
		for _, b := range old {
			bytes += b.Size
		}
		m.Reminded = now
		title, text, args = til.Say("Savatda joy band turibdi"), til.Say("{0} Savatda 30 kundan beri yotibdi. Öçirişni tasdiqlaş uçun bosing.", size(bytes)), []string{"--basket"}
	} else if at := source(); at != "" && !m.NoUpdates {
		r, err := latest(at)
		if err != nil || !newer(r.Version, version) || m.Told == r.Version {
			return
		}
		m.Told = r.Version
		title, text = til.Say("Çinnining yangi versiyasi çiqdi"), til.Say("{0} tayyor. Çinnini oçib, “Yangilaş”ni bosing.", r.Version)
	}
	if title == "" {
		return
	}
	_ = m.Save(w)
	if pressed, _ := notify(title, text); pressed {
		if exe, err := os.Executable(); err == nil {
			start(exe, args...)
		}
	}
}

// keepDiary reads the disk once a day for the history, in the background.
func keepDiary(w core.Workspace, now time.Time, trial bool) {
	due := func(battery bool) bool {
		d := core.OpenDiary(w)
		return d.Due(now, battery) || (trial && d.Last != nil)
	}
	if !due(onBattery()) {
		return
	}
	calm(true)
	_, r := core.Survey(w, true, nil, nil)
	calm(false)
	// The app may have written meanwhile.
	if due(false) {
		d := core.OpenDiary(w)
		d.Note(r)
		_ = d.Save(w)
	}
}

func size(n int64) string {
	gb := float64(n) / (1 << 30)
	if gb < 1 {
		return til.Amount(fmt.Sprintf("%.0f MB", float64(n)/(1<<20)))
	}
	s := []byte(fmt.Sprintf("%.1f GB", gb))
	for i := range s {
		if s[i] == '.' {
			s[i] = ','
		}
	}
	return til.Amount(string(s))
}
