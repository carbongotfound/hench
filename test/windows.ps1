# Runs on a real Windows machine at GitHub: installs, opens, takes a picture, uninstalls.
$ErrorActionPreference = 'Stop'
$v = [regex]::Match((Get-Content main.go -Raw), 'const version = "(.*?)"').Groups[1].Value
$exe = "$env:LOCALAPPDATA\Programs\Hench\Hench.exe"; $key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Hench'
function Need($ok, $what) { if ($ok) { "PASS $what" } else { throw "FAIL $what" } }
Start-Process out\Hench-Setup.exe /S -Wait:$false
$here = $null
foreach ($i in 1..40) { Start-Sleep 1; try { $c = Get-Content "$env:APPDATA\Hench\config.json" -Raw | ConvertFrom-Json; $s = New-Object Microsoft.PowerShell.Commands.WebRequestSession; $s.Cookies.Add((New-Object System.Net.Cookie 'hench', $c.token, '/', '127.0.0.1')); $here = Invoke-RestMethod "http://127.0.0.1:$($c.port)/api/here" -WebSession $s; break } catch {} }
Need ($here.version -eq $v) "installed and running $v"
Need (Test-Path "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\Hench.lnk") 'in the Start menu'
Need ((Get-ItemProperty $key).DisplayVersion -eq $v) 'in installed apps'
Start-Sleep 10
Need (@(Get-Process Hench).Count -ge 2) 'the window is open'
$d = Invoke-RestMethod "http://127.0.0.1:$($c.port)/api/voice" -Method Post -Body '{"do":"view"}' -WebSession $s
Need ($d.models.Count -eq 4 -and -not $d.on) "dictation is in there, and off: $($d.models[0].name), $($d.models[0].megabytes) MB with the engine"
New-Item -Force -ItemType Directory shots | Out-Null
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds; $p = New-Object System.Drawing.Bitmap $b.Width, $b.Height
try { [System.Drawing.Graphics]::FromImage($p).CopyFromScreen(0, 0, 0, 0, $p.Size); $p.Save("$pwd\shots\windows.png") } catch { "no picture: $_" }
Start-Process "$env:LOCALAPPDATA\Programs\Hench\Uninstall.exe" /S; Start-Sleep 8
Need (-not (Test-Path $exe)) 'uninstalled'
Need (Test-Path "$env:APPDATA\Hench\config.json") 'and your data is still there'
