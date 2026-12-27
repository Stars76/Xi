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
Add-Type -Namespace Win32 -Name User -MemberDefinition '[DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();'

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

# Finds a window of the app, and presses a button in one, by their names, as a screen reader does.
$element = [Windows.Automation.AutomationElement]
function Get-Window($p, [string]$name) {
  $its = [Windows.Automation.PropertyCondition]::new($element::ProcessIdProperty, $p.Id)
  $element::RootElement.FindAll("Children", $its) | Where-Object { $_.Current.Name -eq $name } | Select-Object -First 1
}

function Find-Window($p, [string]$name) {
  $window = Get-Window $p $name
  if (-not $window) { throw "there is no window $name" }
  $window
}

function Press-Button($p, [string]$window, [string]$name) {
  $named = [Windows.Automation.PropertyCondition]::new($element::NameProperty, $name)
  $button = (Find-Window $p $window).FindFirst("Descendants", $named)
  if (-not $button) { throw "there is no $name in the window $window" }
  $button.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
  Start-Sleep 2
}

# Whether a window of the app is the one that gets what is typed.
function Test-InFront($p, [string]$name) {
  $window = Get-Window $p $name
  $window -and $window.Current.NativeWindowHandle -eq [int][Win32.User]::GetForegroundWindow()
}

# The screen of a build machine is smaller than the main window would like to be.
function Assert-OnScreen($p) {
  $screen = [Windows.Forms.Screen]::PrimaryScreen.WorkingArea
  $r = (Find-Window $p "汐").Current.BoundingRectangle
  Write-Host "the window is at $r, the screen has $screen"
  if ($r.Left -lt $screen.Left - 8 -or $r.Top -lt $screen.Top -or $r.Right -gt $screen.Right + 8 -or $r.Bottom -gt $screen.Bottom + 8) {
    throw "the window is not on the screen as a whole"
  }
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
  # The keys to write a task down from anywhere are off until somebody chooses some. With data there already,
  # the app keeps the light theme of old, unless that follows Windows as it does for new users.
  New-Item -ItemType Directory -Force $data | Out-Null
  Set-Content "$data\sisy-store.json" '{"schema":1,"data":{"sisy-app":{"newKeys":"Ctrl+Alt+N"},"sisy-timer-prefs":{"theme":"system"}}}' -Encoding utf8
  Install
  Write-Host "installed $((Get-ItemProperty $entry).DisplayVersion)"

  $p = Start-Xi
  Write-Host "started: window '$($p.MainWindowTitle)', $([int]($p.WorkingSet64 / 1MB)) MB"
  Assert-OnScreen $p
  $null = $shell.AppActivate($p.Id)
  [Windows.Forms.SendKeys]::SendWait("^n")
  Start-Sleep 1
  [Windows.Forms.SendKeys]::SendWait("整理 README 截图 16:30{ENTER}")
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
      Press-Button $p "汐" "弹出小窗"
      Save-Picture "floating"
      Press-Button $p "专注钟" "收成细条"
      Save-Picture "folded"
      Press-Button $p "专注钟" "展开小窗"
      Save-Picture "unfolded"
    } catch {
      Write-Host "::warning::no pictures of the floating window: $_"
    }
  }

  # From another program: the little window comes over it, keeps what is in it while the user is elsewhere,
  # and is gone as soon as the task is written down.
  $other = Start-Process notepad -PassThru
  Wait-Until "the other program shows a window" { $other.Refresh(); $other.MainWindowHandle -ne 0 }
  Wait-Until "the other program is in front" {
    $null = $shell.AppActivate($other.Id)
    Start-Sleep -Milliseconds 300
    [Win32.User]::GetForegroundWindow() -eq $other.MainWindowHandle
  }
  [Windows.Forms.SendKeys]::SendWait("^%n")
  Wait-Until "the keys have the little window come and take what is typed" { Test-InFront $p "记一件事" }
  Start-Sleep 1
  [Windows.Forms.SendKeys]::SendWait("买牛奶")
  Start-Sleep 1
  Save-Picture "new-task"
  $null = $shell.AppActivate($other.Id)
  Wait-Until "the little window makes way for another program" { -not (Get-Window $p "记一件事") }
  # The menu of the taskbar button starts the app once more. Here no user did, so Windows leaves the other
  # program in front until it is told.
  (Start-Process "$dir\Xi.exe" "--new-task" -PassThru).WaitForExit()
  Wait-Until "a second start has the little window come" {
    $null = $shell.AppActivate("记一件事")
    Start-Sleep -Milliseconds 300
    Test-InFront $p "记一件事"
  }
  Start-Sleep 1
  [Windows.Forms.SendKeys]::SendWait("和面包{ENTER}")
  Wait-Until "the little window is gone with the task" { -not (Get-Window $p "记一件事") }
  $other.Kill()

  Install
  if (-not $p.HasExited) { throw "the installer left the old version running" }
  if ($p.ExitCode) { throw "the old version ended with $($p.ExitCode)" }
  $saved = Get-Content "$data\sisy-store.json" -Raw -Encoding utf8 | ConvertFrom-Json
  $tasks = "$($saved.data.'sisy-focus-state-v2' | ConvertTo-Json -Depth 20 -Compress)"
  foreach ($task in "整理 README 截图", "买牛奶和面包") {
    if ($tasks -notmatch $task) { throw "the task $task is not among those saved: $tasks" }
  }
  if (-not $saved.data.'sisy-timer-state'.running) { throw "the round is not saved" }
  Write-Host "updated while it ran, with the tasks and the round saved"

  # It is dark when Windows is.
  Set-ItemProperty HKCU:\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize AppsUseLightTheme 0
  $p = Start-Xi "--new-task"
  $null = Find-Window $p "记一件事" # it does not take the start of the app for the user turning away
  (Start-Process "$dir\Xi.exe" -PassThru).WaitForExit()
  Wait-Until "the main window is there" { Get-Window $p "汐" }
  Start-Sleep 2
  Assert-OnScreen $p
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
