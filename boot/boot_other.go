//go:build !windows

package boot

import (
	"encoding/json"
	"os"
	"unicode/utf16"
)

func wide(u []uint16) string { return string(utf16.Decode(u)) }

// Only for tests away from Windows: a pretend list in a file.

func List(map[string]int64, func(string) bool) []Starter {
	out := []Starter{}
	data, _ := os.ReadFile(os.Getenv("CHINNI_BOOT"))
	_ = json.Unmarshal(data, &out)
	return arrange(out)
}

func Set(id string, on bool, _ func(string) error) error {
	list := List(nil, nil)
	for i := range list {
		if list[i].ID == id {
			list[i].On = on
			data, _ := json.Marshal(list)
			return os.WriteFile(os.Getenv("CHINNI_BOOT"), data, 0o600)
		}
	}
	return ErrGone
}
