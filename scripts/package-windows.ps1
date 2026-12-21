#Requires -Version 7.0
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$config = Get-Content -Raw -LiteralPath (Join-Path $root 'mygo.json') | ConvertFrom-Json
$version = $config.version
$build = Join-Path $root 'build/windows-amd64'
$out = Join-Path $root 'artifacts'
$installer = "deskmagnet-setup-$version-amd64.exe"
$files = 'DeskMagnet.exe', 'icon.png', 'NOTICES.txt'

foreach ($name in ($files + $installer)) {
    $file = Get-Item -LiteralPath (Join-Path $build $name)
    if ($file.PSIsContainer -or !$file.Length) { throw "Empty or invalid build output: $name" }
}

New-Item -ItemType Directory -Path $out -Force | Out-Null
$zip = Join-Path $out "DeskMagnet-$version-windows-amd64.zip"
$paths = $files | ForEach-Object { Join-Path $build $_ }
Compress-Archive -LiteralPath $paths -DestinationPath $zip -Force
Copy-Item -LiteralPath (Join-Path $build $installer) -Destination $out -Force
Get-FileHash -Algorithm SHA256 -LiteralPath $zip, (Join-Path $out $installer) |
    ForEach-Object { "$($_.Hash.ToLowerInvariant())  $(Split-Path $_.Path -Leaf)" } |
    Set-Content -LiteralPath (Join-Path $out 'SHA256SUMS.txt') -Encoding ascii
