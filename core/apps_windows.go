package core

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

// installed reads the same list Windows shows in its settings, without the apps from the Store. false when it could not be read whole.
func installed() ([]App, bool) {
	var out []App
	seen := map[string]bool{}
	for _, r := range []struct {
		name string
		root registry.Key
		view uint32
	}{{"pc", registry.LOCAL_MACHINE, registry.WOW64_64KEY}, {"pc32", registry.LOCAL_MACHINE, registry.WOW64_32KEY}, {"men", registry.CURRENT_USER, 0}} {
		k, err := registry.OpenKey(r.root, uninstallKey, registry.READ|r.view)
		if err == registry.ErrNotExist {
			continue
		}
		if err != nil {
			return nil, false
		}
		names, err := k.ReadSubKeyNames(-1)
		k.Close()
		if err != nil {
			return nil, false
		}
		for _, n := range names {
			k, err := registry.OpenKey(r.root, uninstallKey+`\`+n, registry.QUERY_VALUE|r.view)
			if err == registry.ErrNotExist {
				continue
			}
			if err != nil {
				return nil, false
			}
			a, ok := readApp(k)
			k.Close()
			a.ID = r.name + ":" + n
			// Some stand in both views of the registry.
			same := strings.ToLower(a.Name + "\n" + a.Version + "\n" + a.Command)
			if ok && !seen[same] {
				seen[same] = true
				out = append(out, a)
			}
		}
	}
	return out, true
}

func readApp(k registry.Key) (App, bool) {
	text := func(name string) string {
		v, kind, err := k.GetStringValue(name)
		if err != nil {
			return ""
		}
		if kind == registry.EXPAND_SZ {
			if e, err := registry.ExpandString(v); err == nil {
				v = e
			}
		}
		return strings.TrimSpace(v)
	}
	number := func(name string) uint64 { v, _, _ := k.GetIntegerValue(name); return v }
	a := App{Name: text("DisplayName"), Publisher: text("Publisher"), Version: text("DisplayVersion"), Since: text("InstallDate"), Command: text("UninstallString"),
		Icon: text("DisplayIcon"), Folder: strings.Trim(text("InstallLocation"), `"`), MSI: number("WindowsInstaller") == 1, Size: int64(number("EstimatedSize")) << 10}
	if a.Folder != "" {
		a.Folder = longName(filepath.Clean(a.Folder))
	} else if file, _, ok := a.Uninstaller(); ok && !a.MSI && filepath.IsAbs(file) {
		a.Folder = longName(filepath.Dir(file))
	}
	kind := strings.ToLower(text("ReleaseType"))
	hidden := number("SystemComponent") == 1 || number("NoRemove") == 1 || text("ParentKeyName") != "" || strings.Contains(kind, "update") || strings.Contains(kind, "hotfix")
	return a, a.Name != "" && !hidden && (a.Command != "" || a.MSI)
}
