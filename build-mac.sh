#!/bin/sh
# Builds dist/Carrete.app and dist/Carrete-mac.zip from any system with Go and codesign or rcodesign.
set -e
cd "$(dirname "$0")"
go run ./tools/macapp
