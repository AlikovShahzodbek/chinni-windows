package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A sentence is understood with rules alone: no model and no network. All words here are written the way fold leaves them.

// Heard is one part of the sentence and what it was taken for, so that the person sees how it was understood.
type Heard struct {
	Text string `json:"text"`
	// Dropped: nothing is called so, and the search went on without it.
	Dropped bool `json:"dropped"`
}

type order int

const (
	byFit order = iota
	bySize
	bySmall
	byOld
	byNew
)

// Wish is a whole sentence, understood.
type Wish struct {
	least, most   int64
	before, after time.Time
	// opened: the dates speak of the last use, otherwise of when the file came.
	opened bool
	kind   *kind
	place  string
	disk   string
	order  order
	limit  int
	names  []string
	// caches: only what programs made for speed.
	caches bool
	// Go is the section that answers better than a list of files.
	Go    string
	Heard []Heard
}

type kind struct {
	label string
	exts  map[string]bool
	// marks have to be in the name as well.
	marks []string
	words []string
}

var letters = strings.NewReplacer("ş", "sh", "ç", "ch", "ö", "o", "ğ", "g", "ü", "u", "ı", "i", "é", "e",
	"а", "a", "б", "b", "в", "v", "г", "g", "д", "d", "е", "e", "ё", "yo", "ж", "j", "з", "z", "и", "i", "й", "y", "к", "k", "л", "l", "м", "m", "н", "n", "о", "o", "п", "p", "р", "r", "с", "s", "т", "t", "у", "u",
	"ф", "f", "х", "h", "ц", "ts", "ч", "ch", "ш", "sh", "щ", "sh", "ъ", "", "ы", "i", "ь", "", "э", "e", "ю", "yu", "я", "ya", "ў", "o", "қ", "q", "ғ", "g", "ҳ", "h",
	"x", "h", "ʻ", "", "ʼ", "", "‘", "", "’", "", "'", "", "`", "", "´", "", "ʹ", "")

// marksOn are written after a letter by some programs, two signs for one letter.
var marksOn = strings.NewReplacer("\u0327", "", "\u0308", "", "\u0306", "", "\u0301", "")

// fold brings Böş, Boʻsh and бўш to one form.
func fold(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("s\u0327", "ş", "c\u0327", "ç", "o\u0308", "ö", "g\u0306", "ğ", "и\u0306", "й", "е\u0308", "ё").Replace(s)
	return letters.Replace(marksOn.Replace(s))
}

var tokenAt = regexp.MustCompile(`[\p{L}\p{N}]+`)
var glued = regexp.MustCompile(`^(\d+)([a-z]+)$`)

func tokens(s string) []string { return tokenAt.FindAllString(fold(s), -1) }

// Endings of Uzbek, Russian and English that do not change what a word means here.
var endings = strings.Fields("lar larni ni ning da dan ga gi ki dagi lik im ingiz ing i si m ham larim larimni mi " +
	"y ye yi ie e a u ya yu oy iy om am ami ah ov ey em im ih ogo aya uyu iye iyi ov ki k " +
	"s es ed er est")

func onlyEndings(rest string, depth int) bool {
	if rest == "" {
		return true
	}
	if depth == 4 {
		return false
	}
	for _, e := range endings {
		if strings.HasPrefix(rest, e) && onlyEndings(rest[len(e):], depth+1) {
			return true
		}
	}
	return false
}

func isWord(token, word string) bool {
	return token == word || (len(word) >= 2 && strings.HasPrefix(token, word) && onlyEndings(token[len(word):], 0))
}

func isAny(token, words string) bool {
	for _, w := range strings.Fields(words) {
		if isWord(token, w) {
			return true
		}
	}
	return false
}

const (
	docExts  = "pdf doc docx rtf odt txt md epub fb2 djvu xls xlsx csv ods ppt pptx odp"
	filmExts = "mp4 mov mkv avi wmv webm m4v 3gp mpg mpeg ts flv vob"
	picExts  = "jpg jpeg png gif webp heic heif bmp tif tiff raw cr2 cr3 nef arw dng psd svg ai"
	setExts  = "exe msi msix msixbundle appx appxbundle"
	packExts = "zip rar 7z tar gz tgz xz bz2"
)

