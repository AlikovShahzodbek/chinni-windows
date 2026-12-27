package core

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Workspace is everything that points at the PC being cleaned. Tests put a scratch folder in its place.
type Workspace struct {
	Home, Local, Roaming, Temp string
	// Drive is the root of the disk being cleaned, C:\ as a rule.
	Drive string
	// Others are the other built-in disks. Only copies of files are looked for there.
	Others  []string
	Running func() map[string]bool
	// Installed lists the programs; false when Windows does not tell.
	Installed func() ([]App, bool)
	// Distros lists the Linux systems of WSL.
	Distros func() []distro
}

// Live is this PC and this person.
func Live() (Workspace, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Workspace{}, err
	}
	env := func(name, otherwise string) string {
		if v := os.Getenv(name); v != "" && filepath.IsAbs(v) {
			return longName(v)
		}
		return otherwise
	}
	home = longName(home)
	w := Workspace{Home: home, Local: env("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")),
		Roaming: env("APPDATA", filepath.Join(home, "AppData", "Roaming")), Running: Running, Installed: installed, Distros: registered}
	w.Drive = filepath.VolumeName(w.Local) + string(filepath.Separator)
	w.Others = otherDisks(w.Drive)
	w.Temp = env("TEMP", filepath.Join(w.Local, "Temp"))
	// Somebody may have pointed it at a folder with other things in it.
	if !Same(w.Temp, filepath.Join(w.Local, "Temp")) {
		w.Temp = filepath.Join(w.Local, "Temp")
	}
	return w, nil
}

// Sandbox is a pretend PC.
func Sandbox(root string) Workspace {
	home := filepath.Join(root, "Users", "sinov")
	local := filepath.Join(home, "AppData", "Local")
	w := Workspace{Home: home, Local: local, Roaming: filepath.Join(home, "AppData", "Roaming"), Temp: filepath.Join(local, "Temp"),
		Drive: root, Running: Running, Installed: pretended, Distros: pretendedDistros}
	// A second pretend disk beside the first.
	if d := filepath.Clean(root) + "-D"; Exists(d) {
		w.Others = []string{d}
	}
	return w
}

// pretended keeps a trial away from the real programs of the PC.
func pretended() ([]App, bool) {
	list, ok := installed()
	var out []App
	for _, a := range list {
		if strings.Contains(a.ID, ":ChinniSinov") {
			out = append(out, a)
		}
	}
	return out, ok
}

func pretendedDistros() []distro {
	var out []distro
	for _, d := range registered() {
		if strings.HasPrefix(d.name, "ChinniSinov") {
			out = append(out, d)
		}
	}
	return out
}

// Own is where this app keeps its things.
func (w Workspace) Own() string { return filepath.Join(w.Local, "Chinni") }

// Basket is where cleaned things wait. It is on the same disk, so moving is a mere renaming.
func (w Workspace) Basket() string { return filepath.Join(w.Own(), "Savat") }

// foreignBasket is the basket on another disk: moving there and back is a mere renaming too.
const foreignBasket = "Chinni Savati"

// baskets lists the basket of every disk.
func (w Workspace) baskets() []string {
	out := []string{w.Basket()}
	for _, d := range w.Others {
		out = append(out, filepath.Join(d, foreignBasket))
	}
	return out
}

// basketFor is the basket on the same disk as the path.
func (w Workspace) basketFor(path string) string {
	for _, d := range w.Others {
		if Inside(path, d) {
			return filepath.Join(d, foreignBasket)
		}
	}
	return w.Basket()
}

func (w Workspace) base(letter string) string {
	switch letter {
	case "L":
		return w.Local
	case "R":
		return w.Roaming
	case "H":
		return w.Home
	case "T":
		return w.Temp
	}
	return ""
}

type Verdict string

const (
	// Safe can be made or fetched again. Ticked beforehand.
	Safe Verdict = "safe"
	// Review: the person has to look first. Never ticked beforehand.
	Review Verdict = "review"
)

const (
	Junk  = "junk"
	Large = "large"
	Dev   = "dev"
	// left marks what an uninstalled program left.
	left = "left"
)

