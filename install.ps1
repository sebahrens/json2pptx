# install.ps1 — Build and install json2pptx on Windows (no bash/make required).
#
# Usage:
#   .\install.ps1                        # Build + install to %LOCALAPPDATA%\json2pptx
#   .\install.ps1 -Prefix "C:\tools"     # Custom install prefix
#   .\install.ps1 -SkipBuild             # Use pre-built bin\json2pptx.exe
#   .\install.ps1 -SkipSkill             # Skip Claude Code skill
#   .\install.ps1 -SkipMcp              # Skip MCP server config
#   .\install.ps1 -SkipTemplates        # Skip template file installation
#   .\install.ps1 -SkipWiki             # Skip the llm-wiki companion launcher + docs
#   .\install.ps1 -SkipFonts            # Skip the Carlito font install
#   .\install.ps1 -Template a.pptx,b.pptx   # Also install these templates (validated first)
#
# Where things go is decided by the binary (`json2pptx paths`), the same answer
# install.sh, make install, the MCP server and `json2pptx skill install` use.

param(
    [string]$Prefix = "$env:LOCALAPPDATA\json2pptx",
    [switch]$SkipBuild,
    [switch]$SkipSkill,
    [switch]$SkipMcp,
    [switch]$SkipTemplates,
    [switch]$SkipWiki,
    [switch]$SkipFonts,
    [string[]]$Template = @(),
    [switch]$Help
)

$ErrorActionPreference = "Stop"

if ($Help) {
    Write-Host @"
Usage: .\install.ps1 [OPTIONS]

Options:
  -Prefix DIR      Install prefix (default: %LOCALAPPDATA%\json2pptx)
  -SkipBuild       Use pre-built bin\json2pptx.exe (skip Go compilation)
  -SkipSkill       Don't install Claude Code skill
  -SkipMcp         Don't install MCP server config
  -SkipTemplates   Don't install template files
  -SkipWiki        Don't install the llm-wiki companion launcher and docs
  -SkipFonts       Don't install the Carlito font (also SKIP_FONTS=1)
  -Template FILES  Also install these templates (validated first)
  -Help            Show this help

Installs:
  <Prefix>\bin\json2pptx.exe                CLI binary (also serves as MCP server)
  <Prefix>\bin\json2pptx-wiki.ps1           llm-wiki companion launcher (engine installed separately)
  <Prefix>\share\json2pptx\                 Wiki source, schemas, deployment guide
  (json2pptx paths --kind templates)        PPTX template files, default %LOCALAPPDATA%\json2pptx\templates
  every agent host's skills directory       Skill files (json2pptx skill install --host all)
  claude mcp add --scope user json2pptx     MCP server registration
"@
    exit 0
}

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path

Write-Host "==> json2pptx Windows installer"
Write-Host "    prefix: $Prefix"
Write-Host ""

# --- Prerequisites ---

if (-not $SkipBuild) {
    # Check Go
    $GoCmd = Get-Command go -ErrorAction SilentlyContinue
    if (-not $GoCmd) {
        Write-Host "ERROR: Go is required but not installed." -ForegroundColor Red
        Write-Host "       Download from https://go.dev/dl/"
        exit 1
    }

    # The minimum comes from go.mod's `go` directive so the check cannot drift
    # from what the build requires. Query the local toolchain from outside the
    # module so go.mod does not trigger a toolchain switch.
    $GoMinRaw = (Select-String -Path (Join-Path $ScriptDir "go.mod") -Pattern '^go\s+(\S+)').Matches[0].Groups[1].Value
    Push-Location "$env:SystemDrive\"
    $GoVersionRaw = (go env GOVERSION) -replace '^go', ''
    Pop-Location
    $GoMin = [version]($GoMinRaw -replace '^(\d+(\.\d+){1,2}).*', '$1')
    $GoFound = [version]($GoVersionRaw -replace '^(\d+(\.\d+){1,2}).*', '$1')
    if ($GoFound -lt $GoMin) {
        Write-Host "ERROR: Go >= $GoMinRaw required by go.mod (found $GoVersionRaw)" -ForegroundColor Red
        exit 1
    }
    Write-Host "    go: $(go version)"
}

# --- Version info ---

