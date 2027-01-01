#!/usr/bin/env bash
# Builds the Windows and Linux programs with Go 1.22 or newer. Nothing else is needed.
set -euo pipefail
cd "$(dirname "$0")"
export CGO_ENABLED=0 GOARCH=amd64
go test .
GOOS=linux go build -trimpath -ldflags "-s -w" -o dist/loctamp-linux .
GOOS=windows go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/loctamp-windows.exe .
(cd dist && sha256sum loctamp-linux loctamp-windows.exe > SHA256SUMS.txt)
ls -l dist
