# Builds a small, console-less instalink.exe. Requires Go (winget install GoLang.Go).
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot)  # repo root
go test ./...
if ($LASTEXITCODE -ne 0) { throw 'tests failed' }
go build -ldflags '-s -w -H=windowsgui' -o instalink.exe ./cmd/instalink
if ($LASTEXITCODE -ne 0) { throw 'build failed' }
'{0:N1} MB  ->  {1}' -f ((Get-Item instalink.exe).Length / 1MB), (Resolve-Path instalink.exe)
