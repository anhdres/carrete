#!/bin/sh
# Builds dist/Carrete.exe from any system with Go installed.
set -e
cd "$(dirname "$0")"
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/Carrete.exe .
