# Dedicated llm-wiki companion for Windows (engine: JSON2PPTX_WIKI_ENGINE, default
# llm-wiki): never reads or writes the user's global registry. The PowerShell
# counterpart of scripts/wiki.sh, with the same behaviour and the same
# environment variables; it needs PowerShell 5.1 or later and git on PATH.
#
#   wiki.ps1 init                 seed and index the runtime workspace, then exit
#   wiki.ps1                      serve over stdio (the default)
#   wiki.ps1 search 'regions' --top-k 5 --format json
#
# State directory (runtime copy, config, index), first match wins:
#   JSON2PPTX_WIKI_STATE_DIR, then JSON2PPTX_STATE_DIR\wiki, then
#   JSON2PPTX_HOME\state\wiki, then %LOCALAPPDATA%\json2pptx\state\wiki (the
#   `json2pptx paths --kind state` directory); an existing legacy
#   ~\.json2pptx\wiki is used when the per-OS directory is not there yet.
#
# Extra pages (a deployment overlay of Markdown pages with llm-wiki frontmatter,
# searched beside the bundled pages): JSON2PPTX_WIKI_EXTRA_DIR (must exist), else
# JSON2PPTX_DATA_DIR\wiki-extra, JSON2PPTX_HOME\data\wiki-extra,
# %LOCALAPPDATA%\json2pptx\wiki-extra or the legacy ~\.json2pptx\wiki-extra,
# plus the wiki-extra directory packaged beside the bundle by
# `make install-wiki WIKI_EXTRA=<dir>`. A page that collides with a bundled page,
# or two extra directories holding one path, fails the launch.
#
# Engine output goes to stderr: stdout belongs to the engine's MCP stdio
# transport once it serves.

$ErrorActionPreference = 'Stop'
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path

function Stop-Wiki([string]$Message) {
    [Console]::Error.WriteLine($Message)
    exit 1
}

# Invoke-Engine runs the engine with its stdout sent to stderr and fails on a
# non-zero exit.
function Invoke-Engine {
    $saved = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        & $script:Engine @args 2>&1 | ForEach-Object { [Console]::Error.WriteLine("$_") }
        if ($LASTEXITCODE -ne 0) { Stop-Wiki "llm-wiki engine failed: $($args -join ' ')" }
    } finally {
        $ErrorActionPreference = $saved
    }
}