// The more exact kinds come first: "ekran yozuvi" is not any video.
var allKinds = []*kind{
	{label: "Ekran rasmlari", exts: kinds(picExts), marks: []string{"screenshot", "skrinshot", "snimok ekrana", "screen shot", "ekran rasm"}, words: []string{"skrinshot", "screenshot", "ekran rasm", "snimk ekrana", "snimok ekrana"}},
	{label: "Ekran yozuvlari", exts: kinds(filmExts), marks: []string{"screen rec", "recording", "ekran yozuv", "zapis ekrana", "obs"}, words: []string{"ekran yozuv", "ekran video", "zapis ekrana", "screen recording"}},
	{label: "PDF", exts: kinds("pdf"), words: []string{"pdf"}},
	{label: "Word hujjatlari", exts: kinds("doc docx rtf odt"), words: []string{"word hujjat", "word fayl", "word", "vord", "docx", "doc"}},
	{label: "Excel jadvallari", exts: kinds("xls xlsx xlsm csv ods"), words: []string{"excel jadval", "ehcel jadval", "tablits ehcel", "ehcel", "eksel", "jadval", "tablits", "spreadsheet", "hlsh"}},
	{label: "Taqdimotlar", exts: kinds("ppt pptx odp key"), words: []string{"prezentatsiya", "taqdimot", "slayd", "powerpoint", "presentation", "slide", "ppth"}},
	{label: "Photoshop fayllari", exts: kinds("psd psb"), words: []string{"fotoshop", "photoshop", "psd"}},
	{label: "Disk obrazlari", exts: kinds("iso img"), words: []string{"iso", "obraz", "disk image"}},
	{label: "Virtual maşinalar", exts: kinds("vdi vhd vhdx vmdk ova qcow2"), words: []string{"virtual mashina", "virtualka", "virtualn mashin", "virtual machine", "vmdk", "vhdh"}},
	{label: "AI modellar", exts: kinds("gguf safetensors ckpt onnx pt pth"), words: []string{"ai model", "sun iy intellekt", "neyroset", "neyron", "gguf", "safetensors", "model"}},
	{label: "Baza nusxalari", exts: kinds("sql bak dump sqlite db mdb accdb"), words: []string{"baza nusha", "baza", "databaz", "database", "bekap", "backup", "sql"}},
	{label: "Örnatuvçilar", exts: kinds(setExts + " iso"), words: []string{"ornatish fayl", "ornatuvchi", "ustanovochn fayl", "ustanovshik", "installer", "setup", "ehe", "msi"}},
	{label: "Arxivlar", exts: kinds(packExts), words: []string{"arhiv", "archive", "zip", "rar", "7z"}},
	{label: "Videolar", exts: kinds(filmExts), words: []string{"video", "vidyo", "kino", "film", "movie", "rolik", "mp4", "mkv"}},
	{label: "Musiqalar", exts: kinds("mp3 m4a wav flac ogg aac wma opus"), words: []string{"musiqa", "muzik", "muzika", "qoshiq", "pesn", "pesnya", "audio", "ashula", "song", "music", "mp3"}},
	{label: "Rasmlar", exts: kinds(picExts), words: []string{"rasm", "surat", "foto", "fotografi", "fotka", "kartink", "photo", "picture", "image", "jpg", "png"}},
	{label: "Kitoblar", exts: kinds("epub fb2 djvu mobi pdf"), words: []string{"kitob", "knig", "book"}},
	{label: "Hujjatlar", exts: kinds(docExts), words: []string{"hujjat", "dokument", "document"}},
}

// Places of the home folder and their names.
var spots = []struct {
	folder, label string
	words         []string
}{
	{"downloads", "Yuklanmalarda", []string{"yuklab olingan", "yuklangan", "yuklama", "yuklanma", "zagruzk", "zagruzok", "skachann", "download", "downloads"}},
	{"desktop", "Iş stolida", []string{"ish stol", "rabochiy stol", "raboch stol", "rabochem stol", "desktop"}},
	{"documents", "Hujjatlar papkasida", []string{"hujjatlar papkasi", "papke dokument", "documents folder"}},
	{"pictures", "Rasmlar papkasida", []string{"rasmlar papkasi", "pictures folder"}},
	{"videos", "Videolar papkasida", []string{"videolar papkasi", "videos folder"}},
}

var numbers = map[string]int{"bir": 1, "ikki": 2, "uch": 3, "tort": 4, "besh": 5, "olti": 6, "yetti": 7, "sakkiz": 8, "toqqiz": 9, "on": 10, "odin": 1, "dva": 2, "tri": 3, "pyat": 5, "one": 1, "two": 2, "three": 3, "five": 5, "a": 1}

