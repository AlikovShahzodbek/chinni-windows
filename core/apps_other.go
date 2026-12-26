//go:build !windows

package core

import (
	"encoding/json"
	"os"
)

// installed reads a pretend list. Only for tests away from Windows.
func installed() ([]App, bool) {
	var list []struct {
		ID, Name, Publisher, Folder, Command string
		Size                                 int64
	}
	data, err := os.ReadFile(os.Getenv("CHINNI_APPS"))
	if err != nil {
		return nil, true
	}
	if json.Unmarshal(data, &list) != nil {
		return nil, false
	}
	var out []App
	for _, a := range list {
		out = append(out, App{ID: a.ID, Name: a.Name, Publisher: a.Publisher, Folder: a.Folder, Command: a.Command, Size: a.Size})
	}
	return out, true
}
