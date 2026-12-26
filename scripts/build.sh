#!/bin/sh
# Tayyor ilova: dist/Chinni.exe. Linux, macOS yoki Windows (Git Bash) da ishlaydi.
set -e
cd "$(dirname "$0")/.."
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o dist/Chinni.exe .
sha256sum dist/Chinni.exe
