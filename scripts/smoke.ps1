# Tayyor Chinni.exe ni soxta papkada boshidan oxirigacha yurgizadi. Haqiqiy fayllarga tegmaydi.
param([string]$Exe, [string]$Out)
$ErrorActionPreference = 'Stop'
function Must($ok, $what) { if (-not $ok) { throw "XATO: $what" }; Write-Host "ok   $what" }
New-Item -ItemType Directory -Force $Out | Out-Null
$root = (New-Item -ItemType Directory -Force (Join-Path (Get-Item $env:RUNNER_TEMP).FullName 'chinni-sinov')).FullName
$user = "$root\Users\sinov"; $local = "$user\AppData\Local"
function Put($path, $mb, $days) {
  New-Item -ItemType Directory -Force (Split-Path $path) | Out-Null
  $f = [IO.File]::Create($path); $f.SetLength($mb * 1MB); $f.Close()
  $t = (Get-Date).AddDays(-$days); (Get-Item $path).LastWriteTime = $t; (Get-Item (Split-Path $path)).LastWriteTime = $t
}
Put "$local\Temp\eski\a.tmp" 40 20
Put "$local\Google\Chrome\User Data\Default\Cache\x" 60 1
Put "$local\Google\Chrome\User Data\Default\Login Data" 3 1
Put "$local\Microsoft\Edge\User Data\Default\Cache\x" 50 1
Put "$local\npm-cache\_cacache\a" 90 5
Put "$local\pip\Cache\band" 20 5
Put "$user\Videos\toy.mp4" 300 400
$other = "$root-D"
New-Item -ItemType Directory -Force "$other\Rasmlar", "$user\Downloads" | Out-Null
$bytes = New-Object byte[] 3MB; (New-Object Random 7).NextBytes($bytes)
[IO.File]::WriteAllBytes("$other\Rasmlar\toy.jpg", $bytes); [IO.File]::WriteAllBytes("$user\Downloads\toy (1).jpg", $bytes)
$held = [IO.File]::Open("$local\pip\Cache\band", 'Open', 'Read', 'None')

function Open-App {
  $script:p = Start-Process $Exe -PassThru
  $file = "$local\Chinni\oyna.json"
  for ($i = 0; $i -lt 60 -and -not (Test-Path $file); $i++) { Start-Sleep -Milliseconds 250 }
  $url = [uri](Get-Content $file -Raw | ConvertFrom-Json).url
  $script:base = "http://$($url.Authority)"; $script:key = @{ 'X-Chinni' = $url.Query.Substring(3) }
}
function State { Invoke-RestMethod "$base/state" -Headers $key }
function Ask($path, $body = @{}) {
  $r = Invoke-RestMethod "$base$path" -Method Post -Headers $key -Body ($body | ConvertTo-Json)
  $script:ready = 0; $began = Get-Date; $told = 0; $last = ""
  do {
    Start-Sleep -Milliseconds 200; $s = State; $gone = ((Get-Date) - $began).TotalSeconds
    if ($s.busy -and $gone -gt $told + 15) { $told = $gone; Write-Host ("     {0:n0} s, {1:n2} GB, {2}" -f $gone, ($s.busy.bytes / 1GB), $s.busy.path) }
    # Sekin bölsa mayli, lekin töxtab qolmasin.
    $now = "$($s.busy.bytes) $($s.busy.path)"; if ($now -ne $last -or $s.seeking) { $last = $now; $moved = Get-Date }
    if (((Get-Date) - $moved).TotalSeconds -gt 60 -or $gone -gt 600) { throw "XATO: $path tugamadi" }
    if (-not $s.busy -and -not $script:ready) { $script:ready = $gone }
  } while ($s.busy -or $s.seeking)
  Must $r.ok "POST $path"; $s
}
function Shot($name) {
  Add-Type -AssemblyName System.Windows.Forms, System.Drawing
  $b = [Windows.Forms.Screen]::PrimaryScreen.Bounds
  $i = New-Object Drawing.Bitmap $b.Width, $b.Height
  [Drawing.Graphics]::FromImage($i).CopyFromScreen(0, 0, 0, 0, $i.Size); $i.Save("$Out\$name.png")
}