# Get-TreeFingerprint hashes the relative path and content of every file under
# the given roots (sorted ordinally), so a changed, added or removed file
# changes the value.
function Get-TreeFingerprint([string]$Base, [string[]]$Roots) {
    $lines = New-Object System.Collections.Generic.List[string]
    foreach ($root in $Roots) {
        $full = Join-Path $Base $root
        if (Test-Path $full -PathType Leaf) { $files = @(Get-Item $full) }
        else { $files = @(Get-ChildItem $full -Recurse -File) }
        foreach ($f in $files) {
            $rel = $f.FullName.Substring($Base.Length).TrimStart('\', '/').Replace('\', '/')
            $lines.Add("$rel $((Get-FileHash -Algorithm SHA256 $f.FullName).Hash)")
        }
    }
    $lines.Sort([System.StringComparer]::Ordinal)
    $bytes = [System.Text.Encoding]::UTF8.GetBytes(($lines -join "`n"))
    $sha = [System.Security.Cryptography.SHA256]::Create()
    return ([BitConverter]::ToString($sha.ComputeHash($bytes))).Replace('-', '')
}

# --- Source bundle ---

$SourceRoot = if ($env:JSON2PPTX_WIKI_REPO) { $env:JSON2PPTX_WIKI_REPO } else { Join-Path $ScriptDir '..' }
if (-not (Test-Path (Join-Path $SourceRoot 'wiki.toml'))) {
    $SourceRoot = Join-Path $ScriptDir '..\share\json2pptx'
}
if (-not (Test-Path (Join-Path $SourceRoot 'wiki.toml'))) {
    Stop-Wiki 'Wiki source not found (wiki.toml). Run the installer or set JSON2PPTX_WIKI_REPO.'
}
$SourceRoot = (Resolve-Path $SourceRoot).Path

# --- Engine ---

$Engine = if ($env:JSON2PPTX_WIKI_ENGINE) { $env:JSON2PPTX_WIKI_ENGINE } else { 'llm-wiki' }
if (-not (Get-Command $Engine -ErrorAction SilentlyContinue)) {
    Stop-Wiki 'No llm-wiki engine found. Install llm-wiki (github.com/geronimo-iia/llm-wiki), link a compatible engine as llm-wiki on PATH, or set JSON2PPTX_WIKI_ENGINE to its executable.'
}
# Accept any engine by its reported version (the last word of --version), not by
# the name it prints: 0.5.x or a 1.x release.
$EngineVersion = ''
try {
    $versionLine = (& $Engine --version 2>$null | Select-Object -First 1)
    if ($versionLine) { $EngineVersion = ($versionLine.ToString().Trim() -split '\s+')[-1] }
} catch { $EngineVersion = '' }
if ($EngineVersion -notmatch '^(0\.5\.|1\.[0-9])') {
    $shown = if ($EngineVersion) { $EngineVersion } else { 'no version' }
    Stop-Wiki "This wiki integration supports llm-wiki engine versions 0.5.x and 1.x; '$Engine' reports '$shown'."
}
# `ingest --full` (validate every page, not only git-changed ones) exists only in
# some engines; pass it only where `ingest --help` lists it.
$IngestFull = @()
$saved = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
if ((& $Engine ingest --help 2>&1 | Out-String) -match '--full') { $IngestFull = @('--full') }
$ErrorActionPreference = $saved

# HTTP serving is allowed only on an engine that enforces a bearer token. Probe
# by asking the engine to accept the serve.http_token key in a throwaway config:
# engines without token support reject it as an unknown key.
$HttpRequested = [bool]$env:JSON2PPTX_WIKI_HTTP_BIND -or ($args -contains '--http')
if ($HttpRequested) {
    $probe = Join-Path ([System.IO.Path]::GetTempPath()) ("j2p-wiki-probe-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $probe | Out-Null
    $saved = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    & $Engine --config (Join-Path $probe 'config.toml') config set --global serve.http_token probe-probe-probe-probe-probe-0000 *> $null
    $probeOk = ($LASTEXITCODE -eq 0)
    $ErrorActionPreference = $saved
    Remove-Item $probe -Recurse -Force -ErrorAction SilentlyContinue
    if (-not $probeOk) {
        Stop-Wiki "Refusing HTTP serving: '$Engine' cannot enforce a bearer token (no serve.http_token setting) and would listen unauthenticated. Use stdio, use an engine that supports serve.http_token, or put an authenticating proxy in front."
    }
}

# --- Extra pages (deployment overlay) ---

$ExtraDirs = New-Object System.Collections.Generic.List[string]
if ($env:JSON2PPTX_WIKI_EXTRA_DIR) {
    if (-not (Test-Path $env:JSON2PPTX_WIKI_EXTRA_DIR -PathType Container)) {
        Stop-Wiki "JSON2PPTX_WIKI_EXTRA_DIR is not a directory: $($env:JSON2PPTX_WIKI_EXTRA_DIR)"
    }
    $ExtraDirs.Add((Resolve-Path $env:JSON2PPTX_WIKI_EXTRA_DIR).Path)
} else {
    if ($env:JSON2PPTX_DATA_DIR) { $UserExtra = Join-Path $env:JSON2PPTX_DATA_DIR 'wiki-extra' }
    elseif ($env:JSON2PPTX_HOME) { $UserExtra = Join-Path $env:JSON2PPTX_HOME 'data\wiki-extra' }
    else {
        $local = if ($env:LOCALAPPDATA) { $env:LOCALAPPDATA } else { Join-Path $HOME 'AppData\Local' }
        $UserExtra = Join-Path $local 'json2pptx\wiki-extra'
        $LegacyExtra = Join-Path $HOME '.json2pptx\wiki-extra'
        if (-not (Test-Path $UserExtra) -and (Test-Path $LegacyExtra)) { $UserExtra = $LegacyExtra }
    }
    if (Test-Path $UserExtra -PathType Container) { $ExtraDirs.Add((Resolve-Path $UserExtra).Path) }
}
$PackagedExtra = Join-Path $SourceRoot 'wiki-extra'
if (Test-Path $PackagedExtra -PathType Container) { $ExtraDirs.Add((Resolve-Path $PackagedExtra).Path) }

# --- State directory ---

if ($env:JSON2PPTX_WIKI_STATE_DIR) {
    $StateDir = $env:JSON2PPTX_WIKI_STATE_DIR
} else {
    if ($env:JSON2PPTX_STATE_DIR) { $StateDir = Join-Path $env:JSON2PPTX_STATE_DIR 'wiki' }
    elseif ($env:JSON2PPTX_HOME) { $StateDir = Join-Path $env:JSON2PPTX_HOME 'state\wiki' }
    else {
        $local = if ($env:LOCALAPPDATA) { $env:LOCALAPPDATA } else { Join-Path $HOME 'AppData\Local' }
        $StateDir = Join-Path $local 'json2pptx\state\wiki'
    }
    $Legacy = Join-Path $HOME '.json2pptx\wiki'
    if (-not (Test-Path $StateDir) -and (Test-Path $Legacy)) { $StateDir = $Legacy }
}
New-Item -ItemType Directory -Force -Path $StateDir | Out-Null
$StateDir = (Resolve-Path $StateDir).Path
$RepoRoot = Join-Path $StateDir 'repository'
$ReadyMarker = Join-Path $RepoRoot '.json2pptx-wiki-ready'
$SourceFingerprint = Get-TreeFingerprint $SourceRoot @('wiki.toml', 'schemas', 'docs\wiki')

# Seed in a sibling directory and publish only a complete workspace. A lock
# prevents concurrent initializers from nesting or overwriting each other.
if (-not (Test-Path $ReadyMarker)) {
    $SeedLock = Join-Path $StateDir '.seed-lock'
    try { New-Item -ItemType Directory -Path $SeedLock -ErrorAction Stop | Out-Null }
    catch { Stop-Wiki 'Wiki initialization is already in progress; retry after it completes. Existing state was retained.' }
    $SeedDir = $null
    try {
        if (Test-Path $RepoRoot) {
            Stop-Wiki 'Existing unrecognized wiki workspace retained; choose a fresh JSON2PPTX_WIKI_STATE_DIR.'
        }
        $SeedDir = Join-Path $StateDir ('.repository.' + [guid]::NewGuid().ToString('N').Substring(0, 8))
        New-Item -ItemType Directory -Path $SeedDir | Out-Null
        (Get-Content (Join-Path $SourceRoot 'wiki.toml')) -replace '^wiki_root = .*', 'wiki_root = "wiki"' |
            Set-Content (Join-Path $SeedDir 'wiki.toml') -Encoding utf8
        Copy-Item (Join-Path $SourceRoot 'schemas') (Join-Path $SeedDir 'schemas') -Recurse
        Copy-Item (Join-Path $SourceRoot 'docs\wiki') (Join-Path $SeedDir 'wiki') -Recurse
        & git init -q $SeedDir
        if ($LASTEXITCODE -ne 0) { Stop-Wiki 'git init failed: the wiki workspace needs git on PATH.' }
        Set-Content (Join-Path $SeedDir '.json2pptx-wiki-source-fingerprint') $SourceFingerprint -Encoding ascii
        Set-Content (Join-Path $SeedDir '.json2pptx-wiki-ready') 'json2pptx llm-wiki runtime snapshot' -Encoding ascii
        Move-Item $SeedDir $RepoRoot
        $SeedDir = $null
    } finally {
        if ($SeedDir -and (Test-Path $SeedDir)) { Remove-Item $SeedDir -Recurse -Force -ErrorAction SilentlyContinue }
        Remove-Item $SeedLock -Force -ErrorAction SilentlyContinue
    }
}
if (-not (Test-Path (Join-Path $RepoRoot 'wiki'))) {
    Stop-Wiki 'Incompatible existing wiki state; choose a fresh JSON2PPTX_WIKI_STATE_DIR. Existing files were retained.'
}
$PreviousFingerprint = ''
$FingerprintFile = Join-Path $RepoRoot '.json2pptx-wiki-source-fingerprint'
if (Test-Path $FingerprintFile) { $PreviousFingerprint = (Get-Content $FingerprintFile -Raw).Trim() }
if ($PreviousFingerprint -ne $SourceFingerprint) {
    [Console]::Error.WriteLine('Bundled wiki source changed. Runtime edits were retained; use a fresh JSON2PPTX_WIKI_STATE_DIR to adopt the new bundle, then merge reviewed local edits.')
}

# --- Config (owned solely by this launcher) ---

# Sync-ExtraPages overlays the extra pages onto the runtime copy, after the
# bundled pages, which it never touches. Pages copied by an earlier run are
# listed in a manifest, so a page removed from the extra directory disappears
# here too; anything else already under wiki\ is a collision. Skipped when
# nothing changed.
function Sync-ExtraPages {
    $manifest = Join-Path $RepoRoot '.json2pptx-wiki-extra-files'
    $stampFile = Join-Path $RepoRoot '.json2pptx-wiki-extra-fingerprint'
    $plan = New-Object System.Collections.Generic.List[object]
    foreach ($dir in $ExtraDirs) {
        foreach ($f in @(Get-ChildItem $dir -Recurse -File -Filter '*.md')) {
            $rel = $f.FullName.Substring($dir.Length).TrimStart('\', '/').Replace('\', '/')
            $plan.Add([pscustomobject]@{ Rel = $rel; Src = $f.FullName; Hash = (Get-FileHash -Algorithm SHA256 $f.FullName).Hash })
        }
    }
    $sorted = @($plan | Sort-Object -Property Rel -CaseSensitive)
    $stampText = ($sorted | ForEach-Object { "$($_.Rel) $($_.Hash)" }) -join "`n"
    $sha = [System.Security.Cryptography.SHA256]::Create()
    $stamp = ([BitConverter]::ToString($sha.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($stampText)))).Replace('-', '')
    $previous = if (Test-Path $stampFile) { (Get-Content $stampFile -Raw).Trim() } else { '' }
    if ($stamp -eq $previous) { return }
    $dup = $sorted | Group-Object -Property Rel | Where-Object { $_.Count -gt 1 } | Select-Object -First 1
    if ($dup) { Stop-Wiki "Extra wiki page '$($dup.Name)' exists in more than one extra directory; rename one." }
    $old = if (Test-Path $manifest) { @(Get-Content $manifest) } else { @() }
    foreach ($item in $sorted) {
        $target = Join-Path (Join-Path $RepoRoot 'wiki') $item.Rel
        if ((Test-Path $target) -and ($old -cnotcontains $item.Rel)) {
            Stop-Wiki "Extra wiki page '$($item.Rel)' collides with a bundled page; rename it."
        }
    }
    foreach ($rel in $old) {
        $gone = Join-Path (Join-Path $RepoRoot 'wiki') $rel
        Remove-Item $gone -Force -ErrorAction SilentlyContinue
        $parent = Split-Path -Parent $gone
        while ($parent -and ($parent -ne (Join-Path $RepoRoot 'wiki')) -and (Test-Path $parent) -and -not (Get-ChildItem $parent -Force)) {
            Remove-Item $parent -Force
            $parent = Split-Path -Parent $parent
        }
    }
    Set-Content $manifest @() -Encoding utf8
    $written = New-Object System.Collections.Generic.List[string]
    foreach ($item in $sorted) {
        $target = Join-Path (Join-Path $RepoRoot 'wiki') $item.Rel
        New-Item -ItemType Directory -Force -Path (Split-Path -Parent $target) | Out-Null
        Copy-Item $item.Src $target -Force
        $written.Add($item.Rel)
    }
    if ($written.Count -gt 0) { Set-Content $manifest $written -Encoding utf8 }
    Set-Content $stampFile $stamp -Encoding ascii
}


$Config = Join-Path $StateDir 'config.toml'
$RefreshLock = Join-Path $StateDir '.refresh-lock'
try { New-Item -ItemType Directory -Path $RefreshLock -ErrorAction Stop | Out-Null }
catch { Stop-Wiki 'Wiki refresh is already in progress; retry after it completes. Existing state was retained.' }
try {
    Sync-ExtraPages
    $Settings = "[ingest]`nauto_commit = false`n[logging]`nlog_path = `"`"`n"
    if ($env:JSON2PPTX_WIKI_HTTP_BIND) {
        if ($env:JSON2PPTX_WIKI_HTTP_BIND -ne '0.0.0.0') {
            Stop-Wiki 'JSON2PPTX_WIKI_HTTP_BIND supports only the explicit container bind 0.0.0.0.'
        }
        if ($env:JSON2PPTX_WIKI_HTTP_TOKEN -notmatch '^[A-Za-z0-9._~-]{32,}$') {
            Stop-Wiki 'Set JSON2PPTX_WIKI_HTTP_TOKEN to at least 32 letters, digits, or ._~- characters.'
        }
        $Settings += "`n[serve]`nhttp_bind = `"0.0.0.0`"`nhttp_allowed_hosts = [`"localhost`", `"127.0.0.1`", `"::1`", `"wiki`"]`nhttp_token = `"$($env:JSON2PPTX_WIKI_HTTP_TOKEN)`"`n"
    }
    # Re-register only after an actual change (including switching HTTP
    # authentication off again).
    $Registered = Join-Path $StateDir '.registered-config'
    $existing = if (Test-Path $Config) { Get-Content $Config -Raw } else { '' }
    $ConfigFingerprint = (Get-FileHash -Algorithm SHA256 -InputStream ([IO.MemoryStream]::new([Text.Encoding]::UTF8.GetBytes("$Settings`n$RepoRoot`n$existing")))).Hash
    $previousConfig = if (Test-Path $Registered) { (Get-Content $Registered -Raw).Trim() } else { '' }
    if (-not (Test-Path $Config) -or $previousConfig -ne $ConfigFingerprint) {
        Set-Content $Config $Settings -Encoding utf8 -NoNewline
        Invoke-Engine --config $Config spaces register $RepoRoot --name json2pptx --wiki-root wiki
        $existing = Get-Content $Config -Raw
        $ConfigFingerprint = (Get-FileHash -Algorithm SHA256 -InputStream ([IO.MemoryStream]::new([Text.Encoding]::UTF8.GetBytes("$Settings`n$RepoRoot`n$existing")))).Hash
        Set-Content $Registered $ConfigFingerprint -Encoding ascii
    }

    # --- Index ---

    $Indexed = Join-Path $StateDir '.indexed-content'
    $CurrentContent = Get-TreeFingerprint $RepoRoot @('wiki.toml', 'schemas', 'wiki')
    $previousContent = if (Test-Path $Indexed) { (Get-Content $Indexed -Raw).Trim() } else { '' }
    if ($previousContent -ne $CurrentContent -or
        -not (Test-Path (Join-Path $StateDir 'indexes\json2pptx\state.toml')) -or
        -not (Test-Path (Join-Path $StateDir 'indexes\json2pptx\search-index\meta.json'))) {
        # Publish the cache stamp only after strict validation, indexing and
        # lint. A failed refresh must be retried even if the input is restored.
        Remove-Item $Indexed -Force -ErrorAction SilentlyContinue
        Push-Location $RepoRoot
        try {
            Invoke-Engine --config $Config --wiki json2pptx ingest . @IngestFull --dry-run --format json
            Invoke-Engine --config $Config --wiki json2pptx ingest . @IngestFull --format json
            Invoke-Engine --config $Config --wiki json2pptx lint --severity error --format json
        } finally { Pop-Location }
        if ($CurrentContent -ne (Get-TreeFingerprint $RepoRoot @('wiki.toml', 'schemas', 'wiki'))) {
            Stop-Wiki 'Wiki content changed during refresh; retry to index a stable snapshot.'
        }
        Set-Content $Indexed $CurrentContent -Encoding ascii
    }
} finally {
    Remove-Item $RefreshLock -Force -ErrorAction SilentlyContinue
}

if ($args.Count -gt 0 -and $args[0] -eq 'init') { exit 0 }
$EngineArgs = if ($args.Count -eq 0) { @('serve') } else { $args }
Set-Location $RepoRoot
& $Engine --config $Config --wiki json2pptx @EngineArgs
exit $LASTEXITCODE
