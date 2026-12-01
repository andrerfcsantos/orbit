<#
.SYNOPSIS
Build the orb binary, with its version stamped in. The PowerShell twin of
scripts/build.sh: keep the two in step.

.DESCRIPTION
Usage: scripts\build.ps1 [-Output PATH] [-Install] [-- extra go build args...]

  -Install           Also `go install` the binary into $(go env GOBIN), or
                     $(go env GOPATH)\bin.
  -Output, -o PATH   Output path, relative to the repository root. Defaults to
                     $env:OUTPUT, else bin\orb.exe (bin/orb elsewhere).

Extra go build args go after --, so that PowerShell doesn't take -v for -Verbose.
VERSION, COMMIT and DATE override what is stamped; otherwise they come from git.
#>
[CmdletBinding(PositionalBinding = $false)]
param(
    [Alias('o')]
    [string]$Output,
    [switch]$Install,
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$GoBuildArgs = @()
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Invoke-Native {
    param([string]$Command, [string[]]$Arguments)
    # The exit code says whether it failed: Windows PowerShell would make a
    # redirected stderr line fatal under 'Stop'.
    $ErrorActionPreference = 'Continue'
    & $Command @Arguments
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

# The first line git prints, or $Fallback when git is missing or fails (outside a
# repository, or with no commits yet).
function Get-GitValue {
    param([string[]]$GitArgs, [string]$Fallback)
    if (-not (Get-Command git -ErrorAction SilentlyContinue)) { return $Fallback }
    # Windows PowerShell turns a native command's stderr into an error, which
    # 'Stop' would make fatal.
    $ErrorActionPreference = 'Continue'
    $out = @(& git @GitArgs 2>$null)
    if ($LASTEXITCODE -ne 0 -or $out.Count -eq 0) { return $Fallback }
    return "$($out[0])".Trim()
}

# The caller's location is restored, as build.sh's cd ends with its subshell.
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $exe = (& go env GOEXE)
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    if (-not $Output) { $Output = if ($env:OUTPUT) { $env:OUTPUT } else { Join-Path 'bin' "orb$exe" } }

    # Build metadata stamped into the binary, so `orb version` can say which commit
    # it was built from.
    $version = if ($env:VERSION) { $env:VERSION } else { Get-GitValue @('describe', '--tags', '--always', '--dirty') 'dev' }
    $commit = if ($env:COMMIT) { $env:COMMIT } else { Get-GitValue @('rev-parse', '--short', 'HEAD') 'none' }
    $date = if ($env:DATE) { $env:DATE } else {
        [DateTime]::UtcNow.ToString("yyyy-MM-dd'T'HH:mm:ss'Z'", [Globalization.CultureInfo]::InvariantCulture)
    }

    $ldflags = "-s -w -X main.version=$version -X main.commit=$commit -X main.date=$date"

    Write-Host "==> building $Output (version=$version commit=$commit)"
    $outputDir = Split-Path -Parent $Output
    if ($outputDir) { New-Item -ItemType Directory -Force -Path $outputDir | Out-Null }
    Invoke-Native go (@('build', '-trimpath', '-ldflags', $ldflags, '-o', $Output) + $GoBuildArgs + @('./cmd/orb'))
    Write-Host "==> built $Output"

    if ($Install) {
        Invoke-Native go @('install', '-trimpath', '-ldflags', $ldflags, './cmd/orb')
        $binDir = (& go env GOBIN)
        if (-not $binDir) { $binDir = Join-Path ((& go env GOPATH) -split [IO.Path]::PathSeparator)[0] 'bin' }
        Write-Host "==> installed $(Join-Path $binDir "orb$exe")"
    }
}
finally {
    Pop-Location
}
