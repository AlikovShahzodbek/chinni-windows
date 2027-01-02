package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chinni/core"
)

func ask(s *server, method, path, key, host, origin, body string) int {
	r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	r.Header.Set("X-Chinni", key)
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Code
}

func TestOnlyTheOwnWindowIsAnswered(t *testing.T) {
	s := newServer(core.Sandbox(t.TempDir()), "secret", "127.0.0.1:5")
	for _, c := range []struct {
		method, path, key, host, origin string
		want                            int
	}{
		{"GET", "/state", "secret", s.host, "", 200},
		{"GET", "/state", "", s.host, "", 403},
		{"GET", "/state", "wrong", s.host, "", 403},
		{"GET", "/state", "secret", "evil.example:5", "", 403},
		{"POST", "/done", "secret", s.host, "http://evil.example", 403},
		{"POST", "/done", "secret", s.host, "http://" + s.host, 200},
		// In a link the key opens nothing that changes anything.
		{"POST", "/done?k=secret", "", s.host, "", 403},
	} {
		if got := ask(s, c.method, c.path, c.key, c.host, c.origin, "{}"); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

func idle(t *testing.T, s *server) {
	for range 200 {
		s.mu.Lock()
		b := s.busy
		s.mu.Unlock()
		if b == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("still busy")
}

func TestCleaningTakesOnlyWhatWasAsked(t *testing.T) {
	w := core.Sandbox(t.TempDir())
	put := func(p string) string {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, make([]byte, 2_000_000), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	npm, yarn := put(filepath.Join(w.Local, "npm-cache", "_cacache", "a")), put(filepath.Join(w.Local, "Yarn", "Cache", "a"))
	s := newServer(w, "k", "h:1")
	post := func(path, body string) {
		if c := ask(s, http.MethodPost, path, "k", s.host, "", body); c != 200 {
			t.Fatal(path, c)
		}
		idle(t, s)
	}
	post("/scan", "{}")
	post("/clean", `{"ids":["npm","C:\\Windows","nope"]}`)
	if _, err := os.Stat(npm); err == nil {
		t.Fatal("stayed")
	}
	if _, err := os.Stat(yarn); err != nil {
		t.Fatal("was not asked for")
	}
	b := core.Waiting(w)
	if len(b) != 1 || s.outcome.Count != 1 {
		t.Fatalf("%+v %+v", b, s.outcome)
	}
	post("/restore", `{"ids":["`+b[0].ID+`"]}`)
	if _, err := os.Stat(npm); err != nil {
		t.Fatal(err)
	}
	// What has been freed is added up over the runs.
	for _, want := range []int64{2_000_000, 4_000_000} {
		put(npm)
		post("/scan", "{}")
		post("/clean", `{"ids":["npm"]}`)
		post("/erase", `{"ids":["`+core.Waiting(w)[0].ID+`"]}`)
		if o := s.outcome; o.Count != 1 || o.Freed != want || o.Before == 0 || o.After == 0 || core.Remember(w).Freed != want {
			t.Fatalf("%+v", o)
		}
	}
}

func TestUninstallingLeadsToTheLeftovers(t *testing.T) {
	w := core.Sandbox(t.TempDir())
	left := filepath.Join(w.Roaming, "Slack")
	os.MkdirAll(left, 0o755)
	list := []core.App{{ID: "men:s", Name: "Slack", Command: "nothing"}, {ID: "men:o", Name: "Other"}}
	w.Installed = func() ([]core.App, bool) { return append([]core.App{}, list...), true }
	s := newServer(w, "k", "h:1")
	post := func(path, body string) {
		if c := ask(s, http.MethodPost, path, "k", s.host, "", body); c != 200 {
			t.Fatal(path, c)
		}
		idle(t, s)
	}
	post("/apps", "{}")
	// An unknown program and one without a plain uninstaller: nothing is started, nothing is offered.
	for _, id := range []string{"C:\\\\x.exe", "men:s"} {
		post("/uninstall", `{"what":"`+id+`"}`)
		if s.outcome.Count != 0 || len(s.outcome.Failed) != 1 || len(s.remains) != 0 || len(s.apps) != 2 {
			t.Fatalf("%+v", s.outcome)
		}
	}
	exe := filepath.Join(w.Home, "unins.exe")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	list[0].Command = exe
	post("/apps", "{}")
	// Taken away by other means meanwhile: straight to the leftovers.
	list = list[1:]
	post("/uninstall", `{"what":"men:s"}`)
	if s.outcome.Count != 1 || len(s.remains) != 1 || len(s.apps) != 1 {
		t.Fatalf("%+v %+v", s.outcome, s.remains)
	}
	post("/clean", `{"ids":["`+strings.ReplaceAll(s.remains[0].ID, `\`, `\\`)+`"]}`)
	if _, err := os.Stat(left); err == nil || len(s.remains) != 0 || len(core.Waiting(w)) != 1 {
		t.Fatalf("%+v", s.outcome)
	}
}

// The scan does not wait for the copies of agents, but fills their list by itself.
func TestTheScanLooksForCopiesToo(t *testing.T) {
	s := newServer(core.Sandbox(t.TempDir()), "k", "h:1")
	if ask(s, http.MethodPost, "/scan", "k", s.host, "", "{}") != 200 {
		t.Fatal("refused")
	}
	idle(t, s)
	for i := 0; i < 200; i++ {
		if st := s.state(); !st.Seeking && st.Agents != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("never found out")
}
