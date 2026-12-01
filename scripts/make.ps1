<#
.SYNOPSIS
The Makefile's targets for Windows, run through make.cmd in the repository root.
Keep the targets here in step with the Makefile's.

.DESCRIPTION
    .\make                          list every target
    .\make check                    what CI runs
    .\make run git list $HOME\code  run the CLI from source
    .\make release-tag BUMP=patch

As with make, arguments are targets, run in order, and NAME=value settings, which
also come from environment variables of the same name; any other NAME=value is set
in the commands' environment. Everything after `run` is passed to orb.
#>

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$RootDir = Split-Path -Parent $PSScriptRoot

# NAME=value settings, as the Makefile's variables. VERSION, COMMIT and DATE are
# read from the environment by scripts\build.ps1.
$Settings = [ordered]@{
    BIN     = 'Output path for build: bin\orb.exe.'
    ARGS    = 'Arguments for run, as one string (or list them after run).'
    BUMP    = 'Release bump for release-tag: patch, minor (default) or major.'
    VERSION = 'Version to stamp into the build (default: git describe).'
    COMMIT  = 'Commit to stamp into the build (default: git rev-parse).'
    DATE    = 'Build date to stamp (default: now, UTC).'
}
$Vars = @{}
foreach ($name in $Settings.Keys) {
    $Vars[$name] = [Environment]::GetEnvironmentVariable($name)
}

$Targets = [ordered]@{}
function Add-Target {
    param([string]$Group, [string]$Name, [string]$Help, [string[]]$Deps = @(), [scriptblock]$Action = {})
    $Targets[$Name] = [pscustomobject]@{ Group = $Group; Name = $Name; Help = $Help; Deps = $Deps; Action = $Action }
}

# Thrown when a command fails; its message is reported without a stack trace.
class TaskFailure : Exception {
    TaskFailure([string]$message) : base($message) {}
}

function Format-Arg([string]$Value) {
    if ($Value -eq '' -or $Value -match '[\s"]') { return '"' + ($Value -replace '"', '\"') + '"' }
    return $Value
}

# Windows PowerShell (and pwsh before 7.3) quotes an argument holding whitespace
# without escaping its quotes or trailing backslashes, and drops an empty one.
$LegacyArgs = $PSVersionTable.PSVersion -lt [version]'7.3' -or
    ((Get-Variable PSNativeCommandArgumentPassing -ValueOnly -ErrorAction SilentlyContinue) -eq 'Legacy')

