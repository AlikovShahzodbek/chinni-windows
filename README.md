# Çinni, Windows uçun

C diskni tozalaydigan kiçik ilova. [macOS uçun Çinni](https://github.com/AlbatrosPromotions/chinni) ğoyasi va xavfsizlik qoidalari asosida Windows uçun qaytadan yozilgan. Bitta `Chinni.exe`, örnatiş va administrator huquqi kerak emas.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/tun.png">
  <img src="docs/kun.png" alt="Çinni oynasi: disk nuqtali halqa körinişida, yonida böş joy va tozalaş tugmasi">
</picture>

Halqa bu diskning özi: 2370 nuqta, har biri diskning bir xil bölagi. Tozalangan nuqtalar halqadan uzilib Savat orbitasiga ötadi, Savat böşatilgaç böş joyga aylanadi. Boşqa bölimlarda ham şu nuqtalar bittadan qisqa harakat qiladi: belgilangan fayldan pastdagi yiğindiga uçadi, bir xil nusxalar bittaga yiğiladi, papka içiga soçiladi. Halqa bölagiga olib borsangiz, hajmini aytadi, bossangiz, bölimini oçadi. Animatsiya biroz tegilmasa töxtaydi, Windowsda animatsiya öçirilgan bölsa umuman yurmaydi. Rangi Windowsning kunduzgi yoki tungi körinişiga ergaşadi. (Rasmdagi raqamlar namuna.)

![Savat böşatilgandan keyin: böşagan joy nuqtalardan yozilgan, yonida disk oldin va keyin](docs/natija.png)

## Nima qiladi
Menyuda sakkizta qator bor, yaqin bölimlar bir joyda, sahifa tepasida yonma-yon turadi:
- **Tozalov:** Keraksiz fayllar, Dasturçi axlati, AI nusxalari, Windowsning özi.
- **Fayllar:** Katta fayllar, Bir xil fayllar, Öxşaş rasmlar, Muzlatgich.
- **Dasturlar:** Örnatilgan, Birga yonadiganlar.
- **Disk:** Disk xaritasi, Disk tarixi.
- Umumiy, Qidiruv, Savat va Sozlamalar alohida.

Har biri nima qiladi:
- **Disk bahosi:** 100 ballik bitta son: böş joy (60), keraksiz narsalar (25) va töliş tezligi (15). Yonida bahoni eng köp kötaradigan qadam turadi. Tezlik hali maʼlum bölmasa, qolgan ikkitasidan hisoblanadi.
- **Natija ekrani:** butunlay öçirgandan keyin disk oldin va keyin qandayligi, neça GB va taxminan neça kunlik joy oçilgani.
- **Keraksiz fayllar:** Temp, brauzer va ilovalar keşi, xato hisobotlari, qolib ketgan yangilanişlar.
- **Dasturçi axlati:** npm, Gradle, NuGet, pip, Android, Unity, kod muharrirlari, AI modellar.
- **Katta fayllar:** 100 MB dan kattalari va Yuklanmalardagi eski örnatuvçilar.
- **Dasturlar:** dasturni öz öçirgiçi olib taşlaydi, keyin undan `AppData` da qolgan papkalar topiladi va Savatga köçadi. Nomi aynan mos kelmasa yoki boşqa dastur işlatsa, taklif qilinmaydi. `Program Files`, `ProgramData` va registrga tegilmaydi.
- **Birga yonadiganlar:** Windows bilan özi oçiladigan dasturlar, har birining nimaligi va hozir qança xotira olgani. Öçirgiç Windowsning Dispetçeridagi bilan bir xil işlaydi: faqat belgi özgaradi, dastur joyida qoladi, istagan payt qayta yoqiladi. Hamma foydalanuvçi uçun yonadiganini özgartirişda Windows ruxsat söraydi. Xizmatlar va rejalaştirilgan vazifalar körsatilmaydi.
- **Qidiruv:** oddiy gap bilan, masalan “1 GB dan katta eski videolar” yoki “yuklanmalardagi eski arxivlar”. Özbek, rus va ingliz tilida, qoidalar bilan işlaydi: AI modeli ham, internet ham yöq. Fayllarning faqat nomi, hajmi va sanasi qaraladi.
- **Disk xaritasi:** joyni nima egallagani va oxirgi ölçovdan beri nima ösgani. Ölçaş paytida eng katta papkalar darrov körinib boradi; bir faylning ikki nomi (WinSxS) bir marta sanaladi.
- **Disk tarixi:** oxirgi 30 kunda diskni kunma-kun nima töldirgani va şu tezlikda neça kunda tölişi. Birinçi kuni fayllar paydo bölgan sanadan tiklanadi, keyingi kunlar aniq farq bilan yoziladi. Yozuv faqat şu kompyuterda (`tarix.json`).
- **Bir xil fayllar:** foydalanuvçi papkasi va boşqa içki disklarda (masalan, D). Oxirgi nusxa heç qaçon ketmaydi.
- **Öxşaş rasmlar:** ketma-ket olingan, kiçraytirilgan yoki messenjerdan qayta kelgan rasmlar guruh-guruh körsatiladi, kattalaştirib soliştirsa böladi. Soliştiriş kompyuterning özida, rasmning umumiy körinişi böyiça. Heç biri oldindan belgilanmaydi, guruhning oxirgi rasmi heç qaçon ketmaydi. JPG, PNG, WebP, BMP va GIF öqiladi, iPhonening HEIC formati hozirça yöq.
- **AI nusxalari:** Claude Code, Cursor, Codex kabi agentlar qoldirgan loyiha nusxalari (git worktree). Saqlanmagan fayli, heç bir brançda yöq commiti, tugallanmagan merge yoki içida boşqa loyihasi borlari “Xavfli” böladi va tegilmaydi. Serverga yuborilmagan commiti, git saqlamaydigan fayli bor yoki oxirgi uç kunda işlatilganlari “Ehtiyot böling” guruhida turadi, özingiz belgilaysiz. Qolgani “Xavfsiz”, oldindan belgilanadi. Ular umumiy tekşiruvda ham qidiriladi. Claude Code yopilgaç qolib ketgan qulf (git lock) hisobga olinmaydi, qolda qöyilgan qulfga tegilmaydi. Köçirişdan oldin hammasi git orqali qayta tekşiriladi.
- **Muzlatgich:** ikki oydan beri tegilmagan loyihalarni oddiy zip qilib siqadi (`Chinni Muzlatgich` papkasi, loyiha turgan diskda) va bir bosişda joyiga qaytaradi. Zip Çinnisiz ham oçiladi.
- **Windowsning özi:** yangilaniş fayllari, Windows.old, WinSxS, Windows Savati, gibernatsiya. Ularni Çinni emas, Windowsning rasmiy vositalari tozalaydi. Qayta tiklab bölmaydi.
- **Docker va WSL diski:** bu disklar içidagi fayl öçirilsa ham özi kiçraymaydi. Çinni Linuxdan böş joyini belgilaşni söraydi (`fstrim`), WSL va Dockerni töxtatadi, keyin Windowsning öz funksiyasi (`CompactVirtualDisk`) faqat böş bloklarni qaytaradi. Içidagi fayllarga tegilmaydi, administrator kerak emas. Batareyada işlayotganda boşlanmaydi.
- **Haftalik tekşiruv** (Sozlamalarda yoqsangiz): kompyuterga kirganda işga tuşib, haftada bir qaraydi. Keraksiz fayl yiğilgan yoki disk tölayotgan bölsa xabar beradi, tozalaşni siz tasdiqlaysiz.
- **Tört til:** oddiy özbek yozuvi (sh, ch, oʻ), ş ç ö yozuvi, rus va ingliz tillari, Sozlamalarda tanlanadi. Oyna, soat yonidagi belgi va xabarlar bir tilda böladi. Fayllaringizning nomi heç qaçon özgartirilmaydi.
- **Özi yangilanadi:** Çinni oçilganda yangi versiyani tekşiradi. Bir bosişda yuklab oladi, hajmi va SHA-256 yiğindisini soliştiradi, sinab köradi, keyin yopilib yangisi oçiladi. Fayl mos kelmasa, örnatilmaydi. Yangisi 25 soniyada işga tuşmasa, eskisi joyiga qaytadi.
- **Savat eslatmasi:** biror narsa Savatda 30 kundan köp tursa eslatadi, “Keyinroq” desangiz bir hafta jim turadi. Özi öçirmaydi, tasdiqlaysiz.
- **Soat yonidagi belgi** (Sozlamalarda yoqsangiz): bossangiz, kompyuter hozir nega sekin ekanini aytadi: xotira, protsessor, disk yoki batareya tejaş, va qaysi dastur sabab. Heç narsani özi yopmaydi.

## Heç narsa özi öçmaydi
- Tozalangan narsa avval Çinni Savatiga köçadi (`%LOCALAPPDATA%\Chinni\Savat`, boşqa diskda `Chinni Savati`), undan joyiga qaytarsa böladi. Joy Savatdan butunlay öçirilgaç böşaydi, u alohida söraladi.
- Windowsning öz Savati işlatilmaydi: u siğmagan narsani indamay butunlay öçiradi.
- Muzlatişda zip diskka yozilib, asli bilan baytma-bayt soliştirilgandan keyingina asli Savatga köçadi. Uni Savatdan öçirişdan oldin zip yana boşidan oxirigaça tekşiriladi, buzilgan bölsa asli öçmaydi. Havola, şifrlangan yoki bulutdagi fayli bor loyiha muzlatilmaydi. Bu zip oxirgi nusxaga aylanadi, muhim loyihaning yana bir nusxasi boşqa joyda ham bölsin.
- Oçiq ilovaning keşiga tegilmaydi. Bu tekşiruvda ham, köçirişdan oldin ham qaraladi.
- Faqat `core/places.go` jadvalidagi joylar, siz tanlagan katta yoki bir xil fayllar va öçirilgan dastur qoldiqlari köçadi. Havolalar (junction, symlink) va OneDrive fayllariga tegilmaydi.
- Fayllaringiz va kompyuteringiz haqida internetga heç narsa yuborilmaydi. Çinni internetga faqat bitta narsa uçun çiqadi: yangi versiya bor-yöqligini şu repodan (GitHub Releases) söraydi va “Yangilaş”ni bossangiz, uni yuklab oladi. Bunda GitHub, har qanday saytdagi kabi, internet manzilingizni (IP) köradi. Sozlamalarda öçirsa böladi.

## Işlatiş
Windows 10 yoki 11. Oyna Windows bilan keladigan Edge orqali çiziladi. Ilova imzolanmagan, şuning uçun birinçi oçilişda SmartScreen ogohlantirişi mumkin: “Подробнее / More info”, keyin “Run anyway”.

## Kodidan yiğiş
Go kerak (`go.mod` dagi versiya). `scripts/build.sh` tayyor ilovani `dist/Chinni.exe` ga qöyadi. Testlar: `go test ./...`.

Yangi versiya çiqariş: `versiya.json` da raqamni kötarib, yangiliklarni yozing. `main` ga tuşgaç, Windows sinovlaridan ötgan fayl GitHub Releases ga özi qöyiladi va ilovalar uni taklif qiladi. Raqam özgarmasa, heç narsa çiqmaydi.

Soxta papkada sinaş: `CHINNI_SANDBOX=<papka>`. Öçirişni heç qaçon haqiqiy fayllarda sinamang.

Hamma gap kodda bir marta, ş ç ö yozuvida turadi. Tarjimasi `til/sozlar.json` da: `words` oynaniki, `program` dasturniki, `phrases` qidiruvniki. Tarjimasi qolib ketgan gapni `go test ./til` topadi.
