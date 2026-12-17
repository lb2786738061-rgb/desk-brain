#!/usr/bin/env bash
# Cross-compile the single-file Windows exe from Linux/macOS.
set -euo pipefail
cd "$(dirname "$0")"
# Sync the embedded UI copy from the repository-root ui/ (the single
# source of truth). go:embed cannot reference ../ui, so go-shell/ui/ is
# a generated copy — never edit it by hand.
if [ -d ../ui ]; then
  rm -rf ui
  cp -r ../ui ui
fi
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags="-H windowsgui -s -w" -o DeskBrain.exe .
ls -lh DeskBrain.exe
