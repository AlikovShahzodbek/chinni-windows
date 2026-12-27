package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"chinni/til"
)

// The app renews itself from the releases of its own repository. The build that has passed the checks on Windows
// is published together with its size and SHA-256. A file that does not match never comes near the running
// program, and until the new version has answered by itself, the old one stays open and can take its place back.

//go:embed versiya.json
var about []byte

// built is set only by the builds made for trying the renewal.
var built string

// Release is versiya.json: in the repository the version and its news, in a release also what the file must be.
type Release struct {
	Version string   `json:"version"`
	News    []string `json:"news"`
	// The same in Russian and English.
	NewsRu []string `json:"news_ru,omitempty"`
	NewsEn []string `json:"news_en,omitempty"`
	Size   int64    `json:"size"`
	SHA256 string   `json:"sha256"`
}

var own = func() Release {
	var r Release
	if json.Unmarshal(about, &r) != nil || !numbered.MatchString(r.Version) {
		panic("versiya.json")
	}
	if built != "" {
		r.Version = built
	}
	return r
}()

var version = own.Version

const releases = "https://github.com/AlikovShahzodbek/chinni-windows/releases"

// source is where new versions come from. A trial in a sandbox may only name this very computer, or nothing.
func source() string {
	if os.Getenv("CHINNI_SANDBOX") == "" {
		return releases
	}
	if at := os.Getenv("CHINNI_RELEASES"); strings.HasPrefix(at, "http://127.0.0.1:") {
		return at
	}
	return ""
}

var (
	numbered = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)
	summed   = regexp.MustCompile(`^[0-9a-f]{64}$`)

	errNet     = errors.New("GitHubga ulanib bölmadi. Internetni tekşirib, qayta urining")
	errWrong   = errors.New("Yuklangan fayl buzuq yoki notöğri, örnatilmadi")
	errFolder  = errors.New("Çinni turgan papkaga yozib bölmadi. Uni boşqa papkaga köçirib, qayta urining")
	errDead    = errors.New("Yangi versiya işga tuşmadi, eskisi joyida qoldi")
	errStopped = errors.New("Töxtatildi")
)

const (
	biggest = 200 << 20
	// startIn is how long the new version has to answer.
	startIn = 25 * time.Second
)

// newer compares the numbers, not the letters: 0.10.0 comes after 0.9.0.
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

func fetch(ctx context.Context, from, path string) (*http.Response, error) {
	base, err := url.Parse(from)
	if err != nil {
		return nil, err
	}
	c := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		h := r.URL.Hostname()
		github := r.URL.Scheme == "https" && (h == "github.com" || strings.HasSuffix(h, ".githubusercontent.com"))
		if len(via) > 5 || (!github && r.URL.Host != base.Host) {
			return errNet
		}
		return nil
	}}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, from+path, nil)
	if err != nil {
		return nil, err
	}
	// Nothing about the computer or the person.
	r.Header.Set("User-Agent", "Chinni")
	a, err := c.Do(r)
	if err != nil {
		return nil, errNet
	}
	if a.StatusCode != http.StatusOK {
		a.Body.Close()
		return nil, errNet
	}
	return a, nil
}

// news are what is new, in the language of the person.
func (r Release) news() []string {
	list := r.News
	switch {
	case til.Now() == til.Russian && len(r.NewsRu) > 0:
		return r.NewsRu
	case til.Now() == til.English && len(r.NewsEn) > 0:
		return r.NewsEn
	case til.Now() == til.Short:
		return list
	}
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = til.Plain(n)
	}
	return out
}

// latest tells what the newest published version is.
func latest(from string) (Release, error) {
	var r Release
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	a, err := fetch(ctx, from, "/latest/download/versiya.json")
	if err != nil {
		return r, err
	}
	defer a.Body.Close()
	data, err := io.ReadAll(io.LimitReader(a.Body, 64<<10))
	if err != nil {
		return r, errNet
	}
	if json.Unmarshal(data, &r) != nil || !numbered.MatchString(r.Version) || !summed.MatchString(r.SHA256) || r.Size <= 0 || r.Size > biggest {
		return Release{}, errWrong
	}
	return r, nil
}

