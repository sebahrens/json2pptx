# install.ps1 — Install json2pptx binary, Claude Code skill, and MCP config on Windows.
#
# Usage:
#   .\install.ps1                        # Install to %LOCALAPPDATA%\json2pptx
#   .\install.ps1 -Prefix "C:\tools"     # Custom install prefix
#   .\install.ps1 -SkipSkill             # Binary only, no Claude skill
#   .\install.ps1 -SkipMcp              # Skip MCP server config
#   .\install.ps1 -Template a.pptx,b.pptx   # Also install these templates (validated first)

param(
    [string]$Prefix = "$env:LOCALAPPDATA\json2pptx",
    [switch]$SkipSkill,
    [switch]$SkipMcp,
    [switch]$SkipFonts,
    [string[]]$Template = @(),
    [switch]$Help
)

if ($Help) {
    Write-Host @"
Usage: .\install.ps1 [OPTIONS]

Options:
  -Prefix DIR    Install prefix (default: %LOCALAPPDATA%\json2pptx)
  -SkipSkill     Don't install Claude Code skill
  -SkipMcp       Don't install MCP server config
  -SkipFonts     Don't install the Carlito font (also SKIP_FONTS=1)
  -Template FILES  Also install these templates (validated first)
  -Help          Show this help

Installs:
  <Prefix>\bin\json2pptx.exe                CLI binary (also serves as MCP server)
  every agent host's skills directory       Skill files (json2pptx skill install --host all)
  claude mcp add --scope user json2pptx     MCP server registration
"@
    exit 0
}

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path

Write-Host "==> json2pptx Windows installer"
Write-Host "    prefix: $Prefix"
Write-Host ""

# --- Install binary ---

Write-Host "==> Installing binary..."
$BinDir = Join-Path $Prefix "bin"
New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

$Source = Join-Path $ScriptDir "bin\json2pptx.exe"
if (-not (Test-Path $Source)) {
    Write-Host "ERROR: bin\json2pptx.exe not found in archive." -ForegroundColor Red
    exit 1
}

# Install-File replaces Dest without failing on a running executable: an MCP
# client holds json2pptx.exe open, and Windows refuses to overwrite it but does
# allow renaming it. The running file is moved aside to <Dest>.old, which the
# next install removes.
function Install-File([string]$Src, [string]$Dest) {
    $Old = "$Dest.old"
    if (Test-Path $Old) { Remove-Item $Old -Force -ErrorAction SilentlyContinue }
    try {
        Copy-Item $Src $Dest -Force -ErrorAction Stop
    } catch {
        if (-not (Test-Path $Dest)) { throw }
        Move-Item $Dest $Old -Force
        Copy-Item $Src $Dest -Force
    }
}

Install-File $Source (Join-Path $BinDir "json2pptx.exe")
Write-Host "    $BinDir\json2pptx.exe"

# Ship the wiki source and the PowerShell launcher beside it (the engine is
# installed separately).
$WikiSource = Join-Path $ScriptDir "wiki-source"
if (Test-Path $WikiSource) {
    $WikiDestination = Join-Path $Prefix "share\json2pptx"
    if (Test-Path $WikiDestination) { Remove-Item $WikiDestination -Recurse -Force }
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $WikiDestination) | Out-Null
    Copy-Item $WikiSource $WikiDestination -Recurse -Force
    $WikiLauncher = Join-Path $WikiSource "scripts\wiki.ps1"
    if (Test-Path $WikiLauncher) {
        Install-File $WikiLauncher (Join-Path $BinDir "json2pptx-wiki.ps1")
        Write-Host "    $BinDir\json2pptx-wiki.ps1"
    }
    Write-Host "    Wiki source: $WikiDestination (connect json2pptx-wiki.ps1 serve after installing an llm-wiki engine, 0.5.x or 1.x)"
}

# Where templates go is the binary's answer (`json2pptx paths`): the directory
# already in use (an existing ~\.json2pptx keeps its templates), else the
# per-OS one. An older binary falls back to the pre-resolver location.
$InstalledExe = Join-Path $BinDir "json2pptx.exe"
$TemplatesDst = $null
try {
    $TemplatesDst = (& $InstalledExe paths --kind templates --install-dir 2>$null | Select-Object -First 1)
    if ($LASTEXITCODE -ne 0) { $TemplatesDst = $null }
} catch { $TemplatesDst = $null }
if (-not $TemplatesDst) { $TemplatesDst = Join-Path $env:USERPROFILE ".json2pptx\templates" }

# --- Install templates (lean distribution) ---

$TemplateSrc = Join-Path $ScriptDir "templates"
if (Test-Path $TemplateSrc) {
    Write-Host ""
    Write-Host "==> Installing templates..."
    New-Item -ItemType Directory -Force -Path $TemplatesDst | Out-Null
    Copy-Item (Join-Path $TemplateSrc "*.pptx") $TemplatesDst -Force
    $PreviewsSrc = Join-Path $TemplateSrc "previews"
    if (Test-Path $PreviewsSrc) {
        Copy-Item $PreviewsSrc $TemplatesDst -Recurse -Force
    }
    $TemplateCount = (Get-ChildItem (Join-Path $TemplateSrc "*.pptx")).Count
    Write-Host "    $TemplatesDst ($TemplateCount templates)"
}