// Place is a row of the table below: the only spots, apart from large files, from which anything is ever offered.
type Place struct {
	ID, Section, Group, Name, Note string
	Verdict                        Verdict
	// Each: every match is a row of its own. Otherwise all matches make one row.
	Each bool
	// Owners must not be open.
	Owners []string
	// Lock is a file that is there only while the program is open. Used where the name of the program tells too little:
	// this app's own window is Edge as well, with a profile of its own.
	Lock string
	// Patterns begin with a letter for the base: L AppData\Local, R AppData\Roaming, H home, T Temp.
	Patterns []string
	// Days nothing inside may have changed.
	Days int
	// Except: names that belong to another row.
	Except []string
}

const (
	gTemp     = "Vaqtinça fayllar"
	gBrowsers = "Brauzerlar"
	gApps     = "Ilovalar"
	gReports  = "Xato hisobotlari va yangilanişlar"
	gPackages = "Paketlar keşi"
	gEditors  = "Kod muharrirlari"
	gAndroid  = "Android"
	gUnity    = "Unity"
	gAI       = "AI vositalari"
	gOther    = "Boşqa keş"
)

func join(prefix string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}

// Folders that Chromium keeps for speed only. Sign-ins, history, bookmarks and site data lie in others.
var chromiumProfile = []string{"Cache", "Code Cache", "GPUCache", "DawnGraphiteCache", "DawnWebGPUCache"}
var chromiumShared = []string{"ShaderCache", "GrShaderCache", "GraphiteDawnCache", "component_crx_cache"}

func browser(id, name, owner, folder string) Place {
	var p []string
	for _, profile := range []string{"Default", "Profile *", "Guest Profile"} {
		p = append(p, join(folder+"/"+profile+"/", chromiumProfile)...)
	}
	var owners []string
	if owner != "" {
		owners = []string{owner}
	}
	return Place{ID: id, Section: Junk, Group: gBrowsers, Name: name, Note: "Saytlarning vaqtinça nusxasi. Parol, tarix va xatçöplarga tegilmaydi",
		Verdict: Safe, Owners: owners, Lock: folder + "/lockfile", Patterns: append(p, join(folder+"/", chromiumShared)...)}
}

func electron(id, section, group, name, owner, folder string) Place {
	names := append(append([]string{}, chromiumProfile...), "CachedData", "CachedExtensionVSIXs", "CachedProfilesData", "logs")
	names = append(names, chromiumShared...)
	return Place{ID: id, Section: section, Group: group, Name: name, Note: name + " özi qayta yaratadi", Verdict: Safe,
		Owners: []string{owner}, Patterns: join("R:"+folder+"/", names)}
}

func cache(id, name string, patterns ...string) Place {
	return Place{ID: id, Section: Dev, Group: gPackages, Name: name, Note: "Kerak bölsa, özi qayta yuklaydi", Verdict: Safe, Patterns: patterns}
}

func (p Place) look(note string) Place { p.Verdict, p.Note = Review, note; return p }
func (p Place) in(group, note string) Place {
	p.Group, p.Note = group, note
	return p
}
func (p Place) by(owners ...string) Place { p.Owners = owners; return p }
func (p Place) each() Place               { p.Each = true; return p }

const testBrowsers = "Sinov brauzerlari, keyin qölda qayta yuklanadi"
const bigModel = "Yuklab olingan model, qayta yuklaş uzoq çöziladi"

var jetbrains = []string{"idea64.exe", "pycharm64.exe", "webstorm64.exe", "phpstorm64.exe", "rider64.exe", "goland64.exe", "clion64.exe", "datagrip64.exe", "rubymine64.exe", "rustrover64.exe"}

