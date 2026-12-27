package til

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// skip gives the end of a template that starts at i, whatever stands nested in it, and its key: every value is a gap.
func skip(s string, i int) (int, string) {
	var key strings.Builder
	n := 0
	for i++; s[i] != '`'; {
		switch {
		case strings.HasPrefix(s[i:], "${"):
			depth := 1
			for i += 2; depth > 0; {
				switch s[i] {
				case '`':
					i, _ = skip(s, i)
					continue
				case '"':
					i += strings.IndexByte(s[i+1:], '"') + 1
				case '{':
					depth++
				case '}':
					depth--
				}
				i++
			}
			key.WriteString("{" + strconv.Itoa(n) + "}")
			n++
		case s[i] == '\\':
			key.WriteByte(s[i+1])
			i += 2
		default:
			key.WriteByte(s[i])
			i++
		}
	}
	return i + 1, strings.TrimSpace(key.String())
}

func TestThePageHasItsWords(t *testing.T) {
	data, err := os.ReadFile("../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page, used := string(data), map[string]bool{}
	for _, at := range regexp.MustCompile("\\bT`").FindAllStringIndex(page, -1) {
		_, key := skip(page, at[1]-1)
		used[key] = true
		if _, ok := book.Words[key]; !ok {
			t.Errorf("no translation: %q", key)
		}
	}
	for key := range book.Words {
		if !used[key] {
			t.Errorf("no longer used: %q", key)
		}
	}
	// Outside the script there are no words but the name.
	body := page[strings.Index(page, "<body>"):strings.Index(page, "<script>")]
	for _, m := range regexp.MustCompile(`>([^<>]*\pL[^<>]*)<`).FindAllStringSubmatch(body, -1) {
		t.Errorf("words outside the script: %q", m[1])
	}
	if len(used) < 300 {
		t.Errorf("only %d sentences found in the page", len(used))
	}
}

func TestTheProgramHasItsWords(t *testing.T) {
	var keys []string
	for _, b := range []map[string][2]string{book.Program, book.Phrases} {
		for k := range b {
			keys = append(keys, k)
		}
	}
	letters := regexp.MustCompile(`[şçöğŞÇÖĞʼ]`)
	// Names of files, and an error nobody is shown.
	left := []string{".chinni-eritiş-", "eritiş.txt", "rasm öqilmadi"}
	for _, dir := range []string{"..", "../core", "../slow", "../boot"} {
		files, _ := filepath.Glob(dir + "/*.go")
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, "_other.go") {
				continue
			}
			tree, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(tree, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if s, ok := call.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Say" {
						if l, ok := call.Args[0].(*ast.BasicLit); ok {
							key, _ := strconv.Unquote(l.Value)
							if _, ok := book.Program[strings.TrimSpace(key)]; !ok {
								t.Errorf("%s: no translation: %q", f, key)
							}
						}
					}
				}
				l, ok := n.(*ast.BasicLit)
				if !ok || l.Kind != token.STRING {
					return true
				}
				s, _ := strconv.Unquote(l.Value)
				if s = strings.TrimSpace(s); len(s) < 4 || strings.Contains(s, `\p{`) || !letters.MatchString(s) || slices.Contains(left, s) {
					return true
				}
				// A piece of a sentence that is put together is a piece of its key.
				if !slices.ContainsFunc(keys, func(k string) bool { return strings.Contains(k, s) }) {
					t.Errorf("%s: no translation: %q", f, s)
				}
				return true
			})
		}
	}
}

func TestEverySentenceIsWhole(t *testing.T) {
	plainGap := regexp.MustCompile(`\{\d\}`)
	for _, b := range []map[string][2]string{book.Words, book.Program, book.Phrases} {
		for key, both := range b {
			for i, text := range both {
				if text == "" {
					t.Errorf("%q: empty", key)
				}
				for _, g := range plainGap.FindAllString(key, -1) {
					if !strings.Contains(text, g) {
						t.Errorf("%q: %s is lost in %q", key, g, text)
					}
				}
				for _, m := range gap.FindAllStringSubmatch(text, -1) {
					if !strings.Contains(key, "{"+m[1]+"}") {
						t.Errorf("%q: %q has a gap of its own", key, text)
					}
					if forms := strings.Count(m[2], "|") + 1; m[2] != "" && forms != 3-i {
						t.Errorf("%q: %d forms in %q", key, forms, text)
					}
				}
				if strings.ContainsAny(text, "şçöğŞÇÖĞ") || strings.Count(text, "{") != strings.Count(text, "}") {
					t.Errorf("%q: %q", key, text)
				}
			}
		}
	}
}

func TestSay(t *testing.T) {
	defer chosen.Store(Short)
	const key = " Kompyuter {0} kundan beri öçirilmagan, qayta yoqiş ham yordam beradi."
	for _, c := range []struct {
		lang string
		days int
		want string
	}{
		{Short, 3, " Kompyuter 3 kundan beri öçirilmagan, qayta yoqiş ham yordam beradi."},
		{Uzbek, 3, " Kompyuter 3 kundan beri oʻchirilmagan, qayta yoqish ham yordam beradi."},
		{Russian, 21, " Компьютер не выключали 21 день, перезагрузка тоже поможет."},
		{Russian, 3, " Компьютер не выключали 3 дня, перезагрузка тоже поможет."},
		{Russian, 12, " Компьютер не выключали 12 дней, перезагрузка тоже поможет."},
		{English, 1, " The computer has been on for 1 day, a restart will help too."},
		{English, 11, " The computer has been on for 11 days, a restart will help too."},
		{"", 3, " Kompyuter 3 kundan beri oʻchirilmagan, qayta yoqish ham yordam beradi."},
	} {
		Set(c.lang)
		if got := Say(key, c.days); got != c.want {
			t.Errorf("%q: %q", c.lang, got)
		}
	}
	Set(Russian)
	if got := Amount("1,5 GB"); got != "1,5 ГБ" {
		t.Error(got)
	}
	Set(English)
	if got := Amount("1,5 GB"); got != "1.5 GB" {
		t.Error(got)
	}
}
