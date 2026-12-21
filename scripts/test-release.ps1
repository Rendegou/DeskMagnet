#Requires -Version 7.0
# Only run on a fresh hosted VM. This exercises the real Windows desktop and installer.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or !$IsWindows) {
    throw 'Requires an isolated GitHub-hosted Windows runner'
}
$desktop = [Environment]::GetFolderPath('DesktopDirectory')
$settings = Join-Path $env:APPDATA DeskMagnet
$install = Join-Path $env:LOCALAPPDATA 'Programs\DeskMagnet'
if (!$desktop -or (Test-Path $settings) -or (Test-Path $install) -or (Get-Process DeskMagnet -ErrorAction SilentlyContinue)) {
    throw 'Not a clean desktop'
}
$zip = Get-Item candidate/DeskMagnet-*-windows-amd64.zip
$setup = Get-Item candidate/deskmagnet-setup-*-amd64.exe
$sums = Get-Content candidate/SHA256SUMS.txt
foreach ($file in $zip,$setup) {
    $hash = (Get-FileHash -LiteralPath $file.FullName).Hash
    if ("$hash  $($file.Name)" -notin $sums) { throw "Checksum failed for $file" }
}
Expand-Archive -LiteralPath $zip.FullName -DestinationPath portable
$installer = Start-Process -FilePath $setup.FullName -ArgumentList '/S' -Wait -PassThru -WindowStyle Hidden
if ($installer.ExitCode -ne 0) { throw 'Installation failed' }
foreach ($name in 'DeskMagnet.exe','NOTICES.txt','icon.png') {
    if ((Get-FileHash "portable/$name").Hash -ne (Get-FileHash "$install/$name").Hash) {
        throw "Different installed and portable copies of $name"
    }
}
Write-Output 'Installation and portable file checks passed'
New-Item -ItemType Directory -Path $settings | Out-Null
'{"hotkey":"F12","hotkeyScope":"global","closeOnBlur":false,"hideDesktopIcons":false}' |
    Set-Content -LiteralPath "$settings/settings.json"
