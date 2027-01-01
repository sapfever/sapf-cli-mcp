# SPDX-License-Identifier: Apache-2.0
#
# build.ps1 [-NoSdk]
#   default  builds with the SAP NW RFC SDK (needs SAPNWRFC_HOME, a C compiler on PATH)
#   -NoSdk   builds without cgo and without the SDK (HTTP and mock mode only)
# Output: build\sapf-cli.exe and build\sapf-mcp-server.exe
# NOTE: not yet verified on Windows.
param([switch]$NoSdk)
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$version = if ($env:VERSION) { $env:VERSION } else { (git describe --tags --always --dirty 2>$null); if (-not $?) { 'v0.1.0-dev' } }
$commit = (git rev-parse --short HEAD 2>$null); if (-not $commit) { $commit = 'unknown' }
$btime = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
$pkg = 'github.com/sapfever/sapf-cli-mcp/internal/version'
$ld = "-X $pkg.Version=$version -X $pkg.Commit=$commit -X $pkg.BuildTime=$btime"
New-Item -ItemType Directory -Force build | Out-Null
$tags = @()
if ($NoSdk) {
  $env:CGO_ENABLED = '0'
  $tags = @('-tags', 'nosdk')
} else {
  & "$PSScriptRoot\check-sdk.ps1"
  if ($LASTEXITCODE -ne 0) { exit 1 }
  $env:CGO_ENABLED = '1'
  $sdk = $env:SAPNWRFC_HOME -replace '\\', '/'
  $env:CGO_CFLAGS = "-I$sdk/include $env:CGO_CFLAGS"
  $env:CGO_LDFLAGS = "-L$sdk/lib $env:CGO_LDFLAGS"
}
go build -trimpath @tags -ldflags $ld -o build\sapf-cli.exe .\cmd\sapf-cli
go build -trimpath @tags -ldflags $ld -o build\sapf-mcp-server.exe .\cmd\sapf-mcp-server
Write-Host 'Built build\sapf-cli.exe and build\sapf-mcp-server.exe'