$Version = "dev"
$Commit = "unknown"
try {
    $Version = git describe --tags --always --dirty 2>$null
    if (-not $Version) { $Version = "dev" }
} catch { }
try {
    $Commit = git rev-parse --short HEAD 2>$null
    if (-not $Commit) { $Commit = "unknown" }
} catch { }
$BuildTime = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$LdFlags = "-s -w -X main.Version=$Version -X main.CommitSHA=$Commit -X main.BuildTime=$BuildTime"

# --- Build ---

$BinDir = Join-Path $ScriptDir "bin"

if (-not $SkipBuild) {
    Write-Host ""
    Write-Host "==> Building..."

    New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

    # Main module binaries
    Write-Host "    Building json2pptx..."
    Push-Location $ScriptDir
    go build -ldflags $LdFlags -o (Join-Path $BinDir "json2pptx.exe") ./cmd/json2pptx
    Pop-Location

    # svggen module binaries
    $SvggenDir = Join-Path $ScriptDir "svggen"
    if (Test-Path (Join-Path $SvggenDir "go.mod")) {
        foreach ($cmd in @("svggen", "svggen-server", "svggen-mcp")) {
            $cmdDir = Join-Path $SvggenDir "cmd/$cmd"
            if (Test-Path $cmdDir) {
                Write-Host "    Building $cmd..."
                Push-Location $SvggenDir
                go build -ldflags $LdFlags -o (Join-Path $BinDir "$cmd.exe") "./cmd/$cmd"
                Pop-Location
            }
        }
    }
}

# Verify main binary exists
$MainBinary = Join-Path $BinDir "json2pptx.exe"
if (-not (Test-Path $MainBinary)) {
    Write-Host "ERROR: bin\json2pptx.exe not found. Run without -SkipBuild or build first." -ForegroundColor Red
    exit 1
}

# --- Install binaries ---

Write-Host ""
Write-Host "==> Installing binaries to $Prefix\bin\"
$InstallBinDir = Join-Path $Prefix "bin"
New-Item -ItemType Directory -Force -Path $InstallBinDir | Out-Null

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

$InstallCmds = @("json2pptx", "svggen", "svggen-server", "svggen-mcp")
foreach ($cmd in $InstallCmds) {
    $src = Join-Path $BinDir "$cmd.exe"
    if (Test-Path $src) {
        Install-File $src (Join-Path $InstallBinDir "$cmd.exe")
        Write-Host "    $InstallBinDir\$cmd.exe"
    }
}

# Where templates go is the binary's answer (`json2pptx paths`): the directory
# already in use (an existing ~\.json2pptx keeps its templates), else the
# per-OS one. An older binary falls back to the pre-resolver location.
$InstalledExe = Join-Path $InstallBinDir "json2pptx.exe"
$TemplatesDst = $null
try {
    $TemplatesDst = (& $InstalledExe paths --kind templates --install-dir 2>$null | Select-Object -First 1)
    if ($LASTEXITCODE -ne 0) { $TemplatesDst = $null }
} catch { $TemplatesDst = $null }
if (-not $TemplatesDst) { $TemplatesDst = Join-Path $env:LOCALAPPDATA "json2pptx\templates" }

# --- Install templates ---

