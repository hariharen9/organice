<#
.SYNOPSIS
    Installs Organice from source, sets up binary in user directory, and adds to PATH.

.DESCRIPTION
    Builds the Organice binary from source using Go, installs it into a dedicated
    user directory, configures PATH environment variables (Windows, macOS, Linux),
    and sets up default configuration if needed.

.PARAMETER Version
    Optional version string to embed in the binary (default: Git tag/commit or "v2.0.0").

.PARAMETER InstallDir
    Custom installation directory. Default is $HOME\.organice\bin on Windows
    or $HOME/.local/bin on Unix/macOS.

.PARAMETER Force
    Overwrite existing binary and configuration without prompting.

.PARAMETER SkipConfig
    Do not generate default global configuration.

.PARAMETER Uninstall
    Remove the installed Organice binary and optionally remove it from PATH.

.EXAMPLE
    .\install.ps1

.EXAMPLE
    .\install.ps1 -InstallDir "C:\Tools\organice"

.EXAMPLE
    .\install.ps1 -Uninstall
#>

[CmdletBinding(DefaultParameterSetName = "Install")]
param(
    [Parameter(ParameterSetName = "Install")]
    [string]$Version = "",

    [Parameter(ParameterSetName = "Install")]
    [string]$InstallDir = "",

    [Parameter(ParameterSetName = "Install")]
    [switch]$Force,

    [Parameter(ParameterSetName = "Install")]
    [switch]$SkipConfig,

    [Parameter(ParameterSetName = "Uninstall")]
    [switch]$Uninstall
)

$ErrorActionPreference = "Stop"

# --- Styling Helpers ---
function Write-Header {
    param([string]$Message)
    Write-Host "`n=== $Message ===" -ForegroundColor Cyan
}

function Write-Success {
    param([string]$Message)
    Write-Host "  [+] $Message" -ForegroundColor Green
}

function Write-Info {
    param([string]$Message)
    Write-Host "  [i] $Message" -ForegroundColor DarkCyan
}

function Write-Warn {
    param([string]$Message)
    Write-Host "  [!] $Message" -ForegroundColor Yellow
}

function Write-Err {
    param([string]$Message)
    Write-Host "  [x] $Message" -ForegroundColor Red
}

# --- Detect Operating System ---
$IsWin = $true
if ($PSVersionTable.PSVersion.Major -ge 6) {
    $IsWin = $IsWindows
} else {
    $IsWin = [System.Environment]::OSVersion.Platform -match "Win"
}

$BinaryName = if ($IsWin) { "organice.exe" } else { "organice" }

# Determine default install directory
if (-not $InstallDir) {
    if ($IsWin) {
        $InstallDir = Join-Path $HOME ".organice\bin"
    } else {
        $InstallDir = Join-Path $HOME ".local/bin"
    }
}

