package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type agentPC struct {
	*pc
	repo string
}

func (p agentPC) git(folder string, args ...string) string {
	p.Helper()
	c := exec.Command("git", append([]string{"-c", "user.name=s", "-c", "user.email=s@s", "-c", "core.autocrlf=false", "-c", "protocol.file.allow=always"}, args...)...)
	c.Dir = folder
	out, err := c.CombinedOutput()
	if err != nil {
		p.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

func (p agentPC) write(path, text string) {
	p.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		p.Fatal(err)
	}
}

// rest makes a copy look untouched for ten days, as agents leave them.
func (p agentPC) rest(folder string) {
	then := time.Now().AddDate(0, 0, -10)
	filepath.Walk(folder, func(f string, _ os.FileInfo, _ error) error { return os.Chtimes(f, then, then) })
}

// newAgentPC is a project sent to a server, with one copy made by an agent.
func newAgentPC(t *testing.T) (agentPC, string) {
	if gitProgram() == "" {
		t.Skip("no git here")
	}
	p := agentPC{pc: newPC(t)}
	p.repo = filepath.Join(p.w.Home, "ishlar", "dokon")
	server := filepath.Join(p.w.Drive, "server.git")
	os.MkdirAll(p.repo, 0o755)
	p.git(p.repo, "init", "-q", "-b", "main")
	p.write(filepath.Join(p.repo, "a.js"), "salom")
	p.write(filepath.Join(p.repo, ".gitignore"), "node_modules/\n.env\nout/\n")
	p.write(filepath.Join(p.repo, ".env"), "KALIT=1")
	p.git(p.repo, "add", "-A")
	p.git(p.repo, "commit", "-qm", "bir")
	p.git(p.w.Drive, "init", "-q", "--bare", server)
	p.git(p.repo, "remote", "add", "origin", server)
	p.git(p.repo, "push", "-q", "origin", "main")
	copy := filepath.Join(p.repo, ".claude", "worktrees", "brave-fox")
	p.git(p.repo, "worktree", "add", "-q", "-b", "claude/brave-fox", copy)
	p.rest(copy)
	return p, copy
}

func (p agentPC) one() Item {
	p.Helper()
	list := ScanAgents(p.w, still)
	if len(list) != 1 {
		p.Fatalf("%+v", list)
	}
	return list[0]
}

func TestAgentCopyGoesAndComesBack(t *testing.T) {
	p, copy := newAgentPC(t)
	p.write(filepath.Join(copy, "node_modules", "x", "i.js"), "1")
	p.write(filepath.Join(copy, ".env"), "KALIT=1")
	p.rest(copy)
	it := p.one()
	if it.Open || it.Verdict != Safe || !it.Ticked || it.Name != "dokon: brave-fox" {
		t.Fatalf("%+v", it)
	}
	b, err := MoveAway(p.w, it)
	if err != nil || there(copy) {
		t.Fatal(err)
	}
	if err := PutBack(p.w, b.ID); err != nil || p.git(copy, "status", "--porcelain") != "" {
		t.Fatal("the copy does not work again", err)
	}
	if b, err = MoveAway(p.w, p.one()); err != nil {
		t.Fatal(err)
	}
	if err := Erase(p.w, b.ID, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.git(p.repo, "worktree", "list"), "brave-fox") {
		t.Fatal("the project still remembers it")
	}
	p.git(p.repo, "checkout", "-q", "claude/brave-fox")
}

// Everything that would be lost has to hold the copy back, both in the list and right before it moves.
func TestAgentCopyWithWorkStays(t *testing.T) {
	for name, do := range map[string]func(p agentPC, copy string){
		"changed":   func(p agentPC, c string) { p.write(filepath.Join(c, "a.js"), "boshqa") },
		"same size": func(p agentPC, c string) { p.write(filepath.Join(c, "a.js"), "SALOM") },
		"new":       func(p agentPC, c string) { p.write(filepath.Join(c, "ğ yangi.js"), "1") },
		"deleted":   func(p agentPC, c string) { os.Remove(filepath.Join(c, "a.js")) },
		"staged": func(p agentPC, c string) {
			p.write(filepath.Join(c, "b.js"), "1")
			p.git(c, "add", "b.js")
			os.Remove(filepath.Join(c, "b.js"))
		},
		"detached": func(p agentPC, c string) {
			p.git(c, "checkout", "-q", "--detach")
			p.git(c, "commit", "-q", "--allow-empty", "-m", "faqat shu yerda")
		},
		"locked": func(p agentPC, c string) { p.git(p.repo, "worktree", "lock", c) },
		"merge": func(p agentPC, c string) {
			p.write(filepath.Join(p.repo, ".git", "worktrees", "brave-fox", "MERGE_HEAD"), "x")
		},
		"assumed": func(p agentPC, c string) {
			p.git(c, "update-index", "--assume-unchanged", "a.js")
			p.write(filepath.Join(c, "a.js"), "yashirin")
		},
		"skipped": func(p agentPC, c string) {
			p.git(c, "update-index", "--skip-worktree", "a.js")
			p.write(filepath.Join(c, "a.js"), "yashirin")
		},
		"nested":     func(p agentPC, c string) { p.git(c, "init", "-q", filepath.Join(c, "out", "boshqa")) },
		"no project": func(p agentPC, c string) { os.Rename(p.repo+"/.git", p.repo+"/.git-old") },
		"broken":     func(p agentPC, c string) { os.RemoveAll(filepath.Join(p.repo, ".git", "objects")) },
		"exclude all": func(p agentPC, c string) {
			p.git(c, "config", "status.showUntrackedFiles", "no")
			p.write(filepath.Join(c, "z"), "1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, copy := newAgentPC(t)
			before := p.one()
			do(p, copy)
			p.rest(copy)
			if _, err := MoveAway(p.w, before); err == nil || err == ErrOutside || !there(copy) {
				t.Fatal("moved with work in it", err)
			}
			if it := p.one(); !it.Open || it.Ticked {
				t.Fatalf("%+v", it)
			}
		})
	}
}

func TestAgentCopyToLookAt(t *testing.T) {
	for name, do := range map[string]func(p agentPC, copy string){
		"unsent": func(p agentPC, c string) { p.git(c, "commit", "-q", "--allow-empty", "-m", "yuborilmagan") },
		".env":   func(p agentPC, c string) { p.write(filepath.Join(c, ".env"), "KALIT=2") },
		"out":    func(p agentPC, c string) { p.write(filepath.Join(c, "out", "ovoz.wav"), "1") },
	} {
		t.Run(name, func(t *testing.T) {
			p, copy := newAgentPC(t)
			before := p.one()
			do(p, copy)
			p.rest(copy)
			if _, err := MoveAway(p.w, before); err != ErrChanged {
				t.Fatal("what the person saw is no longer so", err)
			}
			it := p.one()
			if it.Open || it.Ticked || it.Verdict != Review {
				t.Fatalf("%+v", it)
			}
			if _, err := MoveAway(p.w, it); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFreshCopyStays(t *testing.T) {
	p, copy := newAgentPC(t)
	before := p.one()
	os.Chtimes(filepath.Join(copy, "a.js"), time.Now(), time.Now())
	if it := p.one(); !it.Open {
		t.Fatalf("%+v", it)
	}
	if _, err := MoveAway(p.w, before); err != ErrChanged {
		t.Fatal(err)
	}
}

// Commits that only the record of the copy knows keep the record.
func TestRecordWithOldCommitsStays(t *testing.T) {
	p, copy := newAgentPC(t)
	p.git(copy, "commit", "-q", "--allow-empty", "-m", "tashlab ketilgan")
	p.git(copy, "reset", "-q", "--hard", "HEAD~1")
	p.rest(copy)
	b, err := MoveAway(p.w, p.one())
	if err != nil {
		t.Fatal(err)
	}
	if err := Erase(p.w, b.ID, nil); err != nil || !strings.Contains(p.git(p.repo, "worktree", "list"), "brave-fox") {
		t.Fatal("the old commit is forgotten", err)
	}
}

func TestOnlyFoldersOfAgents(t *testing.T) {
	p, _ := newAgentPC(t)
	d := p.disk()
	p.git(p.repo, "worktree", "add", "-q", filepath.Join(p.w.Home, "ishlar", "ozimniki"))
	other := filepath.Join(d, "x", ".claude", "worktrees", "tez-tulki")
	p.git(p.repo, "worktree", "add", "-q", other)
	cursor := filepath.Join(p.w.Home, ".cursor", "worktrees", "dokon", "abc")
	p.git(p.repo, "worktree", "add", "-q", cursor)
	p.rest(other)
	p.rest(cursor)
	list := ScanAgents(p.w, still)
	if len(list) != 3 {
		t.Fatalf("%+v", list)
	}
	for _, it := range list {
		if b, err := MoveAway(p.w, it); err != nil {
			t.Fatal(it.Name, err)
		} else if err := PutBack(p.w, b.ID); err != nil {
			t.Fatal(it.Name, err)
		}
	}
	for _, bad := range []string{filepath.Join(p.w.Home, "ishlar", "ozimniki"), p.repo, filepath.Join(p.repo, ".claude", "worktrees"), filepath.Join(p.w.Local, ".claude", "worktrees", "a"), filepath.Join(p.w.Drive, "Windows", ".claude", "worktrees", "a")} {
		if _, _, ok := p.w.agentCopy(bad); ok {
			t.Fatal(bad)
		}
	}
}
