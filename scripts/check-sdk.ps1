# SPDX-License-Identifier: Apache-2.0
#
# check-sdk.ps1: is the SAP NW RFC SDK ready for an SDK build of sapf-cli?
# Download the SDK yourself from SAP (S-user required) and unpack it.
# SAPNWRFC_HOME must point at the folder that contains include\sapnwrfc.h and lib\.
# Results: OK, NOT SET, WRONG FOLDER, WRONG ARCH. Exit 0 = ready, 1 = not ready.
# NOTE: not yet verified on Windows (see CHANGELOG / extraction report).
$ErrorActionPreference = 'Stop'
function Fail($result, $lines) {
  [Console]::Error.WriteLine("SDK check: $result")
  foreach ($l in $lines) { [Console]::Error.WriteLine($l) }
  exit 1
}
$hint = 'No SDK? You can still build and run with: .\scripts\build.ps1 -NoSdk  (HTTP and mock mode, no SDK needed)'
$home_ = $env:SAPNWRFC_HOME
if (-not $home_) {
  Fail 'NOT SET' @(
    'SAP NW RFC SDK not found. Set SAPNWRFC_HOME to the SDK folder (it must contain include\sapnwrfc.h).',
    'Download the SDK yourself from SAP (S-user required); this project cannot distribute it.',
    'Example:  $env:SAPNWRFC_HOME = "C:\nwrfcsdk"',
    "See docs/install-sdk.md. $hint")
}
if (-not (Test-Path (Join-Path $home_ 'include\sapnwrfc.h'))) {
  Fail 'WRONG FOLDER' @(
    "SAPNWRFC_HOME=$home_ has no include\sapnwrfc.h.",
    'Point SAPNWRFC_HOME at the folder that contains include\ and lib\ (usually the unpacked nwrfcsdk folder).',
    "See docs/install-sdk.md. $hint")
}
if (-not (Test-Path (Join-Path $home_ 'lib\sapnwrfc.lib')) -and -not (Test-Path (Join-Path $home_ 'lib\sapnwrfc.dll'))) {
  Fail 'WRONG FOLDER' @("SAPNWRFC_HOME=$home_ has include\sapnwrfc.h but no lib\sapnwrfc.lib or lib\sapnwrfc.dll.", $hint)
}
$goarch = (go env GOARCH)
if ($goarch -ne 'amd64') {
  Fail 'WRONG ARCH' @("This build targets $goarch. The SAP NW RFC SDK for Windows used here is x86_64: build with GOARCH=amd64, or use -NoSdk.", $hint)
}
Write-Host 'SDK check: OK'
Write-Host "  SAPNWRFC_HOME = $home_"
exit 0
