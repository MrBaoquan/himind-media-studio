param(
  [string]$Version = '',
  [Parameter(Mandatory)][string]$HostUrl,
  [Parameter(Mandatory)][string]$StageRoot,
  [switch]$StageOnly
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$pluginPath = Join-Path $root 'plugins\com.himind.media-workbench\media-workbench'
$manifestPath = Join-Path $pluginPath 'plugin.json'
$uiRoot = Join-Path $root 'ui'
$StageRoot = [IO.Path]::GetFullPath($StageRoot)
$insideRepo = [IO.Path]::GetRelativePath($root, $StageRoot)
if (-not [IO.Path]::IsPathRooted($insideRepo) -and $insideRepo -ne '..' -and -not $insideRepo.StartsWith('..' + [IO.Path]::DirectorySeparatorChar)) {
  throw 'StageRoot must be outside the source repository.'
}
for ($folder = $StageRoot; $folder; $folder = Split-Path -Parent $folder) {
  if ((Test-Path -LiteralPath (Join-Path $folder '.git')) -or (Test-Path -LiteralPath (Join-Path $folder 'extensions.json'))) {
    throw "StageRoot must be outside extension workspaces: $folder"
  }
}
if (Test-Path -LiteralPath $StageRoot) { throw "StageRoot already exists: $StageRoot" }
$stagedPlugin = Join-Path $StageRoot 'media-workbench'
$binaryPath = Join-Path $stagedPlugin 'bin\media-workbench.exe'
$entryPath = Join-Path $stagedPlugin 'ui\app\index.html'

function Assert-LastExit([string]$Label) {
  if ($LASTEXITCODE -ne 0) { throw "$Label failed with exit code $LASTEXITCODE" }
}

function Get-Sha256([string]$Path) {
  return (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
}

$manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
if (-not $Version) { $Version = [string]$manifest.version }
if ([string]$manifest.version -ne $Version) {
  throw "Manifest version $($manifest.version) does not match requested version $Version"
}
if (-not (Test-Path -LiteralPath $uiRoot -PathType Container)) { throw "UI source directory missing: $uiRoot" }
if (-not (Test-Path -LiteralPath $pluginPath -PathType Container)) { throw "Plugin directory missing: $pluginPath" }
$health = Invoke-RestMethod -Uri "$HostUrl/health"
if ($health.profile -ne 'production' -or -not $health.capability_gateway) {
  throw 'Use the active production Agent capability gateway.'
}

New-Item -ItemType Directory -Path $stagedPlugin,(Split-Path -Parent $binaryPath) -Force | Out-Null
Copy-Item -LiteralPath $manifestPath -Destination $stagedPlugin
Copy-Item -LiteralPath (Join-Path $pluginPath 'assets') -Destination $stagedPlugin -Recurse
# Only versioned runtime assets and this run's build output enter the stage.
$runtime = @(git -C $pluginPath -c core.quotepath=false ls-files -- catalog renderer schemas)
Assert-LastExit 'List runtime assets'
if ($runtime.Count -eq 0) { throw 'No runtime assets were found.' }
foreach ($relative in $runtime) {
  $source = Join-Path $pluginPath $relative
  $dest = Join-Path $stagedPlugin $relative
  New-Item -ItemType Directory -Path (Split-Path -Parent $dest) -Force | Out-Null
  Copy-Item -LiteralPath $source -Destination $dest
}
Push-Location $uiRoot
try {
  npm run typecheck
  Assert-LastExit 'UI typecheck'
  if (-not $StageOnly) {
    npm run test:ui
    Assert-LastExit 'UI tests'
  }
  npm run build -- --outDir (Split-Path -Parent $entryPath)
  Assert-LastExit 'UI build'
} finally {
  Pop-Location
}

Push-Location $pluginPath
$previousStage = $env:HIMIND_WORKBENCH_STAGED_PLUGIN
$env:HIMIND_WORKBENCH_STAGED_PLUGIN = $stagedPlugin
try {
  if ($StageOnly) {
    go test . -run '^TestUIViewEntryIsBuiltAndRelative$' -count=1
  } else {
    go test ./... -count=1
  }
  Assert-LastExit 'Go tests'
  go build -trimpath -o $binaryPath .
  Assert-LastExit 'Go build'
} finally {
  $env:HIMIND_WORKBENCH_STAGED_PLUGIN = $previousStage
  Pop-Location
}

if (-not (Test-Path -LiteralPath $binaryPath -PathType Leaf)) { throw "Plugin binary missing: $binaryPath" }
if (-not (Test-Path -LiteralPath $entryPath -PathType Leaf)) { throw "Plugin UI entry missing: $entryPath" }
$entryHtml = Get-Content -LiteralPath $entryPath -Raw
$bundleMatch = [regex]::Match($entryHtml, 'src="\./(assets/[^"]+\.js)"')
if (-not $bundleMatch.Success) { throw 'Plugin UI entry does not reference a relative JS bundle.' }
$bundlePath = Join-Path (Split-Path -Parent $entryPath) $bundleMatch.Groups[1].Value
if (-not (Test-Path -LiteralPath $bundlePath -PathType Leaf)) { throw "Referenced UI bundle missing: $bundlePath" }

$buildInfo = [ordered]@{
  version = $Version
  manifest_sha256 = Get-Sha256 $manifestPath
  binary_sha256 = Get-Sha256 $binaryPath
  ui_entry = $entryPath
  ui_bundle = $bundlePath
  ui_bundle_sha256 = Get-Sha256 $bundlePath
  built_at = (Get-Date).ToUniversalTime().ToString('o')
}

if ($StageOnly) {
  [pscustomobject]@{ stage = $stagedPlugin; build = $buildInfo } | ConvertTo-Json -Depth 8
  return
}
$output = Join-Path $StageRoot "com.himind.media-workbench-$Version.hmpkg"

function Invoke-Capability([string]$Id, $InputObject) {
  $body = @{ capability_id = $Id; input = $InputObject } | ConvertTo-Json -Depth 30 -Compress
  $response = Invoke-RestMethod -Method Post -Uri "$HostUrl/capabilities/invoke" -ContentType 'application/json' -Body $body
  if (-not $response.ok) { throw "$Id failed: $($response.error)" }
  return $response.result
}

Invoke-Capability 'extension.plugin.validate' @{ workspace_root = $StageRoot; path = $stagedPlugin } | Out-Null
$package = Invoke-Capability 'extension.plugin.package' @{ workspace_root = $StageRoot; path = $stagedPlugin; output = $output }
$saved = Invoke-Capability 'extension.plugin.candidate.save' @{ package_path = $output }
$tested = Invoke-Capability 'extension.plugin.candidate.test' @{ id = 'com.himind.media-workbench'; version = $Version }
$confirmed = Invoke-Capability 'extension.plugin.candidate.confirm' @{ id = 'com.himind.media-workbench'; version = $Version }

[pscustomobject]@{
  version = $Version
  package = $package.output
  sha256 = $saved.candidate_sha256
  tested_at = $tested.tested_at
  confirmed_at = $confirmed.confirmed_at
  development_path = $confirmed.development_path
  build = $buildInfo
} | ConvertTo-Json -Depth 8