$env:CHINNI_SANDBOX = $root
Open-App
$s = Ask '/scan'
Must (($s.items.id | Sort-Object) -join ',' -like 'chrome,edge,large:*toy.mp4,npm,pip,temp') "topildi: $($s.items.id -join ', ')"
Must (-not ($s.items | Where-Object { $_.section -eq 'large' }).ticked) 'katta fayl oldindan belgilanmagan'
Start-Sleep 8; Shot 'umumiy'
Must (@(Get-CimInstance Win32_Process -Filter "Name='msedge.exe'" | Where-Object { $_.CommandLine -like '*--app=http://127.0.0.1*' }).Count -gt 0) 'oyna Edge orqali ochildi'
$s = Ask '/clean' @{ ids = @('chrome', 'edge', 'npm', 'temp', 'pip') }
Must ($s.outcome.count -eq 4) "Savatga köçdi: $($s.outcome.count) ta"
Must ($s.outcome.failed.Count -eq 1 -and (Test-Path "$local\pip\Cache\band")) "band papka joyida qoldi: $($s.outcome.failed[0].reason)"
Must (Test-Path "$local\Google\Chrome\User Data\Default\Login Data") 'Chrome parollari joyida'
$npm = ($s.basket | Where-Object name -eq 'npm').id
$s = Ask '/restore' @{ ids = @($npm) }
Must (Test-Path "$local\npm-cache\_cacache\a") 'npm joyiga qaytdi'
$s = Ask '/erase' @{ ids = @($s.basket.id) }
Must ($s.basket.Count -eq 0 -and $s.outcome.count -eq 3 -and $s.outcome.failed.Count -eq 0) 'Savat butunlay öçirildi'
Must ($s.outcome.freed -eq $s.outcome.bytes -and $s.outcome.bytes -gt 0 -and $s.outcome.before -gt 0 -and $s.outcome.after -gt 0) "natija yozildi: $($s.outcome.bytes / 1MB) MB"
$s = Ask '/copies'
Must ($s.copies.Count -eq 1 -and $s.copies[0].files[0].path -eq "$other\Rasmlar\toy.jpg") 'bir xil fayllar topildi'
$s = Ask '/clean' @{ ids = @($s.copies[0].files.id) }
Must ($s.outcome.count -eq 1 -and $s.outcome.failed.Count -eq 1 -and @("$other\Rasmlar\toy.jpg", "$user\Downloads\toy (1).jpg" | Where-Object { Test-Path $_ }).Count -eq 1) 'oxirgi nusxa joyida qoldi'
# Öxşaş rasmlar: bittasi kiçraytirilgan nusxa, bittasi butunlay boşqa.
Add-Type -AssemblyName System.Drawing
function Rasm($path, $seed, $w, $h) {
  $r = New-Object Random $seed; $i = New-Object Drawing.Bitmap $w, $h; $g = [Drawing.Graphics]::FromImage($i); $g.Clear([Drawing.Color]::SteelBlue)
  1..12 | ForEach-Object { $q = New-Object Drawing.SolidBrush ([Drawing.Color]::FromArgb($r.Next(256), $r.Next(256), $r.Next(256))); $g.FillEllipse($q, [single]($r.NextDouble() * $w * .8), [single]($r.NextDouble() * $h * .8), [single]($w * .3), [single]($h * .3)) }
  $g.Dispose(); New-Item -ItemType Directory -Force (Split-Path $path) | Out-Null; $i.Save($path, [Drawing.Imaging.ImageFormat]::Jpeg)
}
Rasm "$user\Pictures\dala.jpg" 5 2400 1800; Rasm "$other\Rasmlar\dala kiçik ğ.jpg" 5 1600 1200; Rasm "$user\Pictures\boshqa.jpg" 6 2400 1800
$s = Ask '/alike'
Must ($s.alike.Count -eq 1 -and $s.alike[0].files.Count -eq 2 -and $s.alike[0].files[0].name -eq 'dala.jpg') "öxşaş rasmlar topildi: $($s.alike.files.name -join ', ')"
$k = Invoke-WebRequest "$base/photo?id=$([uri]::EscapeDataString($s.alike[0].files[1].id))" -Headers $key
Must ($k.StatusCode -eq 200 -and $k.RawContentLength -gt 1000) 'rasmning kiçik körinişi çiqdi'
$s = Ask '/clean' @{ ids = @($s.alike[0].files.id) }
Must ($s.outcome.count -eq 1 -and $s.outcome.failed.Count -eq 1 -and $s.alike.Count -eq 0) "guruhdagi oxirgi rasm joyida: $($s.outcome.failed[0].reason)"
$s = Ask '/erase' @{ ids = @(($s.basket | Where-Object name -like 'dala*').id) }
Remove-Item "$user\Pictures", "$other\Rasmlar\dala*" -Recurse -Force
# Muzlatgich: siqiş, aslini öçiriş, qaytariş. Boşi va oxiri xeşlar bilan soliştiriladi.
$old = "$other\ishlar\eski loyiha"
Put "$old\bin\katta.dat" 120 100
$text = 'salom dunyo ' * 400000; New-Item -ItemType Directory -Force "$old\src", "$old\böş" | Out-Null
[IO.File]::WriteAllText("$old\src\Файл ğ.txt", $text); [IO.File]::WriteAllText("$old\package.json", '{}')
[IO.File]::WriteAllBytes("$old\src\rasm.png", $bytes); (Get-Item "$old\package.json").IsReadOnly = $true
function Sums { Get-ChildItem $old -Recurse -Force | Sort-Object FullName | ForEach-Object { "$($_.FullName)|$($_.Attributes)|$(if (-not $_.PSIsContainer) { "$($_.LastWriteTimeUtc.Ticks)|$((Get-FileHash $_.FullName).Hash)" })" } }
Get-ChildItem $old -Recurse -Force -File | ForEach-Object { $ro = $_.IsReadOnly; $_.IsReadOnly = $false; $_.LastWriteTime = (Get-Date).AddDays(-100); $_.IsReadOnly = $ro }
@(Get-Item $old) + @(Get-ChildItem $old -Recurse -Directory) | ForEach-Object { $_.LastWriteTime = (Get-Date).AddDays(-100) }
$sums = Sums
$s = Ask '/cold'
Must ($s.cold.Count -eq 1 -and -not $s.cold[0].why -and $s.cold[0].path -eq $old) "eski loyiha topildi: $($s.cold.path) $($s.cold.why)"
$s = Ask '/freeze' @{ ids = @($s.cold[0].id) }
Must ($s.outcome.count -eq 1 -and -not (Test-Path $old) -and $s.ice.Count -eq 1) "muzlatildi, $([int]($s.ice[0].size / 1MB)) MB dan $([int]($s.ice[0].packed / 1MB)) MB: $($s.outcome.failed.reason)"
$zip = "$other\Chinni Muzlatgich\eski loyiha\loyiha.zip"
Expand-Archive $zip "$root\qolda"
Must ([IO.File]::ReadAllText("$root\qolda\eski loyiha\src\Файл ğ.txt") -eq $text) 'zip Windowsning öz vositasi bilan ham oçildi'
Remove-Item "$root\qolda" -Recurse -Force
$asl = @($s.basket | Where-Object ice)
$good = [IO.File]::ReadAllBytes($zip); $bad = $good.Clone(); $bad[[int]($bad.Length / 2)] = $bad[[int]($bad.Length / 2)] -bxor 1; [IO.File]::WriteAllBytes($zip, $bad)
$s = Ask '/erase' @{ ids = @($asl.id) }
Must ($asl.Count -eq 1 -and $s.outcome.count -eq 0 -and @($s.basket | Where-Object ice).Count -eq 1) "zip buzilganda asli öçmadi: $($s.outcome.failed[0].reason)"
[IO.File]::WriteAllBytes($zip, $good)
$s = Ask '/erase' @{ ids = @($asl.id) }
Must ($s.outcome.count -eq 1) 'zip butun bölgaç asli öçirildi'
$s = Ask '/thaw' @{ ids = @($s.ice[0].id) }
Must ($s.outcome.count -eq 1 -and $s.ice.Count -eq 0) "loyiha qaytdi: $($s.outcome.failed.reason)"
$farq = Compare-Object $sums (Sums); $farq | ForEach-Object { Write-Host "     $($_.SideIndicator) $($_.InputObject)" }
Must (-not $farq) 'har bir fayl, sana va belgi avvalgidek'
# Agent nusxalari: biri toza, birida saqlanmagan iş bor.
$repo = "$user\ishlar\dokon"; New-Item -ItemType Directory -Force $repo | Out-Null
# PowerShell katta-kiçik harfni ajratmaydi: "Git" degan funksiya özini özi çaqirardi.
function Sinov-Git { & git.exe -c user.name=s -c user.email=s@s -c core.autocrlf=false @args 2>&1 | Out-Null; if ($LASTEXITCODE) { throw "XATO: git $args" } }
Sinov-Git -C $repo init -b main; [IO.File]::WriteAllText("$repo\a.js", 'salom'); Sinov-Git -C $repo add -A; Sinov-Git -C $repo commit -m bir
# Serversiz loyihada hamma commit “yuborilmagan” bölib, nusxa “ehtiyot böling” ga tuşardi.
Sinov-Git init --bare "$root\server.git"; Sinov-Git -C $repo remote add origin "$root\server.git"; Sinov-Git -C $repo push origin main
Sinov-Git -C $repo worktree add -b claude/toza "$repo\.claude\worktrees\toza"; Sinov-Git -C $repo worktree add -b claude/band "$repo\.claude\worktrees\band"
[IO.File]::WriteAllText("$repo\.claude\worktrees\band\yangi ğ.js", 'saqlanmagan')
# Birini tugagan Claude jarayoni qulflab ketgan, birini hali işlayotgani (şu PowerShell).
$eski = Start-Process cmd.exe '/c exit' -PassThru -Wait -WindowStyle Hidden; $pid1 = $eski.Id; $eski.Dispose()
Sinov-Git -C $repo worktree lock --reason "claude session toza (pid $pid1)" "$repo\.claude\worktrees\toza"
Sinov-Git -C $repo worktree add -b claude/jonli "$repo\.claude\worktrees\jonli"; Sinov-Git -C $repo worktree lock --reason "claude session jonli (pid $PID)" "$repo\.claude\worktrees\jonli"
Get-ChildItem "$repo\.claude\worktrees" -Recurse -Force | ForEach-Object { $_.LastWriteTime = (Get-Date).AddDays(-9) }
$s = Ask '/scan'
$s.agents | ForEach-Object { Write-Host "     $($_.name) | $($_.note)" }
$toza = $s.agents | Where-Object name -eq 'dokon: toza'; $band = $s.agents | Where-Object name -eq 'dokon: band'
Must (($s.agents | Where-Object name -eq 'dokon: jonli').open -and $toza.ticked -and $toza.verdict -eq 'safe') 'umumiy tekşiruv nusxalarni topdi, eski qulf hisobga olinmadi, jonlisi band'
Must (-not $toza.open -and $band.open -and $band.note -like '*yangi ğ.js*') 'saqlanmagan işi bor nusxa ajratildi'
$s = Ask '/clean' @{ ids = @($toza.id, $band.id) }
Must ($s.outcome.count -eq 1 -and $s.outcome.failed.Count -eq 1 -and (Test-Path "$repo\.claude\worktrees\band\yangi ğ.js")) "faqat toza nusxa köçdi: $($s.outcome.failed.reason)"
$s = Ask '/erase' @{ ids = @(($s.basket | Where-Object name -eq 'dokon: toza').id) }
Must ($s.outcome.count -eq 1 -and -not ((& git.exe -C $repo worktree list) -match 'toza') -and ((& git.exe -C $repo branch) -match 'claude/toza')) 'nusxa öçdi, brançi loyihada qoldi'
# Oddiy gap bilan qidirish.
$s = Ask '/index'
function Find-Text($q) { Invoke-RestMethod "$base/find" -Method Post -Headers $key -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes((@{ what = $q } | ConvertTo-Json))) }
$a = Find-Text '200 MB dan katta videolar'
Must ($a.count -eq 1 -and $a.items[0].name -eq 'toy.mp4') "gap tuşunildi: $($a.heard.text -join ', ')"
$a = Find-Text 'тўй расми'
Must ($a.count -eq 1 -and $a.items[0].name -like 'toy*.jpg') "kirillça gap ham: $($a.items.name -join ', ')"
$s = Ask '/clean' @{ ids = @($a.items[0].id) }
Must ($s.outcome.count -eq 1 -and -not (Test-Path $a.items[0].path) -and (Find-Text 'тўй расми').count -eq 0) 'topilgan fayl Savatga köçdi'
# Sinov dasturi: öçirgiçi faqat röyxatdagi öz yozuvini öçiradi.
$reg = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\ChinniSinov'
New-Item $reg -Force | Out-Null
Set-ItemProperty $reg DisplayName 'Sinov Dasturi 1.2'; Set-ItemProperty $reg Publisher 'Sinov LLC'
Set-ItemProperty $reg UninstallString ($env:SystemRoot + '\System32\reg.exe delete HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\ChinniSinov /f')
Put "$user\AppData\Roaming\Sinov Dasturi\a" 5 3; Put "$local\Sinov\SinovDasturi\a" 7 3; Put "$local\Sinov\Boshqa\a" 7 3
$s = Ask '/apps'
Must ($s.apps.Count -eq 1 -and $s.apps[0].removable) 'sinovda faqat sinov dasturi körinadi'
$s = Ask '/uninstall' @{ what = $s.apps[0].id }
Must ($s.outcome.count -eq 1 -and -not (Test-Path $reg)) 'öçirgiç işladi, dastur röyxatdan ketdi'
Must ($s.remains.Count -eq 2) "qoldiqlar topildi: $($s.remains.name -join ', ')"
$s = Ask '/clean' @{ ids = @($s.remains.id) }
Must ($s.outcome.count -eq 2 -and (Test-Path "$local\Sinov\Boshqa\a") -and -not (Test-Path "$local\Sinov\SinovDasturi")) 'qoldiqlar Savatga köçdi, boşqasi joyida'
# Öçirgiç işlamay qolsa, qoldiq taklif qilinmaydi.
New-Item $reg -Force | Out-Null
Set-ItemProperty $reg DisplayName 'Sinov Dasturi 1.2'; Set-ItemProperty $reg UninstallString ($env:SystemRoot + '\System32\reg.exe delete HKCU\Software\ChinniYoq /f')
Put "$user\AppData\Roaming\Sinov Dasturi\a" 5 3
$s = Ask '/apps'; $s = Ask '/uninstall' @{ what = $s.apps[0].id }
Must ($s.outcome.count -eq 0 -and -not $s.remains -and (Test-Path "$user\AppData\Roaming\Sinov Dasturi\a")) "bekor qilingan öçiriş: $($s.outcome.failed[0].reason)"
Remove-Item $reg
# Virtual disk: 300 MB yozib öçiriladi, siqilgaç joy qaytişi, qolgan fayl esa butun turişi kerak.
$vhd = "$local\Docker\wsl\disk\docker_data.vhdx"; New-Item -ItemType Directory -Force (Split-Path $vhd) | Out-Null
function Dp($lines) { $lines | Set-Content "$root\dp.txt" -Encoding ascii; $o = diskpart /s "$root\dp.txt"; if ($LASTEXITCODE) { throw "XATO diskpart: $o" } }
$harf = 'T'
Dp "create vdisk file=`"$vhd`" maximum=2000 type=expandable", 'attach vdisk', 'create partition primary', 'format fs=ntfs quick', "assign letter=$harf"
$big = New-Object byte[] 100MB; (New-Object Random 9).NextBytes($big); 1..3 | ForEach-Object { [IO.File]::WriteAllBytes("${harf}:\$_.bin", $big) }
[IO.File]::WriteAllBytes("${harf}:\qoladi.bin", $bytes)
Remove-Item "${harf}:\?.bin"; Optimize-Volume -DriveLetter $harf -ReTrim
Dp "select vdisk file=`"$vhd`"", 'detach vdisk'
$oldin = (Get-Item $vhd).Length
$s = Ask '/scan'; $h = $s.hints | Where-Object id -eq 'siq:docker'
Must ($oldin -gt 250MB -and $h.size -gt 250MB) "virtual disk topildi: $([int]($oldin / 1MB)) MB"
$q = [IO.File]::Open($vhd, 'Open', 'Read', 'ReadWrite'); $s = Ask '/tool' @{ what = 'siq:docker' }; $q.Close()
Must ($s.outcome.count -eq 0 -and (Get-Item $vhd).Length -eq $oldin) "band diskka tegilmadi: $($s.outcome.failed[0].reason)"
$s = Ask '/tool' @{ what = 'siq:docker' }
Must ($s.outcome.count -eq 1 -and (Get-Item $vhd).Length -lt 150MB) "siqildi: $([int]((Get-Item $vhd).Length / 1MB)) MB qoldi, $([int]($s.outcome.bytes / 1MB)) MB böşadi $($s.outcome.failed[0].reason)"
Dp "select vdisk file=`"$vhd`"", 'attach vdisk readonly'; Start-Sleep 3
$harf2 = (Get-DiskImage $vhd | Get-Disk | Get-Partition | Where-Object DriveLetter).DriveLetter
Must ((Get-FileHash "${harf2}:\qoladi.bin").Hash -eq (Get-FileHash -InputStream ([IO.MemoryStream]::new($bytes))).Hash) 'disk içidagi fayl butun'
Dp "select vdisk file=`"$vhd`"", 'detach vdisk'
Remove-Item (Split-Path (Split-Path $vhd)) -Recurse -Force
# Windows bilan yonadiganlar: oddiy, hamma uçun va papkadagi yorliq. Belgi Dispetçernikidek yozilişi kerak.
$cv = 'Software\Microsoft\Windows\CurrentVersion'; $yorliq = "$([Environment]::GetFolderPath('Startup'))\ChinniSinov yorliq.lnk"
$note = "$env:SystemRoot\System32\notepad.exe"
Set-ItemProperty "HKCU:\$cv\Run" ChinniSinov "`"$note`" /x"; Set-ItemProperty "HKLM:\$cv\Run" ChinniSinovPc 'C:\yoq\eski.exe -a'
$l = (New-Object -ComObject WScript.Shell).CreateShortcut($yorliq); $l.TargetPath = $note; $l.Save()
function Boots { $r = Invoke-RestMethod "$base/startup" -Headers $key; $r }
function Flip($id, $on) { Invoke-RestMethod "$base/startup" -Method Post -Headers $key -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes((@{ what = $id; on = $on } | ConvertTo-Json))) }
$b = Boots; $b | ForEach-Object { Write-Host "     $($_.id) | $($_.name) | $($_.path) | $($_.on) | $($_.dead)" }
Must (@($b).Count -eq 3 -and @($b | Where-Object on).Count -eq 3) 'uçta sinov yozuvi topildi'
Must (($b | Where-Object id -like 'papka:*').path -eq $note -and ($b | Where-Object id -eq 'pc:ChinniSinovPc').dead -and -not ($b | Where-Object id -eq 'men:ChinniSinov').dead) 'fayllari aniqlandi'
foreach ($x in $b) { $r = Flip $x.id $false; Must $r.ok "öçirildi: $($x.id) $($r.why)" }
Must (@(Boots | Where-Object on).Count -eq 0) 'hammasi öçiq'
$mark = (Get-ItemProperty "HKCU:\$cv\Explorer\StartupApproved\Run").ChinniSinov
Must ($mark.Count -eq 12 -and $mark[0] -eq 3 -and [Math]::Abs(([DateTime]::FromFileTimeUtc([BitConverter]::ToInt64($mark, 4)) - [DateTime]::UtcNow).TotalMinutes) -lt 5) 'belgi Dispetçernikidek'
Must ((Get-ItemProperty "HKLM:\$cv\Explorer\StartupApproved\Run").ChinniSinovPc[0] -eq 3 -and (Get-ItemProperty "HKCU:\$cv\Run").ChinniSinov) 'yozuvning özi joyida'
foreach ($x in $b) { Must (Flip $x.id $true).ok "yoqildi: $($x.id)" }
Must (@(Boots | Where-Object on).Count -eq 3 -and -not (Flip 'men:yoq' $false).ok) 'hammasi yana yoniq, yöq narsa rad etildi'
foreach ($h in 'HKCU', 'HKLM') { Remove-ItemProperty "${h}:\$cv\Run", "${h}:\$cv\Explorer\StartupApproved\Run" -Name ChinniSinov* }
Remove-Item $yorliq; Remove-ItemProperty "HKCU:\$cv\Explorer\StartupApproved\StartupFolder" -Name ChinniSinov*
# Til: sahifa tanlangan tilda keladi va tanlov saqlanadi. Boşida oddiy özbek yozuvi.
function Til { [regex]::Match((Invoke-WebRequest "$base/" -Headers $key).Content, 'const TIL=\{"lang":"([^"]*)"').Groups[1].Value }
Must ((Til) -eq 'uz') 'boşida oddiy özbek yozuvi'
foreach ($x in 'en', 'uz-yangi', 'ru') { Ask '/language' @{ what = $x } | Out-Null; Must ((Til) -eq $x) "til: $x" }
$s = Ask '/map'
$m = Invoke-RestMethod "$base/map" -Headers $key
Must ($m.parts[0].name -eq 'Users') 'disk xaritasi'
$h = $s.history; $was = $h.days[-1].grew
Must ($h.days.Count -eq 30 -and $h.days[-1].traced -and $was -gt 300MB -and ($h.month.name -contains 'Videolar')) "disk tarixi boşlandi: $($h.month.name -join ', ')"
Put "$user\Videos\yangi.mp4" 80 0
$s = Ask '/map'
Must ($s.history.days[-1].grew - $was -eq 80MB) 'keyingi öqişda faqat yangi qöşilgani yozildi'
$s = Ask '/watch' @{ on = $true }; Must $s.watch 'ogohlantiriş yoqildi'
$s = Ask '/watch' @{ on = $false }; Must (-not $s.watch) 'ogohlantiriş öçdi'
$s = Ask '/tray' @{ on = $true }; Start-Sleep 2; $s = State; Shot 'belgi'
$kalit = Get-ChildItem 'HKCU:\Control Panel\NotifyIconSettings' -ErrorAction SilentlyContinue | Get-ItemProperty | Where-Object ExecutablePath -like '*Chinni.exe'
Write-Host "     belgi: $($s.trayAt) | $($kalit.ExecutablePath) | IsPromoted $($kalit.IsPromoted)"
Must ($s.tray -and $s.trayAt -in 'shown', 'hidden') 'soat yonidagi belgi Windowsda bor'
Stop-Process -Force -Id (Get-CimInstance Win32_Process -Filter "Name='Chinni.exe'" | Where-Object CommandLine -like '*--tray*').ProcessId; Start-Sleep 2
Must ((State).trayAt -eq 'missing') 'yöqolgan belgi sezildi'
$s = Ask '/tray' @{ on = $true }; Must ($s.trayAt -in 'shown', 'hidden') 'belgi qaytdi'
$s = Ask '/tray' @{ on = $true }; Must ($s.trayAt -in 'shown', 'hidden') 'ketma-ket yoqilganda ham bor'
$s = Ask '/tray' @{ on = $false }; Must (-not $s.tray -and $s.trayAt -eq '') 'belgi öçdi'
try { Invoke-RestMethod "$base/state" | Out-Null; $open = $true } catch { $open = $false }
Must (-not $open) 'kalitsiz sorov rad etildi'
$held.Close()
Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force
Must ($p.WaitForExit(90000)) 'oyna yopilgaç dastur ham yopildi'

(New-Object -ComObject Shell.Application).MinimizeAll()
$env:CHINNI_TRIAL = '1'
$tarix = "$local\Chinni\tarix.json"; $old = (Get-Item $tarix).LastWriteTimeUtc
$w = Start-Process $Exe -ArgumentList '--watch' -PassThru; Start-Sleep 4; Shot 'xabar'
Must ($w.WaitForExit(60000) -and $w.ExitCode -in 0, 2) "ogohlantiriş Windowsga berildi (0: körsatdi, 2: jim saqladi): $($w.ExitCode)"
Must ((Get-Item $tarix).LastWriteTimeUtc -gt $old) 'kunlik öqiş oynasiz ham yozildi'
$env:CHINNI_TRIAL = $null

# Soat yonidagi panel: avval tinç, keyin protsessor ataylab band qilinadi.
$env:CHINNI_TRIAL = '1'
function Panel($name) {
  Remove-Item "$local\Chinni\sekin.json" -ErrorAction SilentlyContinue
  $w = Start-Process $Exe -ArgumentList '--tray' -PassThru; Start-Sleep 7; Shot $name
  Must ($w.WaitForExit(20000) -and $w.ExitCode -eq 0) 'panel oçildi va yopildi'
  $v = Get-Content "$local\Chinni\sekin.json" -Raw -Encoding utf8 | ConvertFrom-Json
  Write-Host ("     {0} | {1} | {2} | CPU {3:p0}, xotira {4:p0}, disk {5:p0} | {6}" -f $v.verdict.cause, $v.verdict.title, $v.verdict.text, $v.load.cpu, $v.load.memory, $v.load.disk, ($v.verdict.top.name -join ', ')); $v
}
$v = Panel 'panel'
Must ($v.load.memory -gt 0 -and $v.load.programs.Count -gt 10) 'panel kompyuterni köryapti'
$burn = 1..(2 * $env:NUMBER_OF_PROCESSORS) | ForEach-Object { Start-Process pwsh -ArgumentList '-NoProfile', '-Command', 'while ($true) {}' -PassThru -WindowStyle Hidden }
Start-Sleep 3; $v = Panel 'panel-band'; $burn | Stop-Process -Force
Must ($v.verdict.cause -eq 'cpu' -and $v.verdict.top[0].name -eq 'PowerShell') 'sekinlaştirgan dastur topildi'
$env:CHINNI_TRIAL = $null

# Haqiqiy disk: faqat qaraladi.
$env:CHINNI_SANDBOX = $null
$local = $env:LOCALAPPDATA
Open-App
$t = Get-Date; $s = Ask '/scan'; Write-Host ("haqiqiy tekshiruv: {0:n1} s, nusxalar bilan {1:n1} s, {2} ta" -f $ready, ((Get-Date) - $t).TotalSeconds, $s.items.Count)
$t = Get-Date; $s = Ask '/apps'
Write-Host ("haqiqiy dasturlar: {0:n1} s, {1} ta, {2} tasini öçirsa böladi" -f ((Get-Date) - $t).TotalSeconds, $s.apps.Count, @($s.apps | Where-Object removable).Count)
$s.apps | Select-Object -First 25 | ForEach-Object { Write-Host ("     {0,8:n0} MB  {1} | {2} | {3}" -f ($_.size / 1MB), $_.name, $_.publisher, $_.removable) }
Must ($s.apps.Count -gt 5) 'haqiqiy dasturlar röyxati olindi'
$t = Get-Date; $b = Invoke-RestMethod "$base/startup" -Headers $key; Write-Host ("haqiqiy birga yonadiganlar: {0:n1} s, {1} ta" -f ((Get-Date) - $t).TotalSeconds, @($b).Count)
$b | ForEach-Object { Write-Host "     $($_.id) | $($_.name) | $($_.path) | $($_.on) | $($_.memory)" }
$t = Get-Date; $s = Ask '/map'; $m = Invoke-RestMethod "$base/map" -Headers $key
Write-Host ("haqiqiy xarita: {0:n1} s, {1:n1} GB, band {2:n1} GB" -f ((Get-Date) - $t).TotalSeconds, ($m.size / 1GB), (($s.total - $s.free) / 1GB))
Must ($m.size -gt 10GB) 'haqiqiy disk ölçandi'
$s.history.month | ForEach-Object { Write-Host ("     tarix {0,8:n0} MB  {1}" -f ($_.size / 1MB), $_.name) }
Write-Host ("     kunlar, GB: " + (($s.history.days | ForEach-Object { '{0:n1}' -f ($_.grew / 1GB) }) -join ' '))
Must ($s.history.month.Count -gt 0) 'haqiqiy disk tarixi tiklandi'
Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force
Must ($p.WaitForExit(90000)) 'yopildi'