# --- Uninstall Flow ---
if ($Uninstall) {
    Write-Header "Uninstalling Organice"
    $targetBin = Join-Path $InstallDir $BinaryName

    if (Test-Path $targetBin) {
        Remove-Item -Path $targetBin -Force
        Write-Success "Removed binary: $targetBin"
    } else {
        Write-Info "Binary not found at: $targetBin"
    }

    if ($IsWin) {
        try {
            $userPath = [System.Environment]::GetEnvironmentVariable("Path", [System.EnvironmentVariableTarget]::User)
            if ($userPath) {
                $paths = $userPath -split ';' | Where-Object { $_ -and (Resolve-Path -Path $_ -ErrorAction SilentlyContinue).Path -ne (Resolve-Path -Path $InstallDir -ErrorAction SilentlyContinue).Path -and $_.TrimEnd('\') -ne $InstallDir.TrimEnd('\') }
                $newPath = $paths -join ';'
                [System.Environment]::SetEnvironmentVariable("Path", $newPath, [System.EnvironmentVariableTarget]::User)
                Write-Success "Cleaned up PATH environment variable."
            }
        } catch {
            Write-Warn "Could not update User PATH automatically: $_"
        }
    }

    Write-Success "Organice uninstalled successfully."
    return
}

# --- Banner ---
Write-Host @"

  ╔═══════════════════════════════════════════╗
  ║    ⚡  O R G A N I C E   I N S T A L L    ║
  ║      Smart File Organizer with AI         ║
  ╚═══════════════════════════════════════════╝

"@ -ForegroundColor Cyan

Write-Header "Checking Prerequisites"

# 1. Check Go compiler
$goCmd = Get-Command "go" -ErrorAction SilentlyContinue
if (-not $goCmd) {
    Write-Err "Go compiler ('go') was not found in PATH."
    Write-Info "Please install Go (version 1.21 or later) from: https://go.dev/dl/"
    exit 1
}

$goVersionOutput = & go version
Write-Success "Found Go: $goVersionOutput"

# 2. Determine source root
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
if (-not $scriptDir) { $scriptDir = Get-Location }

$mainSrc = Join-Path $scriptDir "cmd\organice\main.go"
if (-not (Test-Path $mainSrc)) {
    $mainSrc = Join-Path $scriptDir "cmd/organice/main.go"
}

if (-not (Test-Path $mainSrc)) {
    Write-Err "Source entrypoint not found at: $mainSrc"
    Write-Info "Ensure this script is run from the root of the organice repository."
    exit 1
}

# 3. Determine version
if (-not $Version) {
    $gitCmd = Get-Command "git" -ErrorAction SilentlyContinue
    if ($gitCmd -and (Test-Path (Join-Path $scriptDir ".git"))) {
        try {
            $gitTag = & git describe --tags --always 2>$null
            if ($gitTag) { $Version = $gitTag.Trim() }
        } catch { }
    }
    if (-not $Version) {
        $Version = "v2.0.0"
    }
}
Write-Info "Build Version: $Version"

# 4. Build binary
Write-Header "Compiling Binary from Source"
$tempBuildDir = Join-Path ([System.IO.Path]::GetTempPath()) "organice-build-$([System.Guid]::NewGuid().ToString('N'))"
New-Item -ItemType Directory -Path $tempBuildDir -Force | Out-Null
$tempBinPath = Join-Path $tempBuildDir $BinaryName

$ldflags = "-s -w -X main.version=$Version"

try {
    Write-Info "Running: go build -ldflags '$ldflags' -o '$tempBinPath' ./cmd/organice"
    Push-Location $scriptDir
    & go build -ldflags $ldflags -o $tempBinPath ./cmd/organice
    Pop-Location
} catch {
    Pop-Location
    Write-Err "Build failed: $_"
    Remove-Item -Path $tempBuildDir -Recurse -Force -ErrorAction SilentlyContinue
    exit 1
}

if (-not (Test-Path $tempBinPath)) {
    Write-Err "Build failed to generate binary."
    Remove-Item -Path $tempBuildDir -Recurse -Force -ErrorAction SilentlyContinue
    exit 1
}

Write-Success "Compiled binary successfully."

# 5. Install binary to target directory
Write-Header "Installing to Destination"

if (-not (Test-Path $InstallDir)) {
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Write-Success "Created directory: $InstallDir"
}

$destinationBin = Join-Path $InstallDir $BinaryName
Copy-Item -Path $tempBinPath -Destination $destinationBin -Force
Remove-Item -Path $tempBuildDir -Recurse -Force -ErrorAction SilentlyContinue

# Set executable permission on Unix
if (-not $IsWin) {
    try {
        & chmod +x $destinationBin
    } catch { }
}

Write-Success "Installed binary: $destinationBin"

# 6. Configure PATH
Write-Header "Configuring Environment PATH"

$pathUpdated = $false

if ($IsWin) {
    try {
        $userPath = [System.Environment]::GetEnvironmentVariable("Path", [System.EnvironmentVariableTarget]::User)
        if (-not $userPath) { $userPath = "" }

        $normInstallDir = $InstallDir.TrimEnd('\')
        $pathList = ($userPath -split ';') | Where-Object { $_ } | ForEach-Object { $_.TrimEnd('\') }

        $alreadyInPath = $false
        foreach ($p in $pathList) {
            if ($p -eq $normInstallDir) {
                $alreadyInPath = $true
                break
            }
        }

        if (-not $alreadyInPath) {
            $newPath = if ($userPath) { "$userPath;$InstallDir" } else { $InstallDir }
            [System.Environment]::SetEnvironmentVariable("Path", $newPath, [System.EnvironmentVariableTarget]::User)
            Write-Success "Added '$InstallDir' to User PATH environment variable."
            $pathUpdated = $true
        } else {
            Write-Info "'$InstallDir' is already present in User PATH."
        }

        # Update current process PATH immediately
        if ($env:PATH -split ';' -notcontains $InstallDir) {
            $env:PATH = "$InstallDir;$env:PATH"
        }
    } catch {
        Write-Warn "Could not update User PATH automatically: $_"
        Write-Info "Please manually add '$InstallDir' to your PATH."
    }
} else {
    # Unix shell configuration (bash, zsh)
    $homeDir = [System.Environment]::GetFolderPath("UserProfile")
    $shellRcFiles = @(
        (Join-Path $homeDir ".zshrc"),
        (Join-Path $homeDir ".bashrc"),
        (Join-Path $homeDir ".profile")
    )

    $exportLine = "export PATH=`"${InstallDir}:`$PATH`""
    $foundRc = $false

    foreach ($rc in $shellRcFiles) {
        if (Test-Path $rc) {
            $foundRc = $true
            $content = Get-Content $rc -Raw -ErrorAction SilentlyContinue
            if ($content -notmatch [regex]::Escape($InstallDir)) {
                Add-Content -Path $rc -Value "`n# Added by Organice Installer`n$exportLine"
                Write-Success "Added to $rc"
                $pathUpdated = $true
            } else {
                Write-Info "Already configured in $rc"
            }
        }
    }

    if (-not $foundRc) {
        $profilePath = Join-Path $homeDir ".profile"
        Set-Content -Path $profilePath -Value "`n# Added by Organice Installer`n$exportLine"
        Write-Success "Created $profilePath with PATH configuration."
        $pathUpdated = $true
    }

    # Update current session PATH
    if ($env:PATH -split ':' -notcontains $InstallDir) {
        $env:PATH = "${InstallDir}:$($env:PATH)"
    }
}

# 7. Setup Default Configuration if needed
if (-not $SkipConfig) {
    $configDir = if ($IsWin) {
        Join-Path $HOME ".config\organice"
    } else {
        Join-Path $HOME ".config/organice"
    }
    $targetConfigFile = Join-Path $configDir "config.yaml"
    $exampleConfigFile = Join-Path $scriptDir ".organice.yaml.example"

    if (-not (Test-Path $targetConfigFile) -and (Test-Path $exampleConfigFile)) {
        New-Item -ItemType Directory -Path $configDir -Force | Out-Null
        Copy-Item -Path $exampleConfigFile -Destination $targetConfigFile
        Write-Success "Created default configuration at: $targetConfigFile"
    }
}

# 8. Verify Installation
Write-Header "Verifying Installation"

try {
    $testOutput = & $destinationBin --version
    Write-Success "Verified executable: $testOutput"
} catch {
    Write-Warn "Binary installed, but execution test failed: $_"
}

# --- Done ---
Write-Host @"

  ✨ Installation Complete! ✨

  Run anywhere from your terminal:
    organice run ~/Downloads --dry-run
    organice run ~/Downloads --move
    organice sessions
    organice undo

"@ -ForegroundColor Green

if ($pathUpdated -and $IsWin) {
    Write-Info "Note: Existing open terminal windows may need to be restarted to reload the new PATH."
}
