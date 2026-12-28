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

$types = @(@('dzs', 'Presentation', 2), @('dzst', 'Template', 3), @('dzss', 'Scene', 4))
$classes = 'HKCU:\Software\Classes'
$thumb = '{852C1E8D-66B2-48D3-9499-F0FFF11395F8}'
$shell = 'ShellEx\{E357FCCD-A995-4576-B01F-234630154E96}'
$foreign = 'Example.Foreign.Reader'
$changedScene = $false
# Resolve the same file association the shell will use for a double click.
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
public static class SlideAssociation {
    [DllImport("shlwapi.dll", CharSet=CharSet.Unicode, ExactSpelling=true)]
    private static extern int AssocQueryStringW(uint flags, uint kind, string ext,
        string verb, StringBuilder result, ref uint length);
    public static string Executable(string ext) {
        uint length = 32768;
        var path = new StringBuilder((int)length);
        int hr = AssocQueryStringW(0, 2, ext, "open", path, ref length);
        Marshal.ThrowExceptionForHR(hr);
        return path.ToString();
    }
}
'@
if (Test-Path "$classes\.dzst") { throw 'Use an unregistered test type' }
New-Item "$classes\.dzst" -Value $foreign | Out-Null
New-Item "$classes\.dzst\OpenWithProgids" | Out-Null
New-ItemProperty "$classes\.dzst\OpenWithProgids" -Name $foreign -Value '' | Out-Null

function Assert-Associations([bool]$Installed) {
    if ((Get-Item "$classes\.dzst").GetValue('') -ne $foreign -or
        $foreign -notin (Get-Item "$classes\.dzst\OpenWithProgids").GetValueNames()) {
        throw 'An existing association was changed'
    }
    foreach ($type in $types) {
        $ext, $kind, $icon = $type
        $id = "DeziroSlides.$kind.1"
        $choices = Get-Item "$classes\.$ext\OpenWithProgids" -ErrorAction SilentlyContinue
        if ((Test-Path "$classes\$id") -ne $Installed -or
            [bool]($choices -and $id -in $choices.GetValueNames()) -ne $Installed) {
            throw "Incorrect $id registration"
        }
        if ($ext -ne 'dzst') {
            $base = Get-Item -LiteralPath "$classes\.$ext" -ErrorAction SilentlyContinue
            $default = if ($base) { $base.GetValue('') }
            if ($ext -eq 'dzss' -and $changedScene) {
                if ($default -ne $foreign) { throw 'Uninstall removed a later choice' }
            } elseif ($Installed) {
                if ($default -ne $id -or [SlideAssociation]::Executable(".$ext") -ne $app) {
                    throw "Shell did not associate .$ext with the installed application"
                }
            } elseif ($default -eq $id) {
                throw "Uninstall left a stale .$ext fallback"
            }
        }
        if (!$Installed) { continue }
        $command = (Get-Item "$classes\$id\shell\open\command").GetValue('')
        if ($command -ne ('"' + $app + '" "%1"') -or
            (Get-Item "$classes\$id\DefaultIcon").GetValue('') -ne ('"' + $app + '",-' + $icon) -or
            (Get-Item "$classes\$id\$shell").GetValue('') -ne $thumb -or
            (Get-Item 'HKCU:\Software\DeziroSlides\Capabilities\FileAssociations').GetValue(".$ext") -ne $id) {
            throw "Incorrect $id command, icon or provider"
        }
        $example = Join-Path $dir "我的 演示.$ext"
        if (!(Test-Path -LiteralPath $example)) { Copy-Item "examples/dzs/minimal.$ext" $example }
        & $app validate $example --full | Out-Host
        if ($LASTEXITCODE -ne 0) { throw "Invalid $kind" }
        $dll = Join-Path $dir 'DeziroSlides-Thumbnail.dll'
        if ((Get-Item "$classes\CLSID\$thumb\InprocServer32").GetValue('') -ne $dll -or
            (Get-FileHash $dll).Hash -ne (Get-FileHash "build/windows-$Arch/DeziroSlides-Thumbnail.dll").Hash) {
            throw 'Wrong thumbnail provider'
        }
        & "build/windows-$Arch/check-thumbnail.exe" $dll $example | Out-Host
        if ($LASTEXITCODE -ne 0) { throw "Cannot render $kind cover" }
    }
    if (!$Installed -and ((Test-Path "$classes\CLSID\$thumb") -or (Test-Path "$dir\DeziroSlides-Thumbnail.dll"))) {
        throw 'Thumbnail provider left behind'
    }
}

