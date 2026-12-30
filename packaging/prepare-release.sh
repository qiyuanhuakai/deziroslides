#!/usr/bin/env bash
# Verify all four installation inputs and produce the public examples. This
# step is shared by the read-only rehearsal and the signed release.
set -euo pipefail
VERSION=${1:?missing version}
for arch in amd64 arm64; do
  test -s "dist/DeziroSlides-$VERSION-windows-$arch-setup.exe"
  test -s "dist/DeziroSlides-$VERSION-linux-$arch.deb"
done
test -s dist/DeziroSlides.html
chmod +x build/linux-amd64/DeziroSlides
go build -o build/package ./cmd/package
for sample in traversal route geometry explore; do
  cp "examples/$sample.deziro.json" dist/
  build/linux-amd64/DeziroSlides validate "dist/$sample.deziro.json"
done
for sample in traversal.dzs route.dzs geometry.dzs explore.dzs minimal.dzs minimal.dzst minimal.dzss; do
  cp "examples/dzs/$sample" dist/
  build/linux-amd64/DeziroSlides validate "dist/$sample" --full
done
for lesson in sine waves sort sortCompare linear tangent rearrange contours gridRule spring vortex layers; do
  build/linux-amd64/DeziroSlides new "dist/$lesson.dzs" --example "$lesson" --language zh
  build/linux-amd64/DeziroSlides validate "dist/$lesson.dzs" --full
done
build/linux-amd64/DeziroSlides export dist/sine.dzs dist/DeziroSlides-sine.html
build/linux-amd64/DeziroSlides export dist/spring.dzs dist/DeziroSlides-spring.html
build/linux-amd64/DeziroSlides export dist/explore.dzs dist/DeziroSlides-demo.html
build/linux-amd64/DeziroSlides export dist/geometry.dzs dist/DeziroSlides-report.html
