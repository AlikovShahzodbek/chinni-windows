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
}
