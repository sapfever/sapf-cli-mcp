# Installing the SAP NW RFC SDK

The SDK is needed only to build and run the RFC transport. It is owned by SAP and is **not** part of this project: this repository does not contain it, does not download it, and its Apache-2.0 licence does not apply to it. Without the SDK you can still build with `make build-nosdk` and use the HTTP transport or mock mode.

## 1. Download

Download the "SAP NW RFC SDK 7.50" for your operating system and CPU from the SAP Support Portal. An S-user with the right to download it is required, and SAP's terms apply; check the current terms on the download page yourself. Unpack the archive. It creates a folder `nwrfcsdk` that contains `include/` (with `sapnwrfc.h`) and `lib/`.

The SDK is built for one CPU architecture. Use the one that matches the Go binary you build (`go env GOARCH`).

## 2. Point `SAPNWRFC_HOME` at it

`SAPNWRFC_HOME` is the one setting. It is the folder that contains `include/sapnwrfc.h`.

| OS | Example |
|---|---|
| Linux | `export SAPNWRFC_HOME=/usr/local/sap/nwrfcsdk` |
| macOS | `export SAPNWRFC_HOME=/usr/local/sap/nwrfcsdk` |
| Windows (PowerShell) | `$env:SAPNWRFC_HOME = "C:\nwrfcsdk"` |

## 3. Check and build

```bash
make doctor     # or scripts/check-sdk.sh; on Windows scripts\check-sdk.ps1
make build      # on Windows: scripts\build.bat (or scripts\build.ps1)
```

`make doctor` prints one of four results with the exact fix: **OK**, **NOT SET** (the variable is missing), **WRONG FOLDER** (no `include/sapnwrfc.h` or no library; it tells you when the folder is one level too high), **WRONG ARCH** (the SDK library is for another CPU).

The build needs a C compiler (cgo): Xcode command line tools on macOS, gcc on Linux, MinGW-w64 gcc on Windows.

## 4. Run

The binary finds the SDK libraries at run time.

- Linux: the build sets an rpath to `$SAPNWRFC_HOME/lib`. If you move the SDK, set `LD_LIBRARY_PATH`.
- macOS: the build sets an rpath. If you move the SDK, set `DYLD_LIBRARY_PATH`.
- Windows: add `%SAPNWRFC_HOME%\lib` to `PATH`.

If a library cannot be found, the loader error names it. Fix the path; `sapf-cli version` shows `RFC: SAP NW RFC SDK linked` for an SDK build and `nosdk build` otherwise.

## Apple-silicon Macs

SAP offers a macOS arm64 SDK for current 7.50 patch levels. If you only have an Intel (x86_64) SDK, `make doctor` reports WRONG ARCH. Either download the arm64 SDK, or build for Intel under Rosetta (`GOARCH=amd64 make build`) and run that binary under Rosetta.

## What is verified

An SDK build and the mock tests on macOS arm64 with an arm64 SDK. Linux and Windows instructions are written from the build scripts and are not yet verified.
