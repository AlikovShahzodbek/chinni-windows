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
	"time"

	"chinni/core"
)

var version = "0.1.0"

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

func main() {
	w, err := workspace()
	if err != nil {
		tell("Çinni oçilmadi: " + err.Error())
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == "--watch" {
		watch(w)
		return
	}
	if err := os.MkdirAll(w.Own(), 0o700); err != nil {
		tell("Çinni öz papkasini yarata olmadi: " + err.Error())
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == "--tray" {
		tray(w, len(os.Args) > 2 && os.Args[2] == "--new")
		return
	}
	file := filepath.Join(w.Own(), "oyna.json")
	quiet := os.Getenv("CHINNI_NO_WINDOW") != ""
	if url := alreadyOpen(file); url != "" {
		if !quiet {
			openWindow(w, url)
		}
		return
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		os.Exit(1)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tell("Çinni oçilmadi: " + err.Error())
		os.Exit(1)
	}
	s := newServer(w, hex.EncodeToString(raw), l.Addr().String())
	url := "http://" + s.host + "/?k=" + s.key
	if data, err := json.Marshal(address{url}); err == nil {
		_ = os.WriteFile(file, data, 0o600)
	}
	// Opened from the message: the list is what the person came for.
	if len(os.Args) > 1 && os.Args[1] == "--check" {
		s.run("scan", s.scan)
	}
	go func() { _ = http.Serve(l, s) }()
	keepTray()
	if quiet {
		fmt.Println(url)
	} else if err := openWindow(w, url); err != nil {
		tell("Oynani oçib bölmadi: " + err.Error())
		os.Remove(file)
		os.Exit(1)
	}
	s.waitUntilClosed()
	os.Remove(file)
}

func alreadyOpen(file string) string {
	data, err := os.ReadFile(file)
	var a address
	if err != nil || json.Unmarshal(data, &a) != nil || a.URL == "" {
		return ""
	}
	c := http.Client{Timeout: time.Second}
	r, err := c.Get(a.URL)
	if err != nil {
		return ""
	}
	r.Body.Close()
	if r.StatusCode != http.StatusOK || r.Header.Get("X-Chinni") == "" {
		return ""
	}
	return a.URL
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
		return
	}
	safe := int64(0)
	for _, it := range core.Scan(w, nil) {
		if it.Ticked {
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
		return
	}
	m.Notified = now
	_ = m.Save(w)
	drive := filepath.VolumeName(w.Drive)
	title, text := "Haftalik tekşiruv", fmt.Sprintf("%s keraksiz fayl yiğildi, %s diskida %s böş.", size(safe), drive, size(free))
	if soon && !full {
		title, text = drive+" disk tölib boryapti", fmt.Sprintf("Şu tezlikda taxminan %d kunda töladi, hozir %s böş.", max(1, fill.Days), size(free))
	}
	if full {
		title, text = drive+" disk tölib qolyapti", fmt.Sprintf("%s böş qoldi.", size(free))
		if safe > 0 {
			text += fmt.Sprintf(" %s joyni bexatar böşatiş mumkin.", size(safe))
		}
	}
	pressed, how := notify(title, text+" Körib tasdiqlaş uçun bosing.")
	if trial {
		os.Exit(how)
	}
	if pressed {
		if exe, err := os.Executable(); err == nil {
			start(exe, "--check")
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
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	s := []byte(fmt.Sprintf("%.1f GB", gb))
	for i := range s {
		if s[i] == '.' {
			s[i] = ','
		}
	}
	return string(s)
}
