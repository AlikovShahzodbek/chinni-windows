// Package til puts the words of the app into the language the person has chosen. In the code every sentence stands once, in Uzbek
// with ş, ç, ö and ğ; that spelling is the key to all others, and data on the disk is kept in it.
package til

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
)

const (
	Uzbek   = "uz"
	Short   = "uz-yangi" // ş, ç, ö, ğ
	Russian = "ru"
	English = "en"
)

//go:embed sozlar.json
var file []byte

// Words: {0} stands for what is put in, {0|файл|файла|файлов} for the form that goes with that number.
// Program are the words the program itself sends to the window, where they stand among names of files.
// Phrases are the parts of a search sentence; they are kept apart, for they would fit too much.
var book struct {
	Words   map[string][2]string `json:"words"`
	Program map[string][2]string `json:"program"`
	Phrases map[string][2]string `json:"phrases"`
}

func init() {
	if err := json.Unmarshal(file, &book); err != nil {
		panic(err)
	}
}

var chosen atomic.Value

// Set chooses the language. An unknown one is ordinary Uzbek.
func Set(lang string) {
	switch lang {
	case Short, Russian, English:
	default:
		lang = Uzbek
	}
	chosen.Store(lang)
}

// Now is the language in use. Until one is set, everything stays as it is written in the code.
func Now() string {
	if s, ok := chosen.Load().(string); ok {
		return s
	}
	return Short
}

var plain = strings.NewReplacer("ş", "sh", "ç", "ch", "ö", "oʻ", "ğ", "gʻ", "Ş", "Sh", "Ç", "Ch", "Ö", "Oʻ", "Ğ", "Gʻ")

// Plain is the ordinary spelling.
func Plain(s string) string { return plain.Replace(s) }

var gap = regexp.MustCompile(`\{(\d)(?:\|([^}]*))?\}`)

// Say gives a sentence in the chosen language with the values put in. Spaces around it stay.
func Say(key string, values ...any) string {
	bare := strings.TrimSpace(key)
	lead, tail, _ := strings.Cut(key, bare)
	text, w := bare, book.Program[bare]
	if own, ok := book.Words[bare]; ok {
		w = own
	}
	switch Now() {
	case Uzbek:
		text = Plain(bare)
	case Russian:
		text = w[0]
	case English:
		text = w[1]
	}
	if text == "" {
		text = Plain(bare)
	}
	return lead + gap.ReplaceAllStringFunc(text, func(g string) string {
		m := gap.FindStringSubmatch(g)
		i, _ := strconv.Atoi(m[1])
		if i >= len(values) {
			return ""
		}
		v := fmt.Sprint(values[i])
		if m[2] == "" {
			return v
		}
		return form(v, strings.Split(m[2], "|"))
	}) + tail
}

func form(value string, forms []string) string {
	n, _ := strconv.Atoi(value)
	i := 0
	if len(forms) == 3 {
		switch {
		case n%10 == 1 && n%100 != 11:
		case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
			i = 1
		default:
			i = 2
		}
	} else if n != 1 {
		i = len(forms) - 1
	}
	return forms[i]
}

// Amount puts "1,2 GB" the way it is written in the language.
func Amount(s string) string {
	switch Now() {
	case Russian:
		return strings.NewReplacer("GB", "ГБ", "MB", "МБ", "KB", "КБ").Replace(s)
	case English:
		return strings.Replace(s, ",", ".", 1)
	}
	return s
}

// ForPage is what the window needs: the language and its words. Without a translation of its own a word is only named.
func ForPage() []byte {
	type words = map[string]string
	lang := Now()
	pick := func(from map[string][2]string) words {
		out := words{}
		for k, v := range from {
			switch lang {
			case Russian:
				out[k] = v[0]
			case English:
				out[k] = v[1]
			default:
				out[k] = ""
			}
		}
		return out
	}
	// Marshal writes < and > so that nothing in it can end the script.
	data, _ := json.Marshal(map[string]any{"lang": lang, "words": pick(book.Words), "program": pick(book.Program), "phrases": pick(book.Phrases)})
	return data
}
