# Goes through the life of an installed 汐 on a real Windows: install, start, write down a task, update
# while it runs, and uninstall while it runs. With -Pictures, it leaves pictures of the pages and of the
# floating window in that folder.
#
# The release workflow runs it before it publishes anything. It would take off the 汐 of whoever ran it at
# home, so it only works on a build machine.
param(
  [Parameter(Mandatory)][string]$Setup,
  [string]$Pictures
)
$ErrorActionPreference = "Stop"
if (-not $env:CI) { throw "this installs 汐 and takes it off again: it is for build machines" }

$dir = "$env:LOCALAPPDATA\Programs\Xi"
$data = "$env:APPDATA\Xi"
$entry = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\com.stars76.xi"
$shortcut = "$([Environment]::GetFolderPath('Programs'))\汐.lnk"
$shell = New-Object -ComObject WScript.Shell
Add-Type -AssemblyName System.Windows.Forms, System.Drawing, UIAutomationClient, UIAutomationTypes

function Wait-Until([string]$what, [scriptblock]$done) {
  for ($end = (Get-Date).AddSeconds(20); (Get-Date) -lt $end; Start-Sleep -Milliseconds 200) {
    if (& $done) { return }
  }
  throw "20 seconds later it is still not so that $what"
}

function Install {
  $p = Start-Process $Setup "/S" -PassThru
  $null = $p.Handle # or there is no exit code later
  $p.WaitForExit()
  if ($p.ExitCode) { throw "the installer ends with $($p.ExitCode)" }
  foreach ($path in "$dir\Xi.exe", "$dir\Uninstall.exe", $shortcut, $entry) {
    if (-not (Test-Path $path)) { throw "the installer leaves no $path" }
  }
}

function Start-Xi([string[]]$arguments) {
  $p = if ($arguments) { Start-Process "$dir\Xi.exe" $arguments -PassThru } else { Start-Process "$dir\Xi.exe" -PassThru }
  $null = $p.Handle
  Wait-Until "the app shows a window" { $p.Refresh(); $p.HasExited -or $p.MainWindowHandle -ne 0 }
  if ($p.HasExited) { throw "the app ended with $($p.ExitCode)" }
  Start-Sleep 2
  $p
}

# Presses a button of a window by its name, as a screen reader does.
function Press-Button($p, [string]$window, [string]$name) {
  $element = [Windows.Automation.AutomationElement]
  $where = { param($property, $value) [Windows.Automation.PropertyCondition]::new($property, $value) }
  $win = $element::RootElement.FindAll("Children", (& $where $element::ProcessIdProperty $p.Id)) |
    Where-Object { $_.Current.Name -eq $window } | Select-Object -First 1
  $button = if ($win) { $win.FindFirst("Descendants", (& $where $element::NameProperty $name)) }
  if (-not $button) { throw "there is no $name in the window $window" }
  $button.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
  Start-Sleep 2
}

function Save-Picture([string]$name) {
  if (-not $Pictures) { return }
  New-Item -ItemType Directory -Force $Pictures | Out-Null
  $screen = [Windows.Forms.SystemInformation]::VirtualScreen
  $bitmap = [Drawing.Bitmap]::new($screen.Width, $screen.Height)
  $graphics = [Drawing.Graphics]::FromImage($bitmap)
  $graphics.CopyFromScreen($screen.Location, [Drawing.Point]::Empty, $screen.Size)
  $bitmap.Save((Join-Path $Pictures "$name.png"))
}

try {
  Install
  Write-Host "installed $((Get-ItemProperty $entry).DisplayVersion)"

  $p = Start-Xi
  Write-Host "started: window '$($p.MainWindowTitle)', $([int]($p.WorkingSet64 / 1MB)) MB"
  $null = $shell.AppActivate($p.Id)
  [Windows.Forms.SendKeys]::SendWait("^n")
  Start-Sleep 1
  [Windows.Forms.SendKeys]::SendWait("写周报 16:30{ENTER}")
  Start-Sleep 1

  # A second start reaches the app that runs, and starts a round.
  (Start-Process "$dir\Xi.exe" "--toggle-timer" -PassThru).WaitForExit()
  if ($p.HasExited) { throw "the app did not survive a second start" }
  if ($Pictures) {
    foreach ($page in 1..5) {
      [Windows.Forms.SendKeys]::SendWait("^$page")
      Start-Sleep 1
      Save-Picture "page-$page"
    }
    try {
      [Windows.Forms.SendKeys]::SendWait("^2")
      Start-Sleep 1
      Press-Button $p "汐" "弹出画中画"
      Save-Picture "floating"
      Press-Button $p "专注钟" "切换灵动条"
      Save-Picture "folded"
      Press-Button $p "专注钟" "展开专注钟"
      Save-Picture "unfolded"
    } catch {
      Write-Host "::warning::no pictures of the floating window: $_"
    }
  }

  Install
  if (-not $p.HasExited) { throw "the installer left the old version running" }
  if ($p.ExitCode) { throw "the old version ended with $($p.ExitCode)" }
  $saved = Get-Content "$data\sisy-store.json" -Raw -Encoding utf8 | ConvertFrom-Json
  if ("$($saved.data.'sisy-focus-state-v2' | ConvertTo-Json -Depth 20)" -notmatch "写周报") { throw "the task is not saved" }
  if (-not $saved.data.'sisy-timer-state'.running) { throw "the round is not saved" }
  Write-Host "updated while it ran, with the task and the round saved"

  # New users have the theme of Windows.
  Set-ItemProperty HKCU:\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize AppsUseLightTheme 0
  $p = Start-Xi
  Save-Picture "after-update"
  Set-Content "$dir\mine.txt" "not of the installer"
  Start-Process "$dir\Uninstall.exe" "/S"
  Wait-Until "the uninstaller is done" { -not (Test-Path "$dir\Uninstall.exe") }
  if (-not $p.HasExited) { throw "the uninstaller left the app running" }
  $left = (Get-ChildItem $dir -Force).Name
  if ("$left" -ne "mine.txt") { throw "the uninstaller should leave what is not its own, and only that: $left" }
  Remove-Item $dir -Recurse
  foreach ($path in $shortcut, $entry) {
    if (Test-Path $path) { throw "the uninstaller leaves $path" }
  }
  if (-not (Test-Path "$data\sisy-store.json")) { throw "the tasks and records are gone" }
  Write-Host "uninstalled, with the tasks and records still there"
} catch {
  Save-Picture "failed"
  throw
} finally {
  Get-ChildItem "$data\logs" -Filter *.log -ErrorAction Ignore | ForEach-Object {
    Write-Host "== $($_.Name)"
    Get-Content $_ -Encoding utf8 | Write-Host
  }
}