// Places is the whole list. The guard checks every path against the same patterns again before it is moved.
var Places = []Place{
	{ID: "temp", Section: Junk, Group: gTemp, Name: "Vaqtinça papka (Temp)", Note: "3 kundan beri tegilmaganlari. Band fayllar joyida qoladi", Verdict: Safe, Patterns: []string{"T:*"}, Days: 3},

	browser("chrome", "Google Chrome", "chrome.exe", "L:Google/Chrome/User Data"),
	browser("edge", "Microsoft Edge", "", "L:Microsoft/Edge/User Data"),
	browser("brave", "Brave", "brave.exe", "L:BraveSoftware/Brave-Browser/User Data"),
	browser("yandex", "Yandex Browser", "browser.exe", "L:Yandex/YandexBrowser/User Data"),
	browser("vivaldi", "Vivaldi", "vivaldi.exe", "L:Vivaldi/User Data"),
	{ID: "opera", Section: Junk, Group: gBrowsers, Name: "Opera", Note: "Saytlarning vaqtinça nusxasi", Verdict: Safe, Owners: []string{"opera.exe"},
		Patterns: append(join("L:Opera Software/*/", chromiumProfile), join("L:Opera Software/*/Default/", chromiumProfile)...)},
	{ID: "firefox", Section: Junk, Group: gBrowsers, Name: "Firefox", Note: "Saytlarning vaqtinça nusxasi. Parol, tarix va xatçöplarga tegilmaydi", Verdict: Safe, Owners: []string{"firefox.exe"},
		Patterns: []string{"L:Mozilla/Firefox/Profiles/*/cache2", "L:Mozilla/Firefox/Profiles/*/startupCache"}},

	{ID: "telegram", Section: Junk, Group: gApps, Name: "Telegram", Note: "Rasm va videolar keşi. Çatda körganingizda qayta yuklanadi", Verdict: Review, Owners: []string{"telegram.exe"},
		Patterns: []string{"R:Telegram Desktop/tdata/user_data*/cache", "R:Telegram Desktop/tdata/user_data*/media_cache"}},
	electron("discord", Junk, gApps, "Discord", "discord.exe", "discord"),
	electron("slack", Junk, gApps, "Slack", "slack.exe", "Slack"),
	electron("teams", Junk, gApps, "Teams (eski)", "teams.exe", "Microsoft/Teams"),
	electron("figma", Junk, gApps, "Figma", "figma.exe", "Figma/DesktopProfile/*"),
	electron("notion", Junk, gApps, "Notion", "notion.exe", "Notion"),
	electron("postman", Junk, gApps, "Postman", "postman.exe", "Postman/Partitions/*"),
	{ID: "store", Section: Junk, Group: gApps, Name: "Microsoft Store ilovalari", Note: "Ilovalarning vaqtinça fayllari, 3 kundan beri tegilmagan", Verdict: Safe, Days: 3,
		Patterns: []string{"L:Packages/*/TempState/*", "L:Packages/*/AC/Temp/*"}},
	{ID: "shaders", Section: Junk, Group: gApps, Name: "Videokarta keşi", Note: "Öyin va dasturlar qayta yiğadi, birinçi oçilişi sekinroq böladi", Verdict: Safe,
		Patterns: []string{"L:NVIDIA/DXCache/*", "L:NVIDIA/GLCache/*", "L:D3DSCache/*", "L:AMD/DxCache/*", "L:AMD/DxcCache/*"}},

	{ID: "dumps", Section: Junk, Group: gReports, Name: "Yiqilgan dasturlar yozuvi", Note: "Dastur yiqilganda Windows saqlab qöygan", Verdict: Safe,
		Patterns: []string{"L:CrashDumps/*", "L:Microsoft/Windows/WER/ReportArchive/*", "L:Microsoft/Windows/WER/ReportQueue/*"}},
	{ID: "updaters", Section: Junk, Group: gReports, Name: "Örnatib bölingan yangilanişlar", Note: "Yuklab olingan örnatuvçilar, 7 kundan beri tegilmagan", Verdict: Safe, Days: 7,
		Patterns: []string{"L:*-updater/pending", "L:SquirrelTemp"}},

	cache("npm", "npm", "L:npm-cache/_cacache"),
	cache("npx", "npx vositalari", "L:npm-cache/_npx").look("Hozir işlayotgan vosita şu yerdan oçilgan bölişi mumkin").by("node.exe"),
	cache("yarn", "Yarn", "L:Yarn/Cache"),
	cache("pnpm", "pnpm", "L:pnpm-cache"),
	cache("pnpm-store", "pnpm ombori", "L:pnpm/store").look("Loyihalar bilan umumiy, kamroq joy böşaşi mumkin").by("node.exe"),
	cache("bun", "Bun", "H:.bun/install/cache").by("bun.exe"),
	cache("pip", "pip", "L:pip/Cache").by("pip.exe"),
	cache("uv", "uv", "L:uv/cache").look("uvx vositalari şu yerdan oçilgan bölişi mumkin").by("uv.exe", "uvx.exe"),
	cache("composer", "Composer", "L:Composer/files", "L:Composer/repo", "L:Composer/vcs"),
	cache("go", "Go yiğiş keşi", "L:go-build").by("go.exe"),
	cache("cargo", "Cargo", "H:.cargo/registry", "H:.cargo/git").by("cargo.exe"),
	cache("gradle", "Gradle", "H:.gradle/caches").by("studio64.exe"),
	cache("gradle-dists", "Gradle versiyalari", "H:.gradle/wrapper/dists").by("studio64.exe"),
	cache("maven", "Maven", "H:.m2/repository").look("Özingiz örnatgan kutubxonalar ham bölişi mumkin"),
	cache("pub", "Dart va Flutter", "L:Pub/Cache/hosted").look("Loyihalarda qaytadan pub get kerak böladi"),
	cache("nuget", "NuGet", "H:.nuget/packages", "L:NuGet/v3-cache").by("devenv.exe", "msbuild.exe", "dotnet.exe"),
	cache("node-gyp", "node-gyp", "L:node-gyp/Cache"),
	cache("typescript", "TypeScript", "L:Microsoft/TypeScript"),
	cache("electron", "Electron", "L:electron/Cache", "L:electron-builder/Cache"),
	cache("playwright", "Playwright", "L:ms-playwright").look(testBrowsers),
	cache("cypress", "Cypress", "L:Cypress/Cache").look(testBrowsers),
	cache("puppeteer", "Puppeteer", "H:.cache/puppeteer").look(testBrowsers),

	electron("vscode", Dev, gEditors, "VS Code", "code.exe", "Code"),
	electron("cursor", Dev, gEditors, "Cursor", "cursor.exe", "Cursor"),
	electron("windsurf", Dev, gEditors, "Windsurf", "windsurf.exe", "Windsurf"),
	electron("antigravity", Dev, gEditors, "Antigravity", "antigravity.exe", "Antigravity"),
	cache("cpptools", "VS Code C++ keşi", "L:Microsoft/vscode-cpptools/ipch").in(gEditors, "VS Code qayta yaratadi").by("code.exe"),
	cache("vs", "Visual Studio keşi", "L:Microsoft/VisualStudio/*/ComponentModelCache").in(gEditors, "Visual Studio qayta yaratadi").by("devenv.exe"),
	cache("jetbrains", "JetBrains", join("L:JetBrains/*/", []string{"caches", "index", "log", "tmp"})...).in(gEditors, "Loyiha oçilganda qayta yaratiladi").by(jetbrains...),

	cache("studio", "Android Studio", join("L:Google/AndroidStudio*/", []string{"caches", "index", "log", "tmp"})...).in(gAndroid, "Loyiha oçilganda qayta yaratiladi").by("studio64.exe"),
	cache("android", "Android SDK keşi", "H:.android/cache").in(gAndroid, "Kerak bölsa, özi qayta yuklaydi").by("studio64.exe"),
	cache("avd", "Emulyator", "H:.android/avd/*.avd").in(gAndroid, "").look("Içida ilovalari va maʼlumotlari bor").by("studio64.exe", "emulator.exe", "qemu-system-x86_64.exe").each(),
	cache("images", "Tizim fayli", "L:Android/Sdk/system-images/*").in(gAndroid, "").look("Emulyatorlar şu tizim bilan işlaydi, qayta yuklanadi").by("studio64.exe", "emulator.exe", "qemu-system-x86_64.exe").each(),

	cache("unity", "Unity paketlari", "L:Unity/cache/npm", "L:Unity/cache/packages", "L:Unity/cache/upm").in(gUnity, "Loyiha oçilganda qayta yuklanadi").by("unity.exe"),
	cache("unity-store", "Asset Store fayllari", "R:Unity/Asset Store-5.x").in(gUnity, "").look("Yuklab olingan assetlar, akkauntingizdan qayta yuklanadi").by("unity.exe"),

	cache("claude", "Claude Code", join("H:.claude/", []string{"debug", "logs", "statsig"})...).in(gAI, "Iş yozuvlari. Suhbat va sozlamalarga tegilmaydi").by("claude.exe"),
	electron("claude-app", Dev, gAI, "Claude", "claude.exe", "Claude"),
	cache("gravity-video", "Antigravity ekran yozuvlari", "H:.gemini/antigravity/browser_recordings").in(gAI, "").look("Agent brauzerda işlagan paytdagi videolar").by("antigravity.exe"),
	cache("ollama", "Ollama modellari", "H:.ollama/models").in(gAI, "").look("Hamma modellar birga ketadi. "+bigModel).by("ollama.exe", "ollama app.exe"),
	cache("lmstudio", "LM Studio", "H:.lmstudio/models/*/*").in(gAI, "").look(bigModel).by("lm studio.exe").each(),
	cache("huggingface", "Hugging Face", "H:.cache/huggingface/hub/models--*", "H:.cache/huggingface/hub/datasets--*").in(gAI, "").look(bigModel).each(),
	cache("torch", "PyTorch modellari", "H:.cache/torch").in(gAI, "").look(bigModel),
	cache("whisper", "Whisper modellari", "H:.cache/whisper").in(gAI, "").look(bigModel),
	func() Place {
		p := cache("dotcache", "", "H:.cache/*").in(gOther, "").look("Nima ekanini bilsangiz, tanlang").each()
		p.Except = []string{"huggingface", "torch", "whisper", "puppeteer"}
		return p
	}(),
}

