#!/bin/sh
# Builds the program for Windows: sh build.sh [where to]
# The file rsrc_windows_amd64.syso (icon and description) comes from: go-winres make --arch amd64
cd "$(dirname "$0")" && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "-s -w -buildid= -H windowsgui" -o "${1:-Second Brain installer.exe}" .
