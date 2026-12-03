param(
  [string]$Version = '',
  [string]$HostUrl = 'http://127.0.0.1:18082'
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$pluginPath = Join-Path $root 'plugins\com.himind.media-workbench\media-workbench'
$manifestPath = Join-Path $pluginPath 'plugin.json'
$uiRoot = Join-Path $root 'ui'
$binaryPath = Join-Path $pluginPath 'bin\media-workbench.exe'
$entryPath = Join-Path $pluginPath 'ui\app\index.html'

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

# Rebuild both runtime surfaces before the host packages the plugin. The host
# packager intentionally copies the plugin tree; it must never be the thing that
# decides whether the binary and bundled UI are fresh.
Push-Location $uiRoot
try {
  npm run typecheck
  Assert-LastExit 'UI typecheck'
  npm run test:ui
  Assert-LastExit 'UI tests'
  npm run build
  Assert-LastExit 'UI build'
} finally {
  Pop-Location
}

Push-Location $pluginPath
try {
  gofmt -w .
  Assert-LastExit 'Go format'
  go test ./... -count=1
  Assert-LastExit 'Go tests'
  go build -trimpath -o $binaryPath .
  Assert-LastExit 'Go build'
} finally {
  Pop-Location
}

if (-not (Test-Path -LiteralPath $binaryPath -PathType Leaf)) { throw "Plugin binary missing: $binaryPath" }
if (-not (Test-Path -LiteralPath $entryPath -PathType Leaf)) { throw "Plugin UI entry missing: $entryPath" }
$entryHtml = Get-Content -LiteralPath $entryPath -Raw
$bundleMatch = [regex]::Match($entryHtml, 'src="\./(assets/[^"]+\.js)"')
if (-not $bundleMatch.Success) { throw 'Plugin UI entry does not reference a relative JS bundle.' }
$bundlePath = Join-Path (Join-Path $pluginPath 'ui\app') $bundleMatch.Groups[1].Value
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

$output = Join-Path $root "dist\plugins\com.himind.media-workbench-$Version.hmpkg"
New-Item -ItemType Directory -Force -Path (Split-Path $output) | Out-Null

function Invoke-Capability([string]$Id, $InputObject) {
  $body = @{ capability_id = $Id; input = $InputObject } | ConvertTo-Json -Depth 30 -Compress
  $response = Invoke-RestMethod -Method Post -Uri "$HostUrl/capabilities/invoke" -ContentType 'application/json' -Body $body
  if (-not $response.ok) { throw "$Id failed: $($response.error)" }
  return $response.result
}

Invoke-Capability 'extension.plugin.validate' @{ workspace_root = $root; path = $pluginPath } | Out-Null
$package = Invoke-Capability 'extension.plugin.package' @{ workspace_root = $root; path = $pluginPath; output = $output }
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
