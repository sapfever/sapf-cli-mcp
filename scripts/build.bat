@echo off
rem SPDX-License-Identifier: Apache-2.0
rem build.bat [-NoSdk]   thin wrapper around scripts\build.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0build.ps1" %*
