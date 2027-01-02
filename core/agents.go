package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Agents such as Claude Code, Cursor and Codex work in a copy of a project of their own, a git worktree, and leave it behind.
// A copy is offered only after git itself says that all of it is kept elsewhere: anything unsaved, or any doubt, and it stays.

// Three levels: what git fully keeps is safe and ticked, what the person may miss has a note and waits for them,
// and what would be lost for good is shown but cannot be chosen.

// Agents is both the section and the place of these copies.
const Agents = "agents"

// recent is no reason to keep it, only to ask.
const recent = "Oxirgi uç kunda işlatilgan, suhbati davom etayotgan bölişi mumkin"

const (
	restAfter = 3 * day
	gitWait   = 2 * time.Minute
)

var (
	errNoGit    = errors.New("Git topilmadi, içida saqlanmagan iş bor-yöqligini bilib bölmaydi")
	errNoAnswer = errors.New("Git tekşira olmadi, şuning uçun tegilmaydi")
	errOrphan   = errors.New("Asosiy loyihasi topilmadi, işi saqlangan-saqlanmaganini bilib bölmaydi")
	errLocked   = errors.New("Agent uni band qilib qöygan (git lock)")
	errMidway   = errors.New("Tugallanmagan merge yoki rebase bor")
	errOnly     = errors.New("Commitlari heç bir brançda yöq, faqat şu yerda turibdi")
	errNested   = errors.New("Içida boşqa git loyihasi bor")
	errHidden   = errors.New("Git kuzatmaydigan qilib belgilangan fayllari bor")
	errWorking  = errors.New("Bugun özgargan, agent hali işlayotgan bölişi mumkin")
)

// The folders where agents keep their copies. After them come at most three names: the project, the copy, or both.
var agentFolders = map[string]string{".claude/worktrees": "Claude Code", ".claude-worktrees": "Claude Code", ".codex/worktrees": "Codex", ".cursor/worktrees": "Cursor", ".windsurf/worktrees": "Windsurf", ".grok/worktrees": "Grok", ".gemini/worktrees": "Gemini"}

// agentCopy tells whether a path is where an agent puts a copy, by its names alone.
func (w Workspace) agentCopy(target string) (root, agent string, ok bool) {
	for _, r := range w.roots() {
		names, in := below(target, r)
		if !in {
			continue
		}
		for i := range names {
			before := filepath.Join(append([]string{r}, names[:i]...)...)
			for n, who := range agentFolders {
				k := strings.Count(n, "/") + 1
				if rest := len(names) - i - k; rest < 1 || rest > 3 || !strings.EqualFold(strings.Join(names[i:i+k], "/"), n) {
					continue
				}
				if i > 0 {
					if _, ok := w.projectRoot(before); !ok {
						return "", "", false
					}
				}
				return r, who, true
			}
		}
		return "", "", false
	}
	return "", "", false
}

// claudeBranch begins the branches that Claude makes for its copies.
const claudeBranch = "ref: refs/heads/claude/"

// agentOf also knows the copies of Claude in a folder the person chose in its settings. There the names tell nothing:
// git has to have it as a copy, on a branch that Claude made.
func (w Workspace) agentOf(target string) (root, agent string, ok bool) {
	if root, agent, ok = w.agentCopy(target); ok {
		return root, agent, true
	}
	if root, ok = w.projectRoot(target); !ok {
		return "", "", false
	}
	c, err := openCopy(target)
	if err != nil || !strings.HasPrefix(readLine(filepath.Join(c.record, "HEAD")), claudeBranch) {
		return "", "", false
	}
	return root, "Claude Code", true
}

// claudeLock is what Claude Code writes when it locks a copy for the time it works there.
var claudeLock = regexp.MustCompile(`^claude (?:agent|session) .+ \(pid ([0-9]{1,10})(?: start [^()]+)?\)$`)

// locked tells whether the copy is held. A lock of Claude Code is over when the process that took it is:
// a closed window or a crash leaves the lock behind. Any other lock was set by somebody on purpose.
func locked(record string) bool {
	file := filepath.Join(record, "locked")
	e, err := Stat(file)
	if os.IsNotExist(err) {
		return false
	}
	if err != nil {
		return true
	}
	m := claudeLock.FindStringSubmatch(readLine(file))
	if m == nil {
		return true
	}
	pid, err := strconv.ParseUint(m[1], 10, 32)
	return err != nil || pid == 0 || !ended(uint32(pid), e.Modified)
}

