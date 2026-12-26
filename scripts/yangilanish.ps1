# Çinni özini yangilaşini haqiqiy Windowsda sinaydi. GitHub örnida şu kompyuterning özi javob beradi.
param([string]$Exe, [string]$New, [string]$Bad, [string]$Out)
$ErrorActionPreference = 'Stop'
function Must($ok, $what) { if (-not $ok) { throw "XATO: $what" }; Write-Host "ok   $what" }
New-Item -ItemType Directory -Force $Out | Out-Null
$root = (New-Item -ItemType Directory -Force (Join-Path (Get-Item $env:RUNNER_TEMP).FullName 'chinni-yangilanish')).FullName
$site = "$root\sayt"; $app = "$root\ilova\Chinni.exe"; $file = "$root\disk\Users\sinov\AppData\Local\Chinni\oyna.json"
New-Item -ItemType Directory -Force "$site\latest\download", "$site\download\v99.0.0", "$root\ilova", "$root\disk" | Out-Null
Copy-Item $Exe $app
$port = 18765
$web = Start-Process python -ArgumentList '-m', 'http.server', $port, '--bind', '127.0.0.1', '--directory', "`"$site`"" -PassThru -WindowStyle Hidden
$env:CHINNI_SANDBOX = "$root\disk"; $env:CHINNI_RELEASES = "http://127.0.0.1:$port"

function Publish($from, $sum) {
  Copy-Item $from "$site\download\v99.0.0\Chinni.exe" -Force
  if (-not $sum) { $sum = (Get-FileHash $from).Hash.ToLower() }
  @{ version = '99.0.0'; news = @('Sinov yangiligi'); size = (Get-Item $from).Length; sha256 = $sum } | ConvertTo-Json | Set-Content "$site\latest\download\versiya.json" -Encoding utf8
}
function Address { [uri](Get-Content $file -Raw | ConvertFrom-Json).url }
function Call($path, $method = 'Get') {
  $u = Address; $a = @{ Uri = "http://$($u.Authority)$path"; Method = $method; Headers = @{ 'X-Chinni' = $u.Query.Substring(3) } }
  if ($method -eq 'Post') { $a.Body = '{}' }
  Invoke-RestMethod @a
}
function Wait-For($seconds, $what, [scriptblock]$done) {
  for ($i = 0; $i -lt $seconds * 4; $i++) { $why = $null; try { if (& $done) { Write-Host "ok   $what"; return } } catch { $why = $_ }; Start-Sleep -Milliseconds 250 }
  Write-Host "     $why"; try { Write-Host "     $(Call '/state' | Select-Object version, looking, release, busy, outcome | ConvertTo-Json -Depth 4 -Compress)" } catch { Write-Host "     $_" }
  throw "XATO: $what"
}
function Copies { @(Get-CimInstance Win32_Process -Filter "Name='Chinni.exe' OR Name='Chinni.eski.exe'") }
function Windows-Open { @(Get-Process msedge -ErrorAction SilentlyContinue | Where-Object MainWindowTitle -like '*inni*').Count }

$raqam = & { $i = New-Object Diagnostics.ProcessStartInfo $app, '--version'; $i.RedirectStandardOutput = $true; $i.UseShellExecute = $false; [Diagnostics.Process]::Start($i).StandardOutput.ReadToEnd().Trim() }
Must ($raqam -eq (Get-Content "$PSScriptRoot\..\versiya.json" -Raw | ConvertFrom-Json).version) "versiya: $raqam"
Must ((Get-Item $app).VersionInfo.ProductVersion -like "$raqam*") 'fayl xossalaridagi versiya ham şu'
$sum = (Get-FileHash $app).Hash

Publish $New ('0' * 64)
# Çinni oçilganda bir marta söraydi, sayt ungaça javob berayotgan bölsin.
Wait-For 30 'sinov sayti oçildi' { (Invoke-RestMethod "$env:CHINNI_RELEASES/latest/download/versiya.json").version -eq '99.0.0' }
$p = Start-Process $app -PassThru
Wait-For 20 'yangi versiya topildi' { (Call '/state').release.version -eq '99.0.0' }
Start-Sleep 6; Add-Type -AssemblyName System.Windows.Forms, System.Drawing
function Shot($name) { $b = [Windows.Forms.Screen]::PrimaryScreen.Bounds; $i = New-Object Drawing.Bitmap $b.Width, $b.Height; [Drawing.Graphics]::FromImage($i).CopyFromScreen(0, 0, 0, 0, $i.Size); $i.Save("$Out\$name.png") }
Shot 'yangi-versiya'
$u = Address; Invoke-RestMethod "http://$($u.Authority)/tray" -Method Post -Headers @{ 'X-Chinni' = $u.Query.Substring(3) } -Body '{"on":true}' | Out-Null

function Must-Stay($why) {
  Call '/update' 'Post' | Out-Null
  Wait-For 60 "rad etildi: $why" { $s = Call '/state'; -not $s.busy -and $s.outcome.what -eq 'update' -and $s.outcome.failed.Count -eq 1 }
  Write-Host "     $((Call '/state').outcome.failed[0].reason)"
  Must ((Get-FileHash $app).Hash -eq $sum -and -not $p.HasExited -and @(Get-ChildItem "$root\ilova").Count -eq 1) 'eski versiya joyida va işlayapti'
}
Must-Stay 'yiğindisi mos kelmagan fayl'
Publish $Bad; Call '/look' 'Post' | Out-Null; Start-Sleep 2
Must-Stay 'işga tuşmaydigan versiya'

Publish $New; Call '/look' 'Post' | Out-Null; Start-Sleep 2
$panel = (Copies | Where-Object CommandLine -like '*--tray*').ProcessId
Must ($panel) 'soat yonidagi belgi yoqilgan'
Call '/update' 'Post' | Out-Null
Wait-For 60 'yangi versiya oçildi' { $s = Call '/state'; $s.version -eq '99.0.0' -and $s.outcome.what -eq 'updated' }
Must ($p.WaitForExit(30000)) 'eski versiya yopildi'
Must ((Get-FileHash $app).Hash -eq (Get-FileHash $New).Hash) 'fayl almaşdi'
Wait-For 30 'eski fayl öçirildi' { @(Get-ChildItem "$root\ilova").Count -eq 1 }
Wait-For 15 'belgi ham yangi versiyada' { $n = (Copies | Where-Object CommandLine -like '*--tray*').ProcessId; $n -and $n -ne $panel }
Start-Sleep 6; Shot 'yangilandi'
Write-Host "     Çinni oynalari: $(Windows-Open)"
Must ((Call '/state').version -eq '99.0.0' -and -not (Call '/state').release) 'yangi versiya işlayapti, boşqa taklif yöq'

$u = Address; Invoke-RestMethod "http://$($u.Authority)/tray" -Method Post -Headers @{ 'X-Chinni' = $u.Query.Substring(3) } -Body '{"on":false}' | Out-Null
Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force
Wait-For 90 'hammasi yopildi' { (Copies).Count -eq 0 }
Stop-Process -Id $web.Id
$env:CHINNI_SANDBOX = $null; $env:CHINNI_RELEASES = $null