function Assert-ShellOpen([string]$Document) {
    # Exercise the default Windows verb, including the document directory
    # Explorer passes as the initial working directory. Check the editor's
    # receipt, since a correct association can still launch a crashing app.
    $profileDir = Join-Path $env:RUNNER_TEMP 'shell-open'
    $config = Join-Path $profileDir 'DeziroSlides'
    [void][IO.Directory]::CreateDirectory($config)
    [IO.File]::WriteAllText("$config\settings.json", '{"auto":false}')
    $recent = Join-Path $config 'recent.json'
    $savedEnv = $env:APPDATA, $env:LOCALAPPDATA
    $child = $null
    try {
        $env:APPDATA = $profileDir
        $env:LOCALAPPDATA = Join-Path $profileDir 'local'
        $start = [Diagnostics.ProcessStartInfo]::new()
        $start.UseShellExecute = $true
        $start.FileName = $Document
        $start.WorkingDirectory = [IO.Path]::GetDirectoryName($Document)
        $start.WindowStyle = [Diagnostics.ProcessWindowStyle]::Hidden
        $child = [Diagnostics.Process]::Start($start)
        if (!$child -or $child.Path -ne $app) { throw 'Default open did not launch the installed editor' }
        $deadline = [DateTime]::UtcNow.AddSeconds(30)
        while (!(Test-Path -LiteralPath $recent)) {
            if ($child.WaitForExit(100)) { throw "Default open exited early with code $($child.ExitCode)" }
            if ([DateTime]::UtcNow -gt $deadline) { throw 'Default open timed out' }
        }
        $files = @(Get-Content -LiteralPath $recent -Raw | ConvertFrom-Json)
        if ($files[0] -ne $Document) { throw 'The editor opened a different file' }
        Write-Output 'Windows shell opened the DZS from its Unicode directory'
    } finally {
        $env:APPDATA, $env:LOCALAPPDATA = $savedEnv
        if ($child) {
            if (!$child.HasExited -and $child.Path -eq $app) {
                $child.Kill()
                $child.WaitForExit()
            }
            $child.Dispose()
        }
    }
}

function Invoke-Installer([string]$File, [string]$Options) {
    $process = Start-Process -FilePath $File -ArgumentList $Options -Wait -WindowStyle Hidden -PassThru
    if ($process.ExitCode -ne 0) { throw "$File failed with code $($process.ExitCode)" }
}

function Assert-Console([bool]$Installed) {
    $bin = Join-Path $dir 'bin'
    if (Test-Path -LiteralPath (Join-Path $bin 'deziroslides.exe')) { throw 'Legacy CLI was not removed' }
    $console = Join-Path $bin 'dzs.exe'
    $entries = [Environment]::GetEnvironmentVariable('Path','User') -split ';'
    if (@($entries | Where-Object { $_ -eq $bin }).Count -ne [int]$Installed -or
        (Test-Path -LiteralPath $console) -ne $Installed) { throw 'Wrong CLI or user PATH registration' }
    if (!$Installed) { return }
    if ((Get-FileHash $console).Hash -ne (Get-FileHash "build/windows-$Arch/bin/dzs.exe").Hash) {
        throw 'Wrong console executable'
    }
    $saved = $env:Path
    try {
        $env:Path = $saved + ';' + ($entries -join ';')
        if ((Get-Command dzs -CommandType Application | Select-Object -First 1).Source -ne $console) {
            throw 'CLI cannot be resolved from PATH'
        }
        if ((dzs --version) -ne "DeziroSlides v$version") { throw 'Wrong CLI version' }
        if ((dzs --help | Out-String) -match 'mcp_servers.deziroslides') { throw 'MCP configuration leaked into top-level help' }
        if ((dzs mcp --help | Out-String) -notmatch 'mcp_servers.deziroslides') { throw 'Missing MCP help' }
        $skill = dzs --skill-path
        if ($skill -ne "$bin\resources\skills\deziro-assembly-animator\SKILL.md") { throw "Unstable skill path: $skill" }
        if (!(Test-Path -LiteralPath $skill -PathType Leaf)) { throw 'Missing bundled skill' }
        $result = dzs validate "$dir\我的 演示.dzs" --full --json | ConvertFrom-Json
        if (!$result.ok -or $LASTEXITCODE -ne 0) { throw 'CLI invocation failed' }
    } finally {
        $env:Path = $saved
    }
}