if (-not $SkipTemplates) {
    Write-Host ""
    Write-Host "==> Installing templates..."
    $TemplatesSrc = Join-Path $ScriptDir "templates"
    New-Item -ItemType Directory -Force -Path $TemplatesDst | Out-Null

    # Only the templates embedded in the binary ship: read the list from the
    # //go:embed directive in templates/embed.go (the single source of truth,
    # shared with scripts/shipped-templates.sh) so a local gitignored template
    # such as p-style.pptx is never installed.
    $EmbedLine = Select-String -Path (Join-Path $TemplatesSrc "embed.go") -Pattern '^//go:embed ' | Select-Object -First 1
    $Shipped = @()
    if ($EmbedLine) {
        $Shipped = @(($EmbedLine.Line -split '\s+') | Where-Object { $_ -like '*.pptx' } | ForEach-Object { $_ -replace '\.pptx$', '' })
    }
    $Installed = 0
    foreach ($Name in $Shipped) {
        $Src = Join-Path $TemplatesSrc "$Name.pptx"
        if (Test-Path $Src) {
            Copy-Item $Src $TemplatesDst -Force
            $Installed++
        }
        $PreviewSrc = Join-Path $TemplatesSrc "previews\$Name"
        if (Test-Path $PreviewSrc) {
            $PreviewDst = Join-Path $TemplatesDst "previews"
            New-Item -ItemType Directory -Force -Path $PreviewDst | Out-Null
            Copy-Item $PreviewSrc $PreviewDst -Recurse -Force
        }
    }
    if ($Installed -gt 0) {
        Write-Host "    $TemplatesDst ($Installed templates)"
    } else {
        Write-Host "    WARNING: No templates listed in templates/embed.go were found in templates/" -ForegroundColor Yellow
    }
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

    # The binary installs the skills it was built with: every skill under
    # skills\, the generate-deck\references\repository snapshot of the files
    # they link to, and a version stamp on each Markdown file, into the skills
    # directory of every agent host it finds (claude, codex, agents;
    # $env:CLAUDE_CONFIG_DIR and $env:CODEX_HOME are honoured). make install and
    # install.sh run the same command.
    & $InstalledExe skill install --host all | Out-Null
    if ($LASTEXITCODE -ne 0) {
        Write-Host "ERROR: json2pptx skill install failed." -ForegroundColor Red
        exit 1
    }
    Write-Host "    Installed. Check with: json2pptx skill status"
}

# --- Install the llm-wiki companion (launcher + documentation source) ---

if (-not $SkipWiki) {
    Write-Host ""
    Write-Host "==> Installing llm-wiki companion documentation..."
    $WikiDst = Join-Path $Prefix "share\json2pptx"
    if (Test-Path $WikiDst) { Remove-Item $WikiDst -Recurse -Force }
    foreach ($Sub in @("docs", "scripts", "deploy")) {
        New-Item -ItemType Directory -Force -Path (Join-Path $WikiDst $Sub) | Out-Null
    }
    Copy-Item (Join-Path $ScriptDir "wiki.toml"), (Join-Path $ScriptDir "Dockerfile.wiki") $WikiDst
    Copy-Item (Join-Path $ScriptDir "schemas") (Join-Path $WikiDst "schemas") -Recurse
    Copy-Item (Join-Path $ScriptDir "docs\wiki") (Join-Path $WikiDst "docs\wiki") -Recurse
    Copy-Item (Join-Path $ScriptDir "scripts\wiki.sh"), (Join-Path $ScriptDir "scripts\wiki.ps1"), (Join-Path $ScriptDir "scripts\stage-wiki.sh") (Join-Path $WikiDst "scripts")
    Copy-Item (Join-Path $ScriptDir "deploy\README.md"), (Join-Path $ScriptDir "deploy\mcp.wiki.example.json"), (Join-Path $ScriptDir "deploy\docker-compose.wiki.yml") (Join-Path $WikiDst "deploy")
    Install-File (Join-Path $ScriptDir "scripts\wiki.ps1") (Join-Path $InstallBinDir "json2pptx-wiki.ps1")
    Write-Host "    $InstallBinDir\json2pptx-wiki.ps1"
    Write-Host "    Install an llm-wiki engine (0.5.x or 1.x), then connect json2pptx-wiki.ps1 serve as a companion MCP."
}

# --- Install MCP config ---

if (-not $SkipMcp) {
    Write-Host ""
    Write-Host "==> Configuring MCP server..."

    # Claude Code reads user-scope MCP servers from ~/.claude.json, managed by
    # `claude mcp add --scope user` (it does not read ~/.claude/mcp.json).
    # Use forward slashes in paths for cross-platform compatibility.
    $BinaryPath = (Join-Path $InstallBinDir "json2pptx.exe") -replace '\\', '/'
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
$ExePath = Join-Path $InstallBinDir "json2pptx.exe"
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
Write-Host "  Binaries:  $InstallBinDir\"
if (-not $SkipTemplates) {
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
if ($CurrentPath -notlike "*$InstallBinDir*") {
    Write-Host ""
    Write-Host "NOTE: $InstallBinDir is not in your PATH." -ForegroundColor Yellow
    Write-Host "      To add it permanently, run:"
    Write-Host ""
    Write-Host "    [Environment]::SetEnvironmentVariable('PATH', `"$InstallBinDir;`$env:PATH`", 'User')"
    Write-Host ""
    Write-Host "      Then restart your terminal."
}
