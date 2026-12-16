#!/usr/bin/env bash
# Cross-compile the single-file Windows exe from Linux/macOS.
set -euo pipefail
cd "$(dirname "$0")"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags="-H windowsgui -s -w" -o DeskBrain.exe .
ls -lh DeskBrain.exe
