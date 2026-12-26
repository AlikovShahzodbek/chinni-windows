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
  $began = Get-Date; $told = 0; $last = ""
  do {
    Start-Sleep -Milliseconds 200; $s = State; $gone = ((Get-Date) - $began).TotalSeconds
    if ($s.busy -and $gone -gt $told + 15) { $told = $gone; Write-Host ("     {0:n0} s, {1:n2} GB, {2}" -f $gone, ($s.busy.bytes / 1GB), $s.busy.path) }
    # Sekin bölsa mayli, lekin töxtab qolmasin.
    $now = "$($s.busy.bytes) $($s.busy.path)"; if ($now -ne $last) { $last = $now; $moved = Get-Date }
    if (((Get-Date) - $moved).TotalSeconds -gt 60 -or $gone -gt 600) { throw "XATO: $path tugamadi" }
  } while ($s.busy)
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
$s = Ask '/copies'
Must ($s.copies.Count -eq 1 -and $s.copies[0].files[0].path -eq "$other\Rasmlar\toy.jpg") 'bir xil fayllar topildi'
$s = Ask '/clean' @{ ids = @($s.copies[0].files.id) }
Must ($s.outcome.count -eq 1 -and $s.outcome.failed.Count -eq 1 -and @("$other\Rasmlar\toy.jpg", "$user\Downloads\toy (1).jpg" | Where-Object { Test-Path $_ }).Count -eq 1) 'oxirgi nusxa joyida qoldi'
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

# Haqiqiy disk: faqat qaraladi.
$env:CHINNI_SANDBOX = $null
$local = $env:LOCALAPPDATA
Open-App
$t = Get-Date; $s = Ask '/scan'; Write-Host ("haqiqiy tekshiruv: {0:n1} s, {1} ta" -f ((Get-Date) - $t).TotalSeconds, $s.items.Count)
$t = Get-Date; $s = Ask '/apps'
Write-Host ("haqiqiy dasturlar: {0:n1} s, {1} ta, {2} tasini öçirsa böladi" -f ((Get-Date) - $t).TotalSeconds, $s.apps.Count, @($s.apps | Where-Object removable).Count)
$s.apps | Select-Object -First 25 | ForEach-Object { Write-Host ("     {0,8:n0} MB  {1} | {2} | {3}" -f ($_.size / 1MB), $_.name, $_.publisher, $_.removable) }
Must ($s.apps.Count -gt 5) 'haqiqiy dasturlar röyxati olindi'
$t = Get-Date; $s = Ask '/map'; $m = Invoke-RestMethod "$base/map" -Headers $key
Write-Host ("haqiqiy xarita: {0:n1} s, {1:n1} GB, band {2:n1} GB" -f ((Get-Date) - $t).TotalSeconds, ($m.size / 1GB), (($s.total - $s.free) / 1GB))
Must ($m.size -gt 10GB) 'haqiqiy disk ölçandi'
$s.history.month | ForEach-Object { Write-Host ("     tarix {0,8:n0} MB  {1}" -f ($_.size / 1MB), $_.name) }
Write-Host ("     kunlar, GB: " + (($s.history.days | ForEach-Object { '{0:n1}' -f ($_.grew / 1GB) }) -join ' '))
Must ($s.history.month.Count -gt 0) 'haqiqiy disk tarixi tiklandi'
Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force
Must ($p.WaitForExit(90000)) 'yopildi'
