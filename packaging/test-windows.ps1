# Exercise the actual release candidate in a disposable Windows runner.
param([Parameter(Mandatory)][ValidateSet('amd64', 'arm64')][string]$Arch)
$ErrorActionPreference = 'Stop'
$version = (Get-Content frontend/package.json -Raw | ConvertFrom-Json).version
$setup = (Resolve-Path "dist/DeziroSlides-$version-windows-$Arch-setup.exe").Path
$key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.qiyuanhuakai.deziroslides'
$shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'DeziroSlides.lnk'
if ($env:GITHUB_ACTIONS -ne 'true' -or (Test-Path $key) -or (Test-Path $shortcut)) {
    throw 'Use a clean Windows CI runner'
}
$dir = Join-Path $env:RUNNER_TEMP '安装 测试\DeziroSlides'
$app = Join-Path $dir 'DeziroSlides.exe'
$uninstall = Join-Path $dir 'Uninstall.exe'
$project = Join-Path $dir 'user.deziro.json'
$copy = Join-Path $dir 'user-v2.deziro.json'

function Invoke-Installer([string]$File, [string]$Options) {
    $process = Start-Process -FilePath $File -ArgumentList $Options -Wait -WindowStyle Hidden -PassThru
    if ($process.ExitCode -ne 0) { throw "$File failed with code $($process.ExitCode)" }
}

function Assert-Installed {
    $entry = Get-ItemProperty -LiteralPath $key
    if ($entry.InstallLocation -ne $dir -or $entry.DisplayVersion -ne $version -or
        $entry.UninstallString -ne ('"' + $uninstall + '"') -or
        $entry.QuietUninstallString -ne ('"' + $uninstall + '" /S')) { throw 'Incorrect registration' }
    if (!(Test-Path -LiteralPath $shortcut)) { throw 'Missing Start menu shortcut' }
    # WScript.Shell loses characters outside the active Windows code page.
    # Ask Explorer for the Unicode target and launch the resolved program.
    $menu = (New-Object -ComObject Shell.Application).NameSpace((Split-Path $shortcut))
    $target = $menu.ParseName('DeziroSlides.lnk').GetLink.Path
    if ($target -ne $app) { throw "Shortcut points to '$target', expected '$app'" }
    if ((Get-FileHash $app).Hash -ne (Get-FileHash "build/windows-$Arch/DeziroSlides.exe").Hash) {
        throw 'The installed executable differs from the update binary'
    }
    if ((& $target --version | Out-String).Trim() -ne "DeziroSlides v$version") { throw 'Wrong app version' }
    foreach ($file in 'DeziroSlides-LICENSE.txt', 'DeziroSlides-NOTICES.txt', 'Uninstall.exe') {
        if (!(Test-Path -LiteralPath (Join-Path $dir $file))) { throw "Missing $file" }
    }
}

node packaging/baseline.mjs "windows-$Arch-setup.exe"
if ($LASTEXITCODE -ne 0) { throw 'Baseline download failed' }
$previous = (Resolve-Path ".tmp/upgrade/DeziroSlides-0.0.2-windows-$Arch-setup.exe").Path
Invoke-Installer $previous "/S /D=$dir"
if ((& $app --version | Out-String).Trim() -ne 'DeziroSlides v0.0.2') { throw 'Wrong baseline version' }
Copy-Item examples/traversal.deziro.json $project
& $app validate $project | Out-Host
if ($LASTEXITCODE -ne 0) { throw 'v0.0.2 could not open its example' }
node packaging/test-update-start.mjs "build/windows-$Arch/DeziroSlides.exe" $app
if ($LASTEXITCODE -ne 0) { throw 'First-launch or rollback check failed' }
Invoke-Installer $setup '/S'
Assert-Installed
if ((Get-FileHash "$dir/DeziroSlides-NOTICES.txt").Hash -ne (Get-FileHash THIRD_PARTY_NOTICES.txt).Hash) {
    throw 'The upgrade did not refresh app notices'
}
$output = Join-Path $env:RUNNER_TEMP 'installed demo.html'
& $app migrate $project $copy | Out-Host
if ($LASTEXITCODE -ne 0 -or (Get-Content -LiteralPath $copy -Raw | ConvertFrom-Json).schemaVersion -ne '2.0.0') {
    throw 'Save a copy from v0.0.2 failed'
}
$saved = (Get-FileHash -LiteralPath $copy).Hash
& $app validate $copy | Out-Host
if ($LASTEXITCODE -ne 0) { throw 'Cannot reopen the migrated copy' }
& $app export $copy $output | Out-Host
if ($LASTEXITCODE -ne 0 -or (Get-Item $output).Length -lt 100000) { throw 'Offline export failed' }
Invoke-Installer $setup '/S'
Assert-Installed
Invoke-Installer $uninstall '/S'
if ((Test-Path $key) -or (Test-Path $shortcut) -or (Test-Path $app) -or (Test-Path $uninstall)) {
    throw 'Incomplete uninstall'
}
if ((Get-FileHash $project).Hash -ne (Get-FileHash examples/traversal.deziro.json).Hash -or (Get-FileHash $copy).Hash -ne $saved) {
    throw 'The user project was altered'
}
# Also verify a fresh installation with no previous registry data.
$dir = Join-Path $env:RUNNER_TEMP 'Fresh installation'
$app = Join-Path $dir 'DeziroSlides.exe'
$uninstall = Join-Path $dir 'Uninstall.exe'
Invoke-Installer $setup "/S /D=$dir"
Assert-Installed
Invoke-Installer $uninstall '/S'
if ((Test-Path $key) -or (Test-Path $shortcut) -or (Test-Path $app)) { throw 'Fresh removal failed' }
Write-Output "Windows $Arch setup, v0.0.2 upgrade, migration, export and removal passed"