func placeByID(id string) (Place, bool) {
	for _, p := range Places {
		if p.ID == id {
			return p, true
		}
	}
	return Place{}, false
}

// fits compares name by name; "*" never crosses a folder.
func fits(names []string, pattern string) bool {
	want := strings.Split(pattern, "/")
	if len(names) != len(want) {
		return false
	}
	for i := range want {
		if ok, err := path.Match(strings.ToLower(want[i]), strings.ToLower(names[i])); err != nil || !ok {
			return false
		}
	}
	return true
}

// allows is true when the path is a match of one of the patterns itself, nothing above and nothing deeper.
func (p Place) allows(w Workspace, target string) (base string, ok bool) {
	for _, e := range p.Except {
		if strings.EqualFold(filepath.Base(target), e) {
			return "", false
		}
	}
	for _, pat := range p.Patterns {
		b := w.base(pat[:1])
		if names, in := below(target, b); in && fits(names, pat[2:]) {
			return b, true
		}
	}
	return "", false
}

// find lists what is there now, without walking through links.
func (p Place) find(w Workspace) []string {
	var out []string
	for _, pat := range p.Patterns {
		out = append(out, expand(w.base(pat[:1]), strings.Split(pat[2:], "/"))...)
	}
	kept := out[:0]
	for _, f := range out {
		if _, ok := p.allows(w, f); ok {
			kept = append(kept, f)
		}
	}
	return kept
}

func expand(folder string, names []string) []string {
	if len(names) == 0 {
		return []string{folder}
	}
	var found []Entry
	if strings.Contains(names[0], "*") {
		found, _ = List(folder)
	} else if e, err := Stat(filepath.Join(folder, names[0])); err == nil {
		found = []Entry{e}
	}
	var out []string
	for _, e := range found {
		if ok, _ := path.Match(strings.ToLower(names[0]), strings.ToLower(e.Name)); !ok || e.Link || e.Cloud || (len(names) > 1 && !e.Dir) {
			continue
		}
		out = append(out, expand(filepath.Join(folder, e.Name), names[1:])...)
	}
	return out
}

// isOpen tells whether the program these files belong to is running. The second value is false when it cannot be known.
func (p Place) isOpen(w Workspace, running map[string]bool) (open, known bool) {
	if p.Lock != "" && Exists(filepath.Join(w.base(p.Lock[:1]), filepath.FromSlash(p.Lock[2:]))) {
		return true, true
	}
	if len(p.Owners) > 0 && running == nil {
		return false, false
	}
	for _, o := range p.Owners {
		if running[o] {
			return true, true
		}
	}
	return false, true
}
