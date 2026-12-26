#!/bin/sh
# Tayyor ilova: dist/Chinni.exe. Linux, macOS yoki Windows (Git Bash) da ishlaydi.
set -e
cd "$(dirname "$0")/.."
v=$(sed -n 's/.*"version": "\([0-9.]*\)".*/\1/p' versiya.json)
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --file-version "$v.0" --product-version "$v.0"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o dist/Chinni.exe .
sha256sum dist/Chinni.exe
