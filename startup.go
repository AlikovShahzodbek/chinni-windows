package main

import (
	"os"
	"path/filepath"
	"strings"

	"chinni/boot"
	"chinni/slow"
)

// starters lists what starts with Windows, with the memory each takes now.
func (s *server) starters() []boot.Starter {
	memory := map[string]int64{}
	if r, err := slow.Look(s.w.Drive); err == nil {
		for _, t := range r.Tasks {
			memory[strings.ToLower(t.Name)] += t.Memory
		}
	}
	return boot.List(memory, hiddenStarter)
}

// hiddenStarter: this app's own entries have their switches in the settings, and a trial keeps away from the real programs of the PC.
func hiddenStarter(name string) bool {
	if os.Getenv("CHINNI_SANDBOX") != "" {
		return !strings.HasPrefix(name, "ChinniSinov")
	}
	return name == "Chinni" || name == "Chinni panel"
}

// setStarter gives the reason in words when it could not be done.
func setStarter(id string, on bool) string {
	_, name, _ := strings.Cut(id, ":")
	if hiddenStarter(filepath.Base(strings.ReplaceAll(name, `\`, "/"))) {
		return boot.ErrGone.Error()
	}
	if err := boot.Set(id, on, elevatedReg); err != nil {
		return err.Error()
	}
	return ""
}
