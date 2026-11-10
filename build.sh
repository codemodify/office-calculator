#!/bin/sh
# Builds the daemon and the three UIs into bin/, against the goframework
# workspace (go.work, written by goframework.io's tools/app-workspace.py),
# offline. ./build.sh web builds the web UI's page first (tsc, esbuild).
set -eu
cd "$(dirname "$0")"
[ "${1:-}" = web ] && ./wui/web/build.sh
export GOPROXY=off
go build -o bin/office-calculatord ./daemon
go build -o bin/office-calculator-tui ./tui
go build -o bin/office-calculator-gui ./gui
go build -o bin/office-calculator-wui ./wui
ls -la bin
