# Builds the standalone desktop client for Windows.
#
# CGO needs gcc; when it isn't on PATH yet, add MinGW's bin directory.
$ErrorActionPreference = "Stop"

if (-not (Get-Command gcc -ErrorAction SilentlyContinue) -and (Test-Path "C:\msys64\mingw64\bin")) {
    $env:PATH = "C:\msys64\mingw64\bin;" + $env:PATH
}
$env:CGO_ENABLED = "1"

go build -ldflags="-X=runtime.godebugDefault=asyncpreemptoff=1" -o steam-client.exe ./cmd/steam-client
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}
Write-Host "built steam-client.exe"
