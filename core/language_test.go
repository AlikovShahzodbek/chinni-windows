package core

import (
	"slices"
	"testing"
	"time"

	"chinni/til"
)

// The examples under the search field are translated, so each of them must be understood in every language as it is in Uzbek.
func TestExamplesInEveryLanguage(t *testing.T) {
	defer til.Set(til.Short)
	now := time.Now()
	for _, key := range []string{"1 GB dan katta eski videolar", "yuklanmalardagi eski arxivlar", "eng katta 10 ta fayl", "bir yildan beri oçilmagan hujjatlar", "oxirgi haftadagi skrinşotlar"} {
		want := Hear(key, now)
		for _, lang := range []string{til.Uzbek, til.Russian, til.English} {
			til.Set(lang)
			text := til.Say(key)
			if got := Hear(text, now); !slices.Equal(got.Heard, want.Heard) || got.limit != want.limit || len(got.names) > 0 {
				t.Errorf("%q: %v, not %v; names %q", text, got.Heard, want.Heard, got.names)
			}
		}
	}
}
