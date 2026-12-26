package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"chinni/core"
)

func TestNewerComparesNumbers(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.10.0", "0.9.9", true}, {"0.9.9", "0.10.0", false}, {"1.0.0", "1.0.0", false}, {"1.0.1", "1.0.0", true}, {"0.9.0", "1.0.0", false}} {
		if newer(c.a, c.b) != c.want {
			t.Errorf("%+v", c)
		}
	}
}

// published stands in for GitHub.
func published(t *testing.T, r Release, exe []byte) string {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/latest/download/versiya.json":
			_ = json.NewEncoder(w).Encode(r)
		case "/download/v" + r.Version + "/Chinni.exe":
			_, _ = w.Write(exe)
		case "/away/latest/download/versiya.json":
			http.Redirect(w, q, "http://example.com/versiya.json", http.StatusFound)
		default:
			http.NotFound(w, q)
		}
	}))
	t.Cleanup(h.Close)
	return h.URL
}

func of(version string, exe []byte) Release {
	sum := sha256.Sum256(exe)
	return Release{Version: version, Size: int64(len(exe)), SHA256: hex.EncodeToString(sum[:])}
}

func TestLatestRefusesWhatIsNotARelease(t *testing.T) {
	good := of("9.0.0", []byte("x"))
	if r, err := latest(published(t, good, nil)); err != nil || r.Version != "9.0.0" {
		t.Fatal(r, err)
	}
	for name, spoil := range map[string]func(*Release){
		"path in version": func(r *Release) { r.Version = "../../x" },
		"no sum":          func(r *Release) { r.SHA256 = "" },
		"no size":         func(r *Release) { r.Size = 0 },
		"too big":         func(r *Release) { r.Size = biggest + 1 },
	} {
		r := good
		spoil(&r)
		if _, err := latest(published(t, r, nil)); err != errWrong {
			t.Error(name, err)
		}
	}
	if _, err := latest(published(t, good, nil) + "/away"); err != errNet {
		t.Error("followed elsewhere", err)
	}
}

func TestDownloadKeepsOnlyThePublishedFile(t *testing.T) {
	body := []byte(strings.Repeat("çinni", 50_000))
	no := func() bool { return false }
	try := func(r Release, sent []byte, stopped func() bool) error {
		to := filepath.Join(t.TempDir(), "yangi.exe")
		err := download(published(t, r, sent), r, to, stopped, func(int64) {})
		got, e := os.ReadFile(to)
		if err != nil && !os.IsNotExist(e) {
			t.Error("left behind after", err)
		}
		if err == nil && string(got) != string(body) {
			t.Error("not the same")
		}
		return err
	}
	r := of("9.0.0", body)
	if err := try(r, body, no); err != nil {
		t.Fatal(err)
	}
	flipped := append([]byte{}, body...)
	flipped[1000] ^= 1
	for name, sent := range map[string][]byte{"changed": flipped, "short": body[:len(body)-1], "long": append(append([]byte{}, body...), 'x'), "empty": nil} {
		if err := try(r, sent, no); err != errWrong {
			t.Error(name, err)
		}
	}
	if err := try(r, body, func() bool { return true }); err != errStopped {
		t.Error(err)
	}
}

// The whole way with real programs: a version that opens takes over, one that does not leaves everything as it was.
func TestRenewal(t *testing.T) {
	dir, ext := t.TempDir(), ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	build := func(name string, args ...string) []byte {
		file := filepath.Join(dir, name+ext)
		if out, err := exec.Command("go", append([]string{"build", "-buildvcs=false", "-o", file}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	good, bad := build("good", "-ldflags", "-X main.built=99.0.0", "."), build("bad", "./testdata/buzuq")
	other := of("98.0.0", good)
	damaged := of("99.0.0", good)
	damaged.SHA256 = strings.Repeat("0", 64)
	for _, c := range []struct {
		name string
		r    Release
		exe  []byte
		want error
	}{{"good", of("99.0.0", good), good, nil}, {"does not open", of("99.0.0", bad), bad, errDead}, {"another version inside", other, good, errDead}, {"damaged", damaged, good, errWrong}} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("CHINNI_SANDBOX", root)
			t.Setenv("CHINNI_NO_WINDOW", "1")
			w := core.Sandbox(root)
			if err := os.MkdirAll(w.Own(), 0o700); err != nil {
				t.Fatal(err)
			}
			at := httptest.NewUnstartedServer(nil)
			s := newServer(w, "eski", at.Listener.Addr().String())
			at.Config.Handler = s
			at.Start()
			defer at.Close()
			s.exe, s.source = filepath.Join(t.TempDir(), "Chinni"+ext), published(t, c.r, c.exe)
			if err := os.WriteFile(s.exe, []byte("eski"), 0o755); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(w.Own(), "oyna.json")
			writeAddress(file, s.url())
			s.look()
			if s.release == nil {
				t.Fatal("not offered", s.looking)
			}
			err := s.renew(*s.release)
			if s.next != nil {
				// It closes by itself when no window comes; here that is not waited for.
				defer func() { _ = s.next.Kill(); time.Sleep(500 * time.Millisecond) }()
			}
			if err != c.want {
				t.Fatal(err)
			}
			now, _ := os.ReadFile(s.exe)
			fresh, old := beside(s.exe)
			if _, err := os.Stat(fresh); err == nil {
				t.Error("download left behind")
			}
			if c.want != nil {
				if string(now) != "eski" || lastAddress(file) != s.url() {
					t.Fatal("the old one is not back")
				}
				if _, err := os.Stat(old); err == nil {
					t.Error("old name left behind")
				}
				return
			}
			if string(now) != string(good) || answer(lastAddress(file)) != "99.0.0" {
				t.Fatal("the new one has not taken over")
			}
		})
	}
}

func TestReminderIsPutOff(t *testing.T) {
	w := core.Sandbox(t.TempDir())
	npm := filepath.Join(w.Local, "npm-cache", "_cacache", "a")
	os.MkdirAll(filepath.Dir(npm), 0o755)
	if err := os.WriteFile(npm, make([]byte, 2_000_000), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newServer(w, "k", "h:1")
	post := func(path, body string) {
		if c := ask(s, http.MethodPost, path, "k", s.host, "", body); c != 200 {
			t.Fatal(path, c)
		}
		idle(t, s)
	}
	post("/scan", "{}")
	post("/clean", `{"ids":["npm"]}`)
	if x := s.state(); x.Remind || len(x.Overdue) != 0 {
		t.Fatal("too early")
	}
	age(t, w, core.Waiting(w)[0].ID, 31)
	if x := s.state(); !x.Remind || len(x.Overdue) != 1 || len(x.Basket) != 1 {
		t.Fatalf("%+v", x)
	}
	post("/later", "{}")
	if x := s.state(); x.Remind || len(x.Overdue) != 1 || len(x.Basket) != 1 {
		t.Fatal("not put off, or gone by itself")
	}
}

// age makes a thing in the basket older.
func age(t *testing.T, w core.Workspace, id string, days int) {
	found, _ := filepath.Glob(filepath.Join(w.Own(), "Savat", id, "info.json"))
	if len(found) != 1 {
		t.Fatal(found)
	}
	var b map[string]any
	data, _ := os.ReadFile(found[0])
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	b["when"] = time.Now().AddDate(0, 0, -days)
	data, _ = json.Marshal(b)
	if err := os.WriteFile(found[0], data, 0o600); err != nil {
		t.Fatal(err)
	}
}