# An argument escaped so that the legacy passing above delivers it intact.
function ConvertTo-LegacyArg([string]$Value) {
    if ($Value -eq '') { return '""' }
    if ($Value -match '\s' -and $Value.Contains('"')) {
        throw [TaskFailure]::new(("Windows PowerShell can't pass an argument holding both spaces and quotes: " +
            "$Value. Install PowerShell 7 (winget install Microsoft.PowerShell), which .\make then uses."))
    }
    $sb = New-Object Text.StringBuilder
    $slashes = 0
    foreach ($c in $Value.ToCharArray()) {
        if ($c -eq [char]'\') { $slashes++; continue }
        if ($c -eq [char]'"') { [void]$sb.Append([char]'\', 2 * $slashes + 1) }
        elseif ($slashes -gt 0) { [void]$sb.Append([char]'\', $slashes) }
        $slashes = 0
        [void]$sb.Append($c)
    }
    # PowerShell wraps a value holding whitespace in quotes, after these backslashes.
    if ($slashes -gt 0) { [void]$sb.Append([char]'\', $(if ($Value -match '\s') { 2 * $slashes } else { $slashes })) }
    return $sb.ToString()
}

# Run a tool, failing the target if it is missing or fails. The exit code says
# whether it failed: Windows PowerShell would make a redirected stderr line fatal
# under 'Stop'.
function Invoke-Tool {
    param([string]$Command, [string[]]$Arguments = @())
    if (-not (Get-Command $Command -ErrorAction SilentlyContinue)) {
        throw [TaskFailure]::new("$Command not found: install it, or add it to PATH")
    }
    if ($LegacyArgs) { $Arguments = @($Arguments | ForEach-Object { ConvertTo-LegacyArg $_ }) }
    $ErrorActionPreference = 'Continue'
    & $Command @Arguments
    if ($LASTEXITCODE -ne 0) { throw [TaskFailure]::new("$Command exited with code $LASTEXITCODE") }
}

# Echo a command, as make does, then run it.
function Invoke-Step {
    param([string]$Command, [string[]]$Arguments = @())
    Write-Host (@($Command) + @($Arguments | ForEach-Object { Format-Arg $_ }) -join ' ')
    Invoke-Tool $Command $Arguments
}

# scripts\build.ps1 holds what a build is, as scripts/build.sh does for the Makefile.
function Invoke-Build([switch]$Install) {
    $buildArgs = @{ Output = Get-Bin; Install = $Install }
    Write-Host "scripts\build.ps1 -Output $(Format-Arg $buildArgs.Output)$(if ($Install) { ' -Install' })"
    & (Join-Path $PSScriptRoot 'build.ps1') @buildArgs
    if ($LASTEXITCODE -ne 0) { throw [TaskFailure]::new("scripts\build.ps1 exited with code $LASTEXITCODE") }
}

function Get-Bin {
    if ($Vars.BIN) { return $Vars.BIN }
    if ($env:OUTPUT) { return $env:OUTPUT }
    return Join-Path 'bin' "orb$(Invoke-Tool go @('env', 'GOEXE'))"
}

# Split ARGS as a shell would: a word runs until unquoted whitespace, its quotes
# are removed, so --message="v1 notes" is one word, and a leading ~ is the home
# directory, so ARGS="git list ~/code" works as with make.
function Split-Words([string]$Text) {
    if (-not $Text) { return @() }
    $words = foreach ($word in [regex]::Matches($Text, '(?:"[^"]*"|''[^'']*''|[^\s"''])+')) {
        $value = $word.Value -replace '^~(?=$|[/\\])', $HOME.Replace('$', '$$')
        $pieces = foreach ($p in [regex]::Matches($value, '"([^"]*)"|''([^'']*)''|([^"'']+)')) {
            if ($p.Groups[1].Success) { $p.Groups[1].Value }
            elseif ($p.Groups[2].Success) { $p.Groups[2].Value }
            else { $p.Groups[3].Value }
        }
        -join @($pieces)
    }
    # A quote left unmatched is an error, as in a shell, not a word split in two.
    if ([regex]::Replace($Text, '(?:"[^"]*"|''[^'']*''|[^\s"''])+', '').Trim()) {
        [Console]::Error.WriteLine("make: ARGS has an unmatched quote.")
        exit 2
    }
    return @($words)
}

# orbit's own release, whatever ORBIT_GIT_RELEASE_TAG_* or a config file say.
# `--pre=` rather than `--pre ""`: Windows PowerShell drops empty arguments.
function Get-ReleaseTagFlags {
    # A BUMP given empty reaches orb, which rejects it, as it does from make.
    $bump = if ($null -ne $Vars.BUMP) { $Vars.BUMP } else { 'minor' }
    return @('--branch', 'main', '--remote', 'origin', '--prefix', 'v', "--bump=$bump",
        '--pre=', '--push=true', '--message=')
}

$Esc = [char]27
$UseColor = -not [Console]::IsOutputRedirected -and -not $env:NO_COLOR
function Format-Color([string]$Code, [string]$Text) {
    if ($UseColor) { return "$Esc[${Code}m$Text$Esc[0m" }
    return $Text
}

function Show-Help {
    Write-Host "Usage: .\make $(Format-Color 36 '<target>') [NAME=value ...]"
    $group = $null
    foreach ($t in $Targets.Values) {
        if ($t.Group -ne $group) {
            $group = $t.Group
            Write-Host ''
            Write-Host (Format-Color 1 $group)
        }
        Write-Host ('  {0} {1}' -f (Format-Color 36 $t.Name.PadRight(20)), $t.Help)
    }
    Write-Host ''
    Write-Host (Format-Color 1 'Settings')
    foreach ($name in $Settings.Keys) {
        Write-Host ('  {0} {1}' -f (Format-Color 36 $name.PadRight(20)), $Settings[$name])
    }
    Write-Host '  Any other NAME=value is set in the environment of the commands run.'
}

Add-Target 'General' 'help' 'Show this help.' -Action { Show-Help }

Add-Target 'Build' 'build' 'Build bin\orb.exe, with the version, commit and date stamped in.' -Action {
    Invoke-Build
}
Add-Target 'Build' 'install' 'Build and go install orb into $GOBIN (or $GOPATH\bin), version stamped in.' -Action {
    Invoke-Build -Install
}
Add-Target 'Build' 'clean' 'Remove bin\ and dist\.' -Action {
    foreach ($dir in 'bin', 'dist') {
        if (Test-Path $dir) {
            Write-Host "Remove-Item -Recurse -Force $dir"
            Remove-Item -Recurse -Force $dir
        }
    }
}
Add-Target 'Build' 'tidy' 'Tidy go.mod and go.sum.' -Action { Invoke-Step go @('mod', 'tidy') }
Add-Target 'Build' 'deps-upgrade' 'Upgrade every Go module to its latest version, then tidy.' -Action {
    Invoke-Step go @('get', '-u', '-t', './...')
    Invoke-Step go @('mod', 'tidy')
}

Add-Target 'Run' 'run' 'Run the CLI from source: .\make run git list $HOME\code.' -Action {
    Invoke-Step go (@('run', './cmd/orb') + $script:RunArgs)
}
Add-Target 'Run' 'version' 'Build, then print the version stamped in.' -Deps 'build' -Action {
    $bin = Get-Bin
    Invoke-Step $(if ([IO.Path]::IsPathRooted($bin)) { $bin } else { ".\$bin" }) @('version')
}

Add-Target 'Test and check' 'check' "Run what CI runs: gofmt, go vet, the tests and the race tests." -Deps 'lint', 'test', 'test-race'
Add-Target 'Test and check' 'test' 'Run the Go tests, including the architecture rules.' -Action { Invoke-Step go @('test', './...') }
Add-Target 'Test and check' 'test-race' 'Run the Go tests with the race detector (needs gcc).' -Action {
    if ((Invoke-Tool go @('env', 'CGO_ENABLED')) -ne '1') {
        throw [TaskFailure]::new(("The race detector needs cgo, and so a C compiler (gcc) on PATH. " +
            "Install one, e.g. ``winget install BrechtSanders.WinLibs.POSIX.UCRT`` or MSYS2's mingw-w64 gcc, " +
            "and open a new terminal. ``.\make test`` runs the tests without it."))
    }
    Invoke-Step go @('test', '-race', './...')
}
Add-Target 'Test and check' 'lint' "Check gofmt and run go vet (what CI's lint step runs)." -Deps 'vet' -Action {
    Write-Host 'gofmt -l .'
    $unformatted = @(Invoke-Tool gofmt @('-l', '.'))
    if ($unformatted.Count -gt 0) {
        Write-Host 'gofmt needed:'
        $unformatted | ForEach-Object { Write-Host $_ }
        throw [TaskFailure]::new('gofmt needed. CRLF line endings count too: see .gitattributes.')
    }
}
Add-Target 'Test and check' 'vet' 'Run go vet.' -Action { Invoke-Step go @('vet', './...') }
Add-Target 'Test and check' 'fmt' 'Format the Go sources.' -Action { Invoke-Step gofmt @('-w', '.') }

Add-Target 'Release' 'release-tag-dry-run' 'Show the next release tag: .\make release-tag-dry-run BUMP=patch.' -Action {
    Invoke-Step go (@('run', './cmd/orb', 'git', 'release-tag') + (Get-ReleaseTagFlags) + @('--dry-run'))
}
Add-Target 'Release' 'release-tag' 'Create and push the next release tag from origin/main (starts a release).' -Action {
    Invoke-Step go (@('run', './cmd/orb', 'git', 'release-tag') + (Get-ReleaseTagFlags) + @('--yes'))
}
Add-Target 'Release' 'release-check' 'Validate .goreleaser.yaml.' -Action { Invoke-Step goreleaser @('check') }
Add-Target 'Release' 'release-snapshot' 'Build every release archive locally into dist\, publishing nothing.' -Action {
    Invoke-Step goreleaser @('release', '--snapshot', '--clean')
}

# Parse the command line: targets, NAME=value settings, and, after run, orb's
# arguments, among which only a setting's exact NAME=value is still a setting.
# Any other NAME=value goes into the commands' environment, as make does.
$goals = [Collections.Generic.List[string]]::new()
$runArgs = [Collections.Generic.List[string]]::new()
$extraEnv = [ordered]@{}
$afterRun = $false
foreach ($arg in @($args | ForEach-Object { [string]$_ })) {
    $isSetting = $arg -cmatch '^([A-Z_][A-Z0-9_]*)=(.*)$' -and $Settings.Contains($Matches[1])
    if ($isSetting) {
        $Vars[$Matches[1]] = $Matches[2]
    }
    elseif ($afterRun) {
        $runArgs.Add($arg)
    }
    elseif ($arg -match '^([A-Za-z_][A-Za-z0-9_]*)=(.*)$') {
        # Targets match in any case, so a setting in the wrong case is a mistake,
        # not a variable for the environment.
        if ($Settings.Contains($Matches[1])) {
            [Console]::Error.WriteLine("make: settings are upper case: $($Matches[1].ToUpperInvariant())=...")
            exit 2
        }
        $extraEnv[$Matches[1]] = $Matches[2]
    }
    elseif (-not $Targets.Contains($arg)) {
        [Console]::Error.WriteLine("make: no target $arg. Run .\make help to list them.")
        exit 2
    }
    else {
        $goals.Add($arg)
        $afterRun = $arg -eq 'run'
    }
}
$script:RunArgs = @()
if ($goals -contains 'run') {
    $script:RunArgs = @(if ($runArgs.Count -gt 0) { $runArgs } else { Split-Words $Vars.ARGS })
}
if ($goals.Count -eq 0) { $goals.Add('help') }

# Run each goal after its dependencies, and each target at most once, as make does.
$done = @{}
function Invoke-Target([string]$Name) {
    if ($done.ContainsKey($Name)) { return }
    $done[$Name] = $true
    $t = $Targets[$Name]
    foreach ($dep in $t.Deps) { Invoke-Target $dep }
    & $t.Action
}

# Run from PowerShell rather than make.cmd, the script shares the caller's session:
# its location and environment are put back afterwards.
# build.ps1 reads VERSION, COMMIT and DATE from the environment, as build.sh does.
foreach ($name in 'VERSION', 'COMMIT', 'DATE') {
    if ($Vars[$name]) { $extraEnv[$name] = $Vars[$name] }
}
$savedEnv = @{}
foreach ($name in $extraEnv.Keys) { $savedEnv[$name] = [Environment]::GetEnvironmentVariable($name) }
Push-Location $RootDir
try {
    foreach ($name in $extraEnv.Keys) { [Environment]::SetEnvironmentVariable($name, $extraEnv[$name]) }
    foreach ($goal in $goals) { Invoke-Target $goal }
}
catch [TaskFailure] {
    [Console]::Error.WriteLine((Format-Color 31 "make: $($_.Exception.Message)"))
    exit 1
}
finally {
    Pop-Location
    foreach ($name in $savedEnv.Keys) { [Environment]::SetEnvironmentVariable($name, $savedEnv[$name]) }
}
exit 0