function Assert-Installed {
    Assert-Associations $true
    Assert-Console $true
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
node packaging/baseline.mjs "windows-$Arch-setup.exe" 0.1.0
if ($LASTEXITCODE -ne 0) { throw 'v0.1.0 download failed' }
$previous = (Resolve-Path ".tmp/upgrade/DeziroSlides-0.1.0-windows-$Arch-setup.exe").Path
Invoke-Installer $previous '/S'
if ((& $app --version | Out-String).Trim() -ne 'DeziroSlides v0.1.0') { throw 'v0.1.0 upgrade failed' }
node packaging/test-update-start.mjs "build/windows-$Arch/DeziroSlides.exe" $app 0.1.0
if ($LASTEXITCODE -ne 0) { throw 'v0.1.0 update check failed' }
node packaging/baseline.mjs "windows-$Arch-setup.exe" 0.1.1
if ($LASTEXITCODE -ne 0) { throw 'v0.1.1 download failed' }
$previous = (Resolve-Path ".tmp/upgrade/DeziroSlides-0.1.1-windows-$Arch-setup.exe").Path
Invoke-Installer $previous '/S'
if ((& $app --version | Out-String).Trim() -ne 'DeziroSlides v0.1.1') { throw 'v0.1.1 upgrade failed' }
$originalDeck = Join-Path $dir 'prior.dzs'
& $app convert $project $originalDeck --no-previews | Out-Host
if ($LASTEXITCODE -ne 0) { throw 'Could not create a v0.1.1 document' }
$originalHash = (Get-FileHash -LiteralPath $originalDeck).Hash
node packaging/test-update-start.mjs "build/windows-$Arch/DeziroSlides.exe" $app 0.1.1
if ($LASTEXITCODE -ne 0) { throw 'v0.1.1 update check failed' }
foreach ($prior in '0.2.0', '0.2.1', '0.2.2', '0.2.3', '0.2.4', '0.2.5', '0.2.6', '0.2.7', '0.2.8', '0.3.0', '0.3.1', '0.3.2', '0.3.3', '0.3.4', '0.3.5', '0.3.6', '0.3.7', '0.4.0', '0.4.1', '0.4.2', '0.4.3', '0.4.4', '0.4.5', '0.4.6', '0.4.7', '0.4.8', '0.4.9', '0.4.10', '0.4.11', '0.4.12', '0.4.13', '0.4.14', '0.4.15', '0.4.16', '0.4.17', '0.4.18', '0.4.19') {
    node packaging/baseline.mjs "windows-$Arch-setup.exe" $prior
    if ($LASTEXITCODE -ne 0) { throw "v$prior download failed" }
    $previous = (Resolve-Path ".tmp/upgrade/DeziroSlides-$prior-windows-$Arch-setup.exe").Path
    Invoke-Installer $previous '/S'
    if ((& $app --version | Out-String).Trim() -ne "DeziroSlides v$prior") { throw "v$prior upgrade failed" }
    $cliArgs = @()
    if (Test-Path "$dir\bin\dzs.exe") { $cliArgs = @(Join-Path $dir 'bin\dzs.exe') }
    node packaging/test-update-start.mjs "build/windows-$Arch/DeziroSlides.exe" $app $prior @cliArgs
    if ($LASTEXITCODE -ne 0) { throw "v$prior update check failed" }
}
Invoke-Installer $setup '/S'
Assert-Installed
& $app validate $originalDeck --full | Out-Host
if ($LASTEXITCODE -ne 0 -or $originalHash -ne (Get-FileHash -LiteralPath $originalDeck).Hash) {
    throw 'The upgrade changed or failed to read the previous DZS'
}
# Recreate the missing base association from the older installer. A binary-only
# update must fill it on first launch, without ever re-running setup.
Remove-ItemProperty -LiteralPath $key -Name FileAssociationVersion
$legacy = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Software\Classes\.dzs', $true)
try { $legacy.DeleteValue('') } finally { $legacy.Dispose() }
node packaging/test-open.mjs $app
if ($LASTEXITCODE -ne 0) { throw 'Installed shortcut file arguments failed' }
Assert-Associations $true
Assert-ShellOpen "$dir\我的 演示.dzs"
if ((Get-FileHash "$dir/DeziroSlides-NOTICES.txt").Hash -ne (Get-FileHash THIRD_PARTY_NOTICES.txt).Hash) {
    throw 'The upgrade did not refresh app notices'
}
$output = Join-Path $env:RUNNER_TEMP 'installed demo.html'
& $app migrate $project $copy | Out-Host
if ($LASTEXITCODE -ne 0 -or (Get-Content -LiteralPath $copy -Raw | ConvertFrom-Json).schemaVersion -ne '2.0.0') {
    throw 'Save a copy from v0.0.2 failed'
}
$nested = Join-Path $env:RUNNER_TEMP (('中文 目录\' * 46) + '工程')
[void][IO.Directory]::CreateDirectory($nested)
$longPath = Join-Path $nested '动画 演示.dzs'
& $app convert $copy $longPath --no-previews | Out-Host
if ($LASTEXITCODE -ne 0) { throw 'Long-path write failed' }
& $app validate $longPath --full | Out-Host
if ($LASTEXITCODE -ne 0) { throw 'Long-path open failed' }
$saved = (Get-FileHash -LiteralPath $copy).Hash
& $app validate $copy | Out-Host
if ($LASTEXITCODE -ne 0) { throw 'Cannot reopen the migrated copy' }
& $app export $copy $output | Out-Host
if ($LASTEXITCODE -ne 0 -or (Get-Item $output).Length -lt 100000) { throw 'Offline export failed' }
Invoke-Installer $setup '/S'
Assert-Installed
Invoke-Installer $uninstall '/S'
Assert-Associations $false
Assert-Console $false
foreach ($type in $types) {
    $ext = $type[0]
    if ((Get-FileHash "$dir\我的 演示.$ext").Hash -ne (Get-FileHash "examples/dzs/minimal.$ext").Hash) {
        throw 'The user document was altered'
    }
}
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
# A later third-party registration must survive repair and removal.
$changedScene = $true
[Microsoft.Win32.Registry]::SetValue('HKEY_CURRENT_USER\Software\Classes\.dzss', '', $foreign)
Invoke-Installer $setup '/S'
Assert-Installed
Invoke-Installer $uninstall '/S'
Assert-Associations $false
Assert-Console $false
foreach ($type in $types) {
    $ext = $type[0]
    if ((Get-FileHash "$dir\我的 演示.$ext").Hash -ne (Get-FileHash "examples/dzs/minimal.$ext").Hash) {
        throw 'The user document was altered'
    }
}
if ((Test-Path $key) -or (Test-Path $shortcut) -or (Test-Path $app)) { throw 'Fresh removal failed' }
Write-Output "Windows $Arch setup, v0.0.2, v0.1.0, v0.1.1, v0.2.0, v0.2.1, v0.2.2, v0.2.3, v0.2.4, v0.2.5, v0.2.6, v0.2.7, v0.2.8, v0.3.0, v0.3.1, v0.3.2, v0.3.3, v0.3.4, v0.3.5, v0.3.6, v0.3.7, v0.4.0, v0.4.1, v0.4.2, v0.4.3, v0.4.4, v0.4.5, v0.4.6, v0.4.7, v0.4.8, v0.4.9, v0.4.10, v0.4.11, v0.4.12, v0.4.13, v0.4.14, v0.4.15, v0.4.16, v0.4.17, v0.4.18 and v0.4.19 upgrades, migration, export and removal passed"