// The same thing in the languages people here name their files in.
var meanings = [][]string{{"shartnoma", "dogovor", "contract", "kontrakt"}, {"hisobot", "otchet", "otchyot", "report"}, {"rezyume", "resume", "cv"}, {"pasport", "passport"}, {"byudjet", "budget", "byudzhet"},
	{"logotip", "logo"}, {"diplom", "diploma"}, {"kurs", "course"}, {"dars", "lesson", "urok"}, {"tolov", "payment", "oplata"}, {"chek", "check", "receipt"}, {"toy", "wedding", "svadba"}, {"sertifikat", "certificate"}}

const (
	fillers = "fayl file fayli papka papki folder menga mening men meni mne ya u moy moya moe moi moyu my me i find top topib topish ber bering kerak qayerda qayer qani gde where is are was the a an of in on to for with from by va bilan uchun chi and or " +
		"korsat korsatib pokaji show nayti naydi list hamma barcha vse vsya all every everything kotoriy kotorie which that nimalar qaysi bor bormi edi ekan bolgan bolsa bolgan turgan saqlangan nima what files eng ta dan ga gacha beri ne na v s za po iz ot do k " +
		"samiy samaya samoe samie samih iltimos pojaluysta please there have has i've did disk diskda diskdagi diske kompyuter kompyuterda computer pc"
	removers = "ochir ochirsa ochirsam ochirish udali udalit delete remove tozala tozalash ochist pochist clean"
	spacers  = "joy joyni mesto space tolib toldi toldir zapolnen full bosha boshat osvobod free yeyapti olgan zanimaet egalla"
)

// phrase tells how many tokens from i on say these words.
func phrase(t []string, i int, words string) int {
	w := strings.Fields(words)
	if i+len(w) > len(t) {
		return 0
	}
	for k := range w {
		if !isWord(t[i+k], w[k]) {
			return 0
		}
	}
	return len(w)
}

var sizeUnits = []struct {
	words string
	bytes float64
}{{"tb terabayt terabyte", 1 << 40}, {"gb gig giga gigabayt gigabyte gigov", 1 << 30}, {"mb meg mega megabayt megabyte megov", 1 << 20}, {"kb kilobayt kilobyte", 1 << 10}}

var timeUnits = []struct {
	words, name string
	days        int
}{{"kun kunlik den dn dney dnya day", "kun", 1}, {"hafta haftalik nedel nedelya week", "hafta", 7}, {"oy oylik mesyats mesyatsev month", "oy", 30}, {"yil yillik god goda let year", "yil", 365}}