# Extra templates: a deployment's own .pptx, installed beside the shipped ones
# once `json2pptx validate-template` accepts it.
if ($Template.Count -gt 0) {
    Write-Host ""
    Write-Host "==> Installing extra templates..."
    New-Item -ItemType Directory -Force -Path $TemplatesDst | Out-Null
    foreach ($File in $Template) {
        if (-not (Test-Path $File -PathType Leaf)) {
            Write-Host "ERROR: template not found: $File" -ForegroundColor Red
            exit 1
        }
        & $InstalledExe validate-template $File *> $null
        if ($LASTEXITCODE -ne 0) {
            Write-Host "ERROR: $File failed 'json2pptx validate-template'; not installed." -ForegroundColor Red
            exit 1
        }
        Copy-Item $File $TemplatesDst -Force
        Write-Host "    $TemplatesDst\$(Split-Path -Leaf $File)"
    }
}

# --- Install the Carlito font ---
# Carlito is the metric-compatible clone of Calibri; without it a Calibri template
# renders in LibreOffice wider than the engine measured. The binary carries the
# faces and registers them for the current user (`json2pptx fonts --install`).
# Skip with -SkipFonts or SKIP_FONTS=1 (air-gapped or managed hosts).

if (-not $SkipFonts -and $env:SKIP_FONTS -ne "1") {
    Write-Host ""
    Write-Host "==> Checking the Carlito font..."
    & $InstalledExe fonts --check *> $null
    if ($LASTEXITCODE -eq 0) {
        Write-Host "    Carlito already installed"
    } else {
        & $InstalledExe fonts --install
        if ($LASTEXITCODE -ne 0) {
            Write-Host "    WARNING: could not install Carlito; Calibri templates may render wider than measured." -ForegroundColor Yellow
        }
    }
}

# --- Install Claude Code skill ---

if (-not $SkipSkill) {
    Write-Host ""
    Write-Host "==> Installing Claude Code skills..."

    # Clean up old skill name
    $ClaudeRoot = if ($env:CLAUDE_CONFIG_DIR) { $env:CLAUDE_CONFIG_DIR } else { Join-Path $env:USERPROFILE ".claude" }
    $OldSkillDst = Join-Path $ClaudeRoot "skills\make-slides"
    if (Test-Path $OldSkillDst) {
        Remove-Item -Recurse -Force $OldSkillDst
        Write-Host "    Removed old skill: $OldSkillDst"
    }

    # The binary installs the skills it carries (every skill, the references
    # snapshot, version stamps) into the skills directory of every agent host
    # it finds: claude, codex, agents ($env:CLAUDE_CONFIG_DIR and
    # $env:CODEX_HOME honoured).
    & $InstalledExe skill install --host all | Out-Null
    if ($LASTEXITCODE -ne 0) {
        Write-Host "ERROR: json2pptx skill install failed." -ForegroundColor Red
        exit 1
    }
    Write-Host "    Installed. Check with: json2pptx skill status"
}

# --- Install MCP config ---

if (-not $SkipMcp) {
    Write-Host ""
    Write-Host "==> Configuring MCP server..."

    # Claude Code reads user-scope MCP servers from ~/.claude.json, managed by
    # `claude mcp add --scope user` (it does not read ~/.claude/mcp.json).
    # Use forward slashes in paths for cross-platform compatibility.
    $BinaryPath = (Join-Path $BinDir "json2pptx.exe") -replace '\\', '/'
    $TemplatesPath = $TemplatesDst -replace '\\', '/'
    $McpArgs = @("mcp", "add", "--scope", "user", "json2pptx", "--", $BinaryPath, "mcp", "--templates-dir", $TemplatesPath, "--output", "./output")
    $McpManual = "claude mcp add --scope user json2pptx -- `"$BinaryPath`" mcp --templates-dir `"$TemplatesPath`" --output ./output"

    if (Get-Command claude -ErrorAction SilentlyContinue) {
        & claude mcp remove --scope user json2pptx *> $null
        & claude @McpArgs *> $null
        if ($LASTEXITCODE -eq 0) {
            Write-Host "    Registered json2pptx with Claude Code (user scope)"
        } else {
            Write-Host "    WARNING: 'claude mcp add' failed. Register manually with:" -ForegroundColor Yellow
            Write-Host "      $McpManual"
        }
    } else {
        Write-Host "    Claude Code CLI ('claude') not found on PATH. Register the server with:" -ForegroundColor Yellow
        Write-Host "      $McpManual"
    }
}

# --- Verify ---

Write-Host ""
Write-Host "==> Verifying..."
$ExePath = Join-Path $BinDir "json2pptx.exe"
try {
    $VersionOut = & $ExePath version 2>&1
    Write-Host "    $VersionOut"
} catch {
    Write-Host "    WARNING: json2pptx version check failed." -ForegroundColor Yellow
}

# --- Summary ---

Write-Host ""
Write-Host "==> Done!" -ForegroundColor Green
Write-Host ""
Write-Host "  Binary:    $BinDir\json2pptx.exe"
if (Test-Path (Join-Path $ScriptDir "templates")) {
    Write-Host "  Templates: $TemplatesDst\"
}
if (-not $SkipSkill) {
    Write-Host "  Skills:    every agent host's skills directory (json2pptx skill status)"
}
if (-not $SkipMcp) {
    Write-Host "  MCP:       json2pptx (Claude Code user scope; see: claude mcp get json2pptx)"
}

# PATH warning
$CurrentPath = [Environment]::GetEnvironmentVariable("PATH", "User")
if ($CurrentPath -notlike "*$BinDir*") {
    Write-Host ""
    Write-Host "NOTE: $BinDir is not in your PATH." -ForegroundColor Yellow
    Write-Host "      To add it permanently, run:"
    Write-Host ""
    Write-Host "    [Environment]::SetEnvironmentVariable('PATH', `"$BinDir;`$env:PATH`", 'User')"
    Write-Host ""
    Write-Host "      Then restart your terminal."
}
