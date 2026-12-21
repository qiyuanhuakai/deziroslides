#!/usr/bin/env bash
# Cross-compile the shell adapter independently from the CGO-free editor.
set -euo pipefail
arch=$1
case "$arch" in
  amd64) cc=x86_64-w64-mingw32-clang ;;
  arm64) cc=aarch64-w64-mingw32-clang ;;
  *) exit 1 ;;
esac
dir="build/windows-$arch"
mkdir -p "$dir"
CGO_ENABLED=1 GOOS=windows GOARCH="$arch" CC="$cc" \
  go build -trimpath -buildmode=c-shared -ldflags '-s -w' \
  -o "$dir/DeziroSlides-Thumbnail.dll" ./cmd/thumbnail
"$cc" -municode -Os -s -o "$dir/check-thumbnail.exe" packaging/check-thumbnail.c -lole32 -lshlwapi -luuid -lgdi32