// Hear takes a sentence apart.
func Hear(text string, now time.Time) Wish {
	// "1,5 gb" is one number.
	text = regexp.MustCompile(`(\d)[.,](\d)`).ReplaceAllString(text, "${1}½${2}")
	var t []string
	for _, x := range regexp.MustCompile(`[\p{L}\p{N}½ʻʼ‘’'`+"`"+`]+`).FindAllString(text, -1) {
		x = fold(x)
		if m := glued.FindStringSubmatch(x); m != nil && m[2] != "z" && unitOf(m[2]) != 0 {
			t = append(t, m[1], m[2])
		} else if x != "" {
			t = append(t, x)
		}
	}
	w := Wish{}
	used := make([]bool, len(t))
	take := func(i, n int) {
		for k := i; k < i+n; k++ {
			used[k] = true
		}
	}
	said := func(s string) { w.Heard = append(w.Heard, Heard{Text: s}) }
	any := func(from, to int, words string) bool {
		for k := max(0, from); k < min(len(t), to); k++ {
			if isAny(t[k], words) {
				return true
			}
		}
		return false
	}
	number := func(i int) (float64, bool) {
		if i < 0 || i >= len(t) {
			return 0, false
		}
		if n, ok := numbers[t[i]]; ok {
			return float64(n), true
		}
		if t[i] == "yarim" || t[i] == "polgoda" {
			return .5, true
		}
		n, err := strconv.ParseFloat(strings.ReplaceAll(t[i], "½", "."), 64)
		return n, err == nil && n < 1e6
	}

	// Sizes.
	exact := false
	for i := range t {
		u := unitOf(t[i])
		if u == 0 || used[i] {
			continue
		}
		n, ok := number(i - 1)
		begin := i - 1
		if !ok {
			if t[i] == "gb" || t[i] == "mb" || !any(i-2, i+3, "katta bolshe bigger larger over kop ortiq") {
				continue
			}
			n, begin = 1, i
		}
		bytes := int64(n * u)
		take(begin, i-begin+1)
		smaller := any(i+1, i+3, "kichik kam gacha yengil") || any(begin-2, begin, "menshe do under smaller less below") || strings.HasSuffix(t[i], "gacha")
		if exact = any(i+1, i+3, "atrofida") || any(begin-2, begin, "okolo about around"); exact {
			w.least, w.most = bytes*8/10, bytes*12/10
		} else if smaller {
			w.most = bytes
		} else {
			w.least = bytes
		}
		for k := max(0, begin-2); k < min(len(t), i+3); k++ {
			if isAny(t[k], "dan katta kattaroq kichik kichikroq kam kop ortiq gacha atrofida bolshe menshe do ot okolo about around bigger larger smaller less more than over under below ogir yengil vesom hajmi") {
				used[k] = true
			}
		}
	}
	switch {
	case exact:
		said("taxminan " + inWords(w.least*10/8))
	case w.least > 0 && w.most > 0:
		said(inWords(w.least) + " dan " + inWords(w.most) + " gaça")
	case w.least > 0:
		said(inWords(w.least) + " dan katta")
	case w.most > 0:
		said(inWords(w.most) + " dan kiçik")
	}

	// Where: before the kinds, for "hujjatlar papkasi" is a place and "hujjatlar" a kind.
	for i := range t {
		if used[i] {
			continue
		}
		if i+1 < len(t) && len(t[i]) == 1 && t[i] >= "c" && t[i] <= "z" && strings.HasPrefix(t[i+1], "disk") {
			w.disk = strings.ToUpper(t[i])
			take(i, 2)
			said(w.disk + " diskida")
			continue
		}
		for _, s := range spots {
			for _, words := range s.words {
				if n := phrase(t, i, words); n > 0 && w.place == "" {
					w.place = s.folder
					take(i, n)
					said(s.label)
				}
			}
		}
	}

	// How long ago.
	older, recent := "beri oldin avval ochilmagan tegilmagan ishlatilmagan ochmagan otkrival eski older ago not never starshe nazad star otkriv trogal unused opened", "ohirgi songgi ichida ichidagi last past recent posledn posledniy poslednie posledney shu bu etoy etot this otgan proshl"
	date := func(from, to time.Time, label string) {
		w.after, w.before = from, to
		said(label)
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for i := range t {
		if used[i] {
			continue
		}
		switch {
		case isAny(t[i], "bugun bugungi segodnya segodnyashn today"):
			take(i, 1)
			date(midnight, time.Time{}, "bugungi")
		case isAny(t[i], "kecha kechagi vchera vcherashn yesterday"):
			take(i, 1)
			date(midnight.AddDate(0, 0, -1), midnight, "keçagi")
		}
		for _, u := range timeUnits {
			if used[i] || !isAny(t[i], u.words) {
				continue
			}
			n, has := number(i - 1)
			begin := i - 1
			if !has {
				n, begin = 1, i
			}
			days := int(n * float64(u.days))
			isRecent := any(begin-2, begin, recent) || any(i+1, i+2, "ichida ichidagi")
			if !has && !isRecent && !any(0, len(t), older) {
				continue
			}
			take(begin, i-begin+1)
			long := u.name
			if n != 1 {
				long = strings.ReplaceAll(strconv.FormatFloat(n, 'f', -1, 64), "0.5", "yarim") + " " + u.name
			}
			if isRecent {
				date(now.AddDate(0, 0, -days), time.Time{}, "oxirgi "+long)
			} else {
				w.opened = true
				date(time.Time{}, now.AddDate(0, 0, -days), long+"dan beri tegilmagan")
			}
			for k := range t {
				if !used[k] && (isAny(t[k], recent) || isAny(t[k], older)) {
					used[k] = true
				}
			}
		}
	}

	// The most of something, and how many.
	for i := range t {
		if used[i] {
			continue
		}
		if n, err := strconv.Atoi(t[i]); err == nil && n > 0 && n <= 100 && ((i+1 < len(t) && t[i+1] == "ta") || any(i-1, i, "top")) {
			w.limit = n
			take(i, 1)
			continue
		}
		most := any(i-1, i, "eng samiy samaya samoe samie samih most") || (i > 1 && t[i-2] == "eng")
		set := func(o order, label string) {
			w.order = o
			take(i, 1)
			said(label)
		}
		switch {
		case isAny(t[i], "biggest largest") || (most && isAny(t[i], "katta bolsh bolshoy ogir tyajyol big large kop")):
			set(bySize, "eng kattalari")
		case t[i] == "smallest" || (most && isAny(t[i], "kichik malenk")):
			set(bySmall, "eng kiçiklari")
		case t[i] == "oldest" || (most && isAny(t[i], "eski star stariy")):
			set(byOld, "eng eskilari")
		case isAny(t[i], "newest latest") || (most && isAny(t[i], "yangi nov noviy ohirgi posledn")):
			set(byNew, "eng yangilari")
		}
	}

	// Kinds.
	for _, k := range allKinds {
		for _, words := range k.words {
			for i := range t {
				n := phrase(t, i, words)
				if n == 0 || w.kind != nil || used[i] || used[i+n-1] {
					continue
				}
				w.kind = k
				take(i, n)
				said(k.label)
			}
		}
	}

	// Loose words. An exact number said beside them wins.
	for i := range t {
		if used[i] {
			continue
		}
		x := t[i]
		switch {
		case isAny(x, "katta kattaroq ogir bolsh bolshoy tyajyol big large heavy"):
			take(i, 1)
			if w.least == 0 {
				w.least = LargeFrom
				said("100 MB dan katta")
			}
		case isAny(x, "ulkan gigant ogromn ogromniy huge"):
			take(i, 1)
			if w.least == 0 {
				w.least = 500_000_000
				said("500 MB dan katta")
			}
		case isAny(x, "eski star stariy starie old") || isAny(x, "ochilmagan tegilmagan ishlatilmagan"):
			take(i, 1)
			if w.before.IsZero() && w.after.IsZero() {
				w.opened = true
				date(time.Time{}, now.AddDate(0, -6, 0), "6 oydan beri tegilmagan")
			}
		case isAny(x, "yangi nov noviy new recent"):
			take(i, 1)
			if w.after.IsZero() && w.before.IsZero() {
				date(now.AddDate(0, 0, -30), time.Time{}, "oxirgi 30 kunda kelgan")
			}
		case isAny(x, "kesh kash cache keshi"):
			take(i, 1)
			w.caches = true
			said("Keş")
		case isAny(x, "avtozagruzk avtoyuklash avtoyuklan startup autostart autorun"):
			take(i, 1)
			w.Go = "startup"
		case isAny(x, "dastur ilova programm programma prilojen prilojeniya app apps application uninstall"):
			take(i, 1)
			w.Go = "apps"
		case isAny(x, "worktree vorktri agent claude cursor codeh"):
			take(i, 1)
			w.Go = Agents
		case isAny(x, "ohshash ohshagan pohoj pohojiy similar"):
			take(i, 1)
			w.Go = Alike
		case isAny(x, "dublikat takroriy duplicate dubl") || (isAny(x, "hil") && any(i-1, i, "bir")):
			take(i, 1)
			w.Go = "copies"
		case isAny(x, "loyiha proekt project"):
			take(i, 1)
			w.Go = "freezer"
		case isAny(x, spacers):
			take(i, 1)
			w.order = bySize
		case isAny(x, removers):
			take(i, 1)
		}
	}
	if w.Go == "copies" {
		for i := range t {
			used[i] = used[i] || t[i] == "bir"
		}
	}
	for i := range t {
		if !used[i] && !isFiller(t[i]) {
			w.names = append(w.names, t[i])
		}
	}
	if w.limit > 0 {
		said(strconv.Itoa(w.limit) + " ta")
	}
	return w
}

// isFiller: a short word has to be exactly that, or "toy" would pass for "to".
func isFiller(token string) bool {
	for _, w := range strings.Fields(fillers) {
		if token == w || (len(w) >= 4 && isWord(token, w)) {
			return true
		}
	}
	return false
}

func unitOf(token string) float64 {
	for _, u := range sizeUnits {
		if isAny(token, u.words) || (strings.HasSuffix(token, "gacha") && isAny(strings.TrimSuffix(token, "gacha"), u.words)) {
			return u.bytes
		}
	}
	return 0
}

func inWords(n int64) string {
	for _, u := range []struct {
		name string
		n    float64
	}{{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}} {
		if x := float64(n) / u.n; x >= .95 {
			return strings.Replace(strings.TrimSuffix(fmt.Sprintf("%.1f", x), ".0"), ".", ",", 1) + " " + u.name
		}
	}
	return strconv.FormatInt(n>>10, 10) + " KB"
}