$fixture = New-Item -ItemType Directory -Path (Join-Path $desktop 'DeskMagnet 测试')
foreach ($i in 1..1000) {
    [IO.File]::WriteAllText((Join-Path $fixture.FullName "项目 $i.txt"), "fixture $i")
}
$sentinel = Join-Path $fixture.FullName '项目 1.txt'
$original = (Get-FileHash -LiteralPath $sentinel).Hash
$exe = (Resolve-Path portable/DeskMagnet.exe).Path
$app = Start-Process -FilePath $exe -PassThru -WindowStyle Hidden
function Confirm-Process {
    $app.Refresh()
    if ($app.HasExited) { throw "Unexpected exit $($app.ExitCode)" }
}
function Measure-ProcessTree {
    Confirm-Process
    $ids = @($app.Id)
    $web = Get-CimInstance Win32_Process -Filter "Name='msedgewebview2.exe'" -Property ProcessId,ParentProcessId
    do {
        $next = @($web | Where-Object { $_.ParentProcessId -in $ids -and $_.ProcessId -notin $ids } |
            Select-Object -ExpandProperty ProcessId)
        $ids += $next
    } while ($next.Count)
    $tree = Get-Process -Id $ids -ErrorAction SilentlyContinue
    if ($tree.Count -lt 2) { throw 'No WebView2 child process' }
    $private = [math]::Round(($tree | Measure-Object PrivateMemorySize64 -Sum).Sum/1MB,1)
    $cpu = [math]::Round(($tree | Measure-Object CPU -Sum).Sum,2)
    $handles = ($tree | Measure-Object HandleCount -Sum).Sum
    Write-Output "elapsed=$([int]$clock.Elapsed.TotalSeconds) processes=$($tree.Count) privateMiB=$private handles=$handles cpuSeconds=$cpu mainHandles=$($app.HandleCount)"
}
$clock = [Diagnostics.Stopwatch]::StartNew()
Start-Sleep -Seconds 10
Measure-ProcessTree
$second = Start-Process -FilePath $exe -PassThru -WindowStyle Hidden
if (!$second.WaitForExit(15000) -or $second.ExitCode -ne 0) { throw 'Second instance did not exit cleanly' }
Confirm-Process
# MyGo panels are owned by a hidden window. Process.MainWindowHandle
# excludes owned windows even while the panel is visible.
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class PanelProbe {
    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    static extern IntPtr FindWindow(string cls, string title);
    [DllImport("user32.dll")]
    static extern uint GetWindowThreadProcessId(IntPtr hwnd, out uint pid);
    [DllImport("user32.dll")]
    static extern bool IsWindowVisible(IntPtr hwnd);
    public static bool Visible(int expected) {
        IntPtr hwnd = FindWindow("MyGoWindow", "DeskMagnet");
        uint pid;
        if (hwnd == IntPtr.Zero || GetWindowThreadProcessId(hwnd, out pid) == 0 || pid != expected)
            throw new InvalidOperationException("Cannot identify the DeskMagnet panel");
        return IsWindowVisible(hwnd);
    }
}
'@
$keys = New-Object -ComObject WScript.Shell
Write-Output "Initial panel visible=$([PanelProbe]::Visible($app.Id)) mainHandle=$($app.MainWindowHandle)"
$transitions = 0
$nextSample = 0
$changes = 0
$baseline = (Get-Content -Raw "$settings/meta.json" | ConvertFrom-Json -AsHashtable).firstSeen.Count
while ($transitions -lt 200 -or ($env:INTERACTION_RECHECK -ne 'true' -and $clock.Elapsed.TotalSeconds -lt 600)) {
    if ($changes -lt 20) {
        $scratch = Join-Path $desktop "dm-临时-$changes.txt"
        [IO.File]::WriteAllText($scratch,'temporary')
        Start-Sleep -Milliseconds 900
        Rename-Item -LiteralPath $scratch -NewName "dm-renamed-$changes.txt"
        Start-Sleep -Milliseconds 900
        Remove-Item -LiteralPath (Join-Path $desktop "dm-renamed-$changes.txt")
        $changes++
    }
    if ($transitions -lt 200) {
        Confirm-Process
        $before = [PanelProbe]::Visible($app.Id)
        $keys.SendKeys('{F12}')
        Start-Sleep -Milliseconds 350
        Confirm-Process
        for ($retry = 0; $retry -lt 20 -and [PanelProbe]::Visible($app.Id) -eq $before; $retry++) {
            Start-Sleep -Milliseconds 50
        }
        if ([PanelProbe]::Visible($app.Id) -eq $before) {
            throw "F12 failed after $transitions transitions, previous visibility=$before"
        }
        $transitions++
    }
    if ($clock.Elapsed.TotalSeconds -ge $nextSample) {
        Measure-ProcessTree
        $nextSample = $clock.Elapsed.TotalSeconds + 30
    }
    if ($transitions -ge 200) { Start-Sleep -Seconds 3 }
}
Measure-ProcessTree
$after = (Get-Content -Raw "$settings/meta.json" | ConvertFrom-Json -AsHashtable).firstSeen.Count
Write-Output "Verified window visibility transitions=$transitions new IDs=$($after-$baseline)"
# Simulate a crash only in this disposable VM, then test the installed executable.
$app.Kill()
if (!$app.WaitForExit(10000)) { throw 'Test process did not stop' }
$app = Start-Process -FilePath "$install/DeskMagnet.exe" -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 10
Measure-ProcessTree
$null = Get-Content -Raw "$settings/meta.json" | ConvertFrom-Json
Write-Output 'Restart passed'
$app.Kill()
if (!$app.WaitForExit(10000)) { throw 'Installed test process did not stop' }
Start-Process -FilePath "$install/Uninstall.exe" -ArgumentList '/S' -Wait -WindowStyle Hidden
foreach ($i in 1..30) {
    if (!(Test-Path $install)) { break }
    Start-Sleep -Seconds 1
}
if ((Test-Path $install) -or (Get-FileHash -LiteralPath $sentinel).Hash -ne $original -or
    @(Get-ChildItem -LiteralPath $fixture.FullName).Count -ne 1000) { throw 'Uninstall or desktop preservation failed' }
Write-Output 'Uninstall and desktop checks passed'
if ($after -le $baseline) { throw 'Desktop changes were not observed' }
if ($transitions -lt 200) { throw 'Could not verify all window transitions' }