// roots are the home folder, the other disks and the disk of Windows, in the order in which a path is looked for in them.
func (w Workspace) roots() []string {
	return append(append([]string{w.Home}, w.Others...), w.Drive)
}

// copyOfRepo is one copy and what it belongs to.
type copyOfRepo struct {
	path string
	// record is the folder git keeps about this copy inside the main project, common is the .git of the project.
	record, common string
}

func readLine(file string) string {
	data, err := os.ReadFile(long(file))
	if err != nil || len(data) > 1<<16 {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func from(base, p string) string {
	p = filepath.FromSlash(p)
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	return filepath.Clean(p)
}

// openCopy follows the file .git of a copy to its project, and back again.
func openCopy(folder string) (copyOfRepo, error) {
	c := copyOfRepo{path: folder}
	line := readLine(filepath.Join(folder, ".git"))
	if !strings.HasPrefix(line, "gitdir:") {
		return c, errOrphan
	}
	c.record = from(folder, strings.TrimSpace(strings.TrimPrefix(line, "gitdir:")))
	common := readLine(filepath.Join(c.record, "commondir"))
	back := readLine(filepath.Join(c.record, "gitdir"))
	if common == "" || back == "" {
		return c, errOrphan
	}
	c.common = from(c.record, common)
	if !Same(longName(filepath.Dir(from(c.record, back))), longName(folder)) || !Same(filepath.Dir(c.record), filepath.Join(c.common, "worktrees")) {
		return c, errOrphan
	}
	return c, nil
}

// git asks, never changes: no hooks, no watcher, no writing to the index, nothing from the network.
func git(folder, stdin string, args ...string) (string, error) {
	file := gitProgram()
	if file == "" {
		return "", errNoGit
	}
	ctx, stop := context.WithTimeout(context.Background(), gitWait)
	defer stop()
	c := exec.CommandContext(ctx, file, append([]string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.quotePath=false", "-c", "core.longPaths=true"}, args...)...)
	c.Dir = folder
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			c.Env = append(c.Env, v)
		}
	}
	c.Env = append(c.Env, "LC_ALL=C", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1")
	c.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	c.Stdout = &out
	quiet(c)
	if err := c.Run(); err != nil {
		return "", errNoAnswer
	}
	return out.String(), nil
}

// Made again by the tool of that name, wherever it lies.
var remade = map[string]bool{"node_modules": true, ".next": true, ".nuxt": true, ".turbo": true, ".parcel-cache": true, ".svelte-kit": true, ".angular": true, ".vite": true, "__pycache__": true, ".pytest_cache": true, ".mypy_cache": true,
	"coverage": true, ".nyc_output": true, ".ruff_cache": true, ".venv": true, ".tox": true, ".gradle": true, ".dart_tool": true, ".expo": true}

// Made again only where the file of the tool stands beside it. A bare "build" may hold hours of somebody's work.
var remadeBy = map[string][]string{"target": {"cargo.toml", "pom.xml"}, "build": {"build.gradle", "build.gradle.kts", "pubspec.yaml"}}

// builds tells whether package.json has a command that makes the folder dist again.
func builds(folder string) bool {
	data, err := os.ReadFile(long(filepath.Join(folder, "package.json")))
	var p struct {
		Scripts map[string]string `json:"scripts"`
	}
	return err == nil && json.Unmarshal(data, &p) == nil && p.Scripts["build"] != ""
}

// claudeAllows is where Claude Code notes the commands it was allowed in this copy. It means nothing without the copy.
const claudeAllows = ".claude/settings.local.json"

var remadeFiles = map[string]bool{".ds_store": true, "thumbs.db": true, "desktop.ini": true, "next-env.d.ts": true}

// inspect asks git about everything that would be lost with this copy. An error means that it has to stay.
// Otherwise it tells what the person should know first; with nothing to tell the copy is safe to clean.
func (c copyOfRepo) inspect() (note string, err error) {
	if locked(c.record) {
		return "", errLocked
	}
	for _, n := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG", "rebase-merge", "rebase-apply", "sequencer"} {
		if Exists(filepath.Join(c.record, n)) {
			return "", errMidway
		}
	}
	if Exists(filepath.Join(c.record, "modules")) || nested(c.path, 0) {
		return "", errNested
	}
	if top, err := git(c.path, "", "rev-parse", "--show-toplevel"); err != nil {
		return "", err
	} else if !Same(longName(filepath.Clean(filepath.FromSlash(strings.TrimSpace(top)))), longName(c.path)) {
		return "", errOrphan
	}
	// Marked by hand so that git does not look at it: a change there would not show below.
	flags, err := git(c.path, "", "ls-files", "-v", "-z")
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(flags, "\x00") {
		if len(l) < 3 {
			continue
		}
		if (l[0] >= 'a' && l[0] <= 'z') || (l[0] == 'S' && Exists(filepath.Join(c.path, filepath.FromSlash(l[2:])))) {
			return "", errHidden
		}
	}
	state, err := git(c.path, "", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=matching", "--ignore-submodules=none", "--no-renames")
	if err != nil {
		return "", err
	}
	var unsaved, own []string
	for _, l := range strings.Split(state, "\x00") {
		if len(l) < 4 {
			continue
		}
		name := l[3:]
		if l[:2] != "!!" {
			unsaved = append(unsaved, name)
		} else if !c.spare(name) {
			own = append(own, name)
		}
	}
	if len(unsaved) > 0 {
		return "", errors.New("Saqlanmagan işi bor: " + few(unsaved))
	}
	if _, err := git(c.path, "", "rev-parse", "--verify", "HEAD^{commit}"); err != nil {
		return "", err
	}
	// The branch itself stays in the project. A commit that is on none goes with the copy.
	kept, err := git(c.path, "", "for-each-ref", "--count=1", "--contains=HEAD", "--format=%(refname)", "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(kept) == "" {
		return "", errOnly
	}
	var notes []string
	if len(own) > 0 {
		notes = append(notes, "Git saqlamaydigan fayllari bor: "+few(own))
	}
	unsent, err := git(c.path, "", "rev-list", "--count", "HEAD", "--not", "--remotes")
	if err != nil {
		return "", err
	}
	if n := strings.TrimSpace(unsent); n != "0" {
		notes = append(notes, "Serverga yuborilmagan "+n+" ta commiti bor, branç asosiy loyihada qoladi")
	}
	return strings.Join(notes, "\n"), nil
}

func few(names []string) string {
	sort.Strings(names)
	if len(names) > 3 {
		return strings.Join(names[:3], ", ") + ", +" + strconv.Itoa(len(names)-3)
	}
	return strings.Join(names, ", ")
}

// spare tells whether something git ignores can go: a tool makes it again, or the project has the very same file.
func (c copyOfRepo) spare(name string) bool {
	dir := strings.HasSuffix(name, "/")
	name = strings.TrimSuffix(name, "/")
	base := strings.ToLower(path.Base(name))
	full := filepath.Join(c.path, filepath.FromSlash(name))
	if dir {
		if remade[base] || (base == "dist" && builds(filepath.Dir(full))) {
			return true
		}
		if name == ".claude" {
			// Ignored as a whole: look at each thing in it.
			list, err := List(full)
			for _, e := range list {
				in := name + "/" + e.Name
				if e.Dir && !e.Link {
					in += "/"
				}
				if !c.spare(in) {
					return false
				}
			}
			return err == nil
		}
		for _, f := range remadeBy[base] {
			if Exists(filepath.Join(filepath.Dir(full), f)) {
				return true
			}
		}
		if e, err := Stat(full); err != nil || e.Link {
			return err == nil
		}
		m, err := MeasureTree(full)
		return err == nil && !m.Partial && m.Size == 0
	}
	if name == claudeAllows || remadeFiles[base] || strings.HasSuffix(base, ".pyc") || strings.HasSuffix(base, ".tsbuildinfo") {
		return true
	}
	if e, err := Stat(full); err != nil {
		return false
	} else if e.Link {
		// The link goes, what it leads to stays.
		return true
	}
	if !strings.EqualFold(filepath.Base(c.common), ".git") {
		return false
	}
	other := filepath.Join(filepath.Dir(c.common), filepath.FromSlash(name))
	a, err := Stat(full)
	if err != nil {
		return false
	}
	b, err := Stat(other)
	if err != nil || b.Dir || b.Link || b.Cloud || a.Length != b.Length || a.Length > 64<<20 {
		return false
	}
	none := func(int64) {}
	x, err := digest(full, none)
	if err != nil {
		return false
	}
	y, err := digest(other, none)
	return err == nil && x == y
}

// nested looks for another repository inside. A folder that cannot be read counts as one.
func nested(folder string, depth int) bool {
	list, err := List(folder)
	if err != nil {
		return true
	}
	for _, e := range list {
		if depth > 0 && strings.EqualFold(e.Name, ".git") {
			return true
		}
		// Packages from the network, some of which come with their .git.
		if e.Dir && !e.Link && !strings.EqualFold(e.Name, "node_modules") && nested(filepath.Join(folder, e.Name), depth+1) {
			return true
		}
	}
	return false
}

// ScanAgents looks for the copies in the folders of agents. Nothing is changed.
func ScanAgents(w Workspace, progress Progress) []Item {
	var found []string
	var mu sync.Mutex
	add := func(folder string) {
		mu.Lock()
		found = append(found, folder)
		mu.Unlock()
	}
	// Many folders at once: one after another takes most of a minute on a full disk.
	var walks sync.WaitGroup
	free := make(chan struct{}, 32)
	var look func(folder string, depth int)
	look = func(folder string, depth int) {
		if e, err := Stat(filepath.Join(folder, ".git")); err == nil {
			if !e.Dir && !e.Link {
				add(folder)
			}
			return
		}
		if depth == 3 {
			return
		}
		list, _ := List(folder)
		for _, e := range list {
			if e.Dir && !e.Link && !e.Cloud {
				look(filepath.Join(folder, e.Name), depth+1)
			}
		}
	}
	var walk func(folder string, depth int)
	walk = func(folder string, depth int) {
		defer walks.Done()
		if depth > 7 {
			return
		}
		free <- struct{}{}
		progress(folder, 0)
		list, err := List(folder)
		<-free
		if err != nil {
			return
		}
		project := false
		for _, e := range list {
			if !e.Dir || e.Link || e.Cloud {
				continue
			}
			project = project || strings.EqualFold(e.Name, ".git")
			for n := range agentFolders {
				first, rest, two := strings.Cut(n, "/")
				if !strings.EqualFold(e.Name, first) {
					continue
				}
				at := filepath.Join(folder, e.Name)
				if two {
					at = filepath.Join(at, rest)
				}
				if s, err := Stat(at); err == nil && s.Dir && !s.Link {
					look(at, 0)
				}
			}
		}
		if project {
			records, _ := List(filepath.Join(folder, ".git", "worktrees"))
			for _, r := range records {
				record := filepath.Join(folder, ".git", "worktrees", r.Name)
				back := readLine(filepath.Join(record, "gitdir"))
				if back == "" {
					continue
				}
				at := filepath.Dir(from(record, back))
				if _, _, known := w.agentCopy(at); known {
					continue
				}
				if _, _, ok := w.agentOf(at); ok {
					add(at)
				}
			}
		}
		if project && depth > 0 {
			return
		}
		for _, e := range list {
			next := filepath.Join(folder, e.Name)
			if !e.Dir || e.Link || e.Cloud || e.System {
				continue
			}
			if _, ok := w.projectRoot(next); ok {
				walks.Add(1)
				go walk(next, depth+1)
			}
		}
	}
	seen := map[string]bool{}
	for _, r := range w.roots() {
		if !seen[strings.ToLower(r)] {
			seen[strings.ToLower(r)] = true
			walks.Add(1)
			go walk(r, 0)
		}
	}
	walks.Wait()
	sort.Strings(found)
	items := make([]Item, len(found))
	var wg sync.WaitGroup
	turn := make(chan struct{}, 4)
	for i, f := range found {
		wg.Add(1)
		go func() {
			defer wg.Done()
			turn <- struct{}{}
			defer func() { <-turn }()
			progress(f, 0)
			items[i] = w.agentItem(f)
			progress(f, items[i].Size)
		}()
	}
	wg.Wait()
	out := []Item{}
	for _, it := range items {
		if it.ID != "" {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Open != out[j].Open {
			return !out[i].Open
		}
		return out[i].Size > out[j].Size
	})
	return out
}

func (w Workspace) agentItem(folder string) Item {
	_, agent, ok := w.agentOf(folder)
	m, err := MeasureTree(folder)
	if !ok || err != nil {
		return Item{}
	}
	it := Item{ID: "agent:" + strings.ToLower(folder), Section: Agents, Group: agent, Name: filepath.Base(folder), Path: folder, Size: m.Size, LastUsed: m.Newest,
		Verdict: Review, place: Agents, Pieces: []Piece{{Path: folder, Size: m.Size, Modified: m.Newest}}}
	c, err := openCopy(folder)
	if err == nil {
		it.git = c.common
		if p := filepath.Dir(c.common); strings.EqualFold(filepath.Base(c.common), ".git") && !strings.EqualFold(filepath.Base(p), it.Name) {
			it.Name = filepath.Base(p) + ": " + it.Name
		}
	}
	note := ""
	if err == nil {
		note, err = c.inspect()
	}
	if err == nil && (m.Partial || time.Since(m.Newest) < day) {
		err = errWorking
	}
	if err != nil {
		it.Note, it.Open = err.Error(), true
		return it
	}
	it.found = note
	switch {
	case note != "":
		it.Note = note
	case time.Since(m.Newest) < restAfter:
		it.Note = recent
	default:
		it.Note, it.Verdict, it.Ticked = "Hamma işi asosiy loyihada saqlangan", Safe, true
	}
	return it
}

// confirmAgent asks everything again: an agent may have worked there since the list was made.
func confirmAgent(it Item, p Piece) error {
	m, err := MeasureTree(p.Path)
	if err != nil {
		return ErrMissing
	}
	if m.Partial || !m.Newest.Equal(p.Modified) || m.Size != p.Size || time.Since(m.Newest) < day {
		return ErrChanged
	}
	c, err := openCopy(p.Path)
	if err != nil {
		return err
	}
	note, err := c.inspect()
	if err != nil {
		return err
	}
	if note != it.found || !Same(c.common, it.git) {
		return ErrChanged
	}
	return nil
}

// forget takes the record of an erased copy out of the project, or its branch could not be opened there.
// While old commits are known to that record alone it stays, and git clears it away by itself in some months.
func forget(common, folder string) {
	if common == "" || Exists(folder) {
		return
	}
	list, _ := List(filepath.Join(common, "worktrees"))
	for _, e := range list {
		record := filepath.Join(common, "worktrees", e.Name)
		back := readLine(filepath.Join(record, "gitdir"))
		if back == "" || !Same(filepath.Dir(from(record, back)), folder) || locked(record) {
			continue
		}
		log, err := os.ReadFile(long(filepath.Join(record, "logs", "HEAD")))
		if err != nil && !os.IsNotExist(err) {
			return
		}
		seen := map[string]bool{}
		for _, l := range strings.Split(string(log), "\n") {
			if f := strings.Fields(l); len(f) > 1 {
				for _, id := range f[:2] {
					if strings.Trim(id, "0") != "" {
						seen[id] = true
					}
				}
			}
		}
		if len(seen) > 0 {
			ids := make([]string, 0, len(seen))
			for id := range seen {
				ids = append(ids, id)
			}
			alone, err := git(common, strings.Join(ids, "\n")+"\n--not\n--branches\n--remotes\n--tags\n", "rev-list", "--ignore-missing", "--max-count=1", "--stdin")
			if err != nil || strings.TrimSpace(alone) != "" {
				return
			}
		}
		// Twice: once for the missing folder, once for a lock whose owner is gone.
		_, _ = git(common, "", "worktree", "remove", "--force", "--force", folder)
		return
	}
}
