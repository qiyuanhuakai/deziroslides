# PowerShell 7 on Windows. Build the supplied executable with -tags=e2e.
# Run from the repository root with the machine plugged in.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string] $Executable,
    [ValidateSet("pages", "linked", "steps")][string[]] $Tests = @("pages", "linked", "steps"),
    [string] $Directory = ".tmp\benchmark",
    [string] $Browser = "msedge"
)
$ErrorActionPreference = "Stop"
$exe = (Resolve-Path -LiteralPath $Executable).Path
$root = [IO.Directory]::CreateDirectory($Directory).FullName
$node = (Get-Command node.exe).Source
# Sample only descendants of the node test controller, including the web
# renderer and GPU processes. Shared pages can occur in multiple working sets.
function Measure-RendererTree([int] $ParentId) {
    $tree = Get-CimInstance -ClassName Win32_Process -Property ProcessId,ParentProcessId,WorkingSetSize,PrivatePageCount -Filter "Name='msedge.exe' OR Name='chrome.exe' OR Name='msedgewebview2.exe' OR Name='headless_shell.exe' OR Name='chrome-headless-shell.exe' OR Name='$([IO.Path]::GetFileName($exe).Replace("'","''"))'"
    $ids = [Collections.Generic.HashSet[uint32]]::new()
    [void] $ids.Add($ParentId)
    $rss = $privateBytes = 0L
    do {
        $size = $ids.Count
        foreach ($row in $tree) {
            if ($ids.Contains($row.ParentProcessId) -and $ids.Add($row.ProcessId)) {
                $rss += [long]$row.WorkingSetSize
                $privateBytes += [long]$row.PrivatePageCount
            }
        }
    } while ($size -lt $ids.Count)
    return @{ WorkingSet=$rss; Private=$privateBytes; Processes=$ids.Count-1 }
}
$old = @{}
$vars = @{
    BENCH_OUT=$root
    BENCH_BROWSER=$Browser
    BENCH_MS=30000
    WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS="--force-device-scale-factor=1 --enable-precise-memory-info"
    APPDATA=[IO.Directory]::CreateDirectory((Join-Path $root "settings")).FullName
}
try {
    foreach ($n in $vars.Keys) {
        $old[$n] = [Environment]::GetEnvironmentVariable($n)
        [Environment]::SetEnvironmentVariable($n,$vars[$n])
    }
    foreach ($test in $Tests) {
        $params = if ($test -eq "steps") { @("frontend/tests/benchmark.mjs", ('"'+$exe+'"'), '3') } else { @("frontend/tests/benchmark-book.mjs", ('"'+$exe+'"'), $test) }
        $stdout = Join-Path $root "$test.log"
        $stderr = Join-Path $root "$test.error.log"
        $process = Start-Process -FilePath $node -ArgumentList $params -WindowStyle Hidden -PassThru -RedirectStandardOutput $stdout -RedirectStandardError $stderr
        $watch = [Diagnostics.Stopwatch]::StartNew()
        $peak = @{workingSetBytes=0L; privateBytes=0L; samples=0; maxProcesses=0; maxIntervalMs=0L}
        $last = 0L
        while (!$process.WaitForExit(400)) {
            $sample = Measure-RendererTree $process.Id
            if ($sample.Processes -eq 0) { continue }
            $now = $watch.ElapsedMilliseconds
            if ($last -gt 0) { $peak.maxIntervalMs = [Math]::Max($peak.maxIntervalMs,$now - $last) }
            $last = $now
            $peak.samples++
            $peak.maxProcesses = [Math]::Max($peak.maxProcesses,$sample.Processes)
            $peak.workingSetBytes = [Math]::Max($peak.workingSetBytes,[long]$sample.WorkingSet)
            $peak.privateBytes = [Math]::Max($peak.privateBytes,[long]$sample.Private)
        }
        $process.WaitForExit()
        Get-Content -LiteralPath $stdout
        if ($process.ExitCode -ne 0) {
            Get-Content -LiteralPath $stderr
            throw "$test benchmark failed ($($process.ExitCode))"
        }
        if ($peak.samples -lt 1) { throw "No process samples for $test" }
        $peak | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $root "$test.memory.json") -Encoding utf8
    }
} finally {
    foreach ($n in $old.Keys) { [Environment]::SetEnvironmentVariable($n,$old[$n]) }
}