// download brings the program of a release into a file and keeps it only when it is byte for byte the published one.
func download(from string, r Release, to string, stopped func() bool, note func(int64)) (err error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return errFolder
	}
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(to)
		}
	}()
	// A line that has gone quiet is given up, and so is one the person no longer wants to wait for.
	came := make(chan struct{}, 1)
	go func() {
		last, tick := time.Now(), time.NewTicker(200*time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-came:
				last = time.Now()
			case <-tick.C:
				if stopped() || time.Since(last) > 40*time.Second {
					cancel()
					return
				}
			}
		}
	}()
	failed := func(e error) error {
		if stopped() {
			return errStopped
		}
		return e
	}
	a, err := fetch(ctx, from, "/download/v"+r.Version+"/Chinni.exe")
	if err != nil {
		return failed(err)
	}
	defer a.Body.Close()
	sum, got, part := sha256.New(), int64(0), make([]byte, 128<<10)
	for {
		n, err := a.Body.Read(part)
		if got += int64(n); got > r.Size {
			return errWrong
		}
		sum.Write(part[:n])
		if _, e := f.Write(part[:n]); e != nil {
			return errFolder
		}
		note(got)
		select {
		case came <- struct{}{}:
		default:
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return failed(errNet)
		}
	}
	if got != r.Size || hex.EncodeToString(sum.Sum(nil)) != r.SHA256 {
		return errWrong
	}
	if f.Sync() != nil || f.Close() != nil {
		return errFolder
	}
	return failed(nil)
}

// says asks a program for its version without letting it do anything else.
func says(exe string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		out, err := exec.CommandContext(ctx, exe, "--version").Output()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
		// An antivirus may still be holding a file that has just been written.
		var ended *exec.ExitError
		if errors.As(err, &ended) || ctx.Err() != nil {
			return ""
		}
		time.Sleep(time.Second)
	}
}

// beside are the names the new and the old program carry while they change places.
func beside(exe string) (fresh, old string) {
	base := strings.TrimSuffix(exe, filepath.Ext(exe))
	return base + ".yangi" + filepath.Ext(exe), base + ".eski" + filepath.Ext(exe)
}

func rename(from, to string) error {
	var err error
	for range 20 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

// swap puts the new program in the place of the old one. Windows lets a running program be renamed, not overwritten.
func swap(exe, fresh, old string) error {
	if rename(exe, old) != nil {
		return errFolder
	}
	if rename(fresh, exe) != nil {
		return undo(exe, fresh, old, errFolder)
	}
	return nil
}

// undo gives the old program its place back.
func undo(exe, fresh, old string, why error) error {
	if _, err := os.Stat(exe); err == nil {
		_ = rename(exe, fresh)
	}
	if rename(old, exe) != nil {
		return errors.New("Yangilaniş oxiriga yetmadi. Eski nusxa şu yerda: " + old)
	}
	_ = os.Remove(fresh)
	return why
}

// sweep takes away what the last renewal has left. While the old version is still open Windows does not let its file
// go, so the way back cannot be lost here.
func sweep(exe string) {
	fresh, old := beside(exe)
	_ = os.Remove(fresh)
	for range 60 {
		if err := os.Remove(old); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(2 * time.Second)
	}
}

// look asks for the newest version. It never gets in the way of anything else.
func (s *server) look() {
	s.mu.Lock()
	if s.source == "" || s.looking == "now" {
		s.mu.Unlock()
		return
	}
	s.looking = "now"
	s.mu.Unlock()
	s.changed()
	r, err := latest(s.source)
	s.mu.Lock()
	switch {
	case err != nil:
		s.looking = "failed"
	case newer(r.Version, version):
		s.looking, s.release = "done", &r
	default:
		s.looking, s.release = "done", nil
	}
	s.mu.Unlock()
	s.changed()
}

func (s *server) update() {
	s.mu.Lock()
	r := s.release
	s.stopped = false
	s.mu.Unlock()
	if r == nil {
		return
	}
	err := s.renew(*r)
	s.mu.Lock()
	if err == nil {
		s.moved = true
	} else if err != errStopped {
		s.outcome = &Outcome{What: "update", Name: r.Version, Failed: []Failure{{"Çinni " + r.Version, err.Error()}}}
	}
	s.mu.Unlock()
}

func (s *server) renew(r Release) error {
	if s.exe == "" {
		return errFolder
	}
	s.aim(r.Size)
	name := "Çinni " + r.Version
	s.at(name, 0, true)
	fresh, old := beside(s.exe)
	if err := download(s.source, r, fresh, s.isStopped, func(n int64) { s.at(name, n, true) }); err != nil {
		return err
	}
	if says(fresh) != r.Version {
		os.Remove(fresh)
		return errDead
	}
	if err := swap(s.exe, fresh, old); err != nil {
		return err
	}
	c := exec.Command(s.exe, "--updated")
	if c.Start() != nil {
		return undo(s.exe, fresh, old, errDead)
	}
	s.next = c.Process
	ended := make(chan struct{})
	go func() { _ = c.Wait(); close(ended) }()
	file, mine := filepath.Join(s.w.Own(), "oyna.json"), s.url()
	for end := time.Now().Add(startIn); time.Now().Before(end); {
		if at := lastAddress(file); at != "" && at != mine && answer(at) == r.Version {
			renewTray()
			return nil
		}
		select {
		case <-ended:
			end = time.Time{}
		case <-time.After(200 * time.Millisecond):
		}
	}
	_ = c.Process.Kill()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
	}
	writeAddress(file, mine)
	return undo(s.exe, fresh, old, errDead)
}
